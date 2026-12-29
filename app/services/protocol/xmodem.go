package protocol

import (
	"fmt"
	"io"
	"time"
)

const (
	xmodemSOH byte = 0x01
	xmodemSTX byte = 0x02
	xmodemEOT byte = 0x04
	xmodemACK byte = 0x06
	xmodemNAK byte = 0x15
	xmodemCAN byte = 0x18
	xmodemSUB byte = 0x1A
	xmodemCRC byte = 0x43
)

const (
	XModemBlockSize128 = 128
	XModemBlockSize1K  = 1024
)

// XModemConfig configures an XMODEM transfer.
type XModemConfig struct {
	// BlockSize is 128 (XMODEM) or 1024 (XMODEM-1K). Defaults to 128.
	BlockSize int
	// Checksum selects classic 8-bit checksum mode instead of CRC-16.
	Checksum bool
	// Timeout is the per-read timeout. Defaults to 10 seconds.
	Timeout time.Duration
	// MaxRetries is the maximum number of retries. Defaults to 10.
	MaxRetries int
}

func (c XModemConfig) normalized() (XModemConfig, error) {
	if c.BlockSize == 0 {
		c.BlockSize = XModemBlockSize128
	}
	if c.BlockSize != XModemBlockSize128 && c.BlockSize != XModemBlockSize1K {
		return c, fmt.Errorf("%w: invalid xmodem block size %d", ErrProtocol, c.BlockSize)
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = defaultMaxRetries
	}
	return c, nil
}

func buildXModemPacket(data []byte, seq byte, crcMode bool) []byte {
	pkt := make([]byte, 0, len(data)+5)
	if len(data) == XModemBlockSize1K {
		pkt = append(pkt, xmodemSTX)
	} else {
		pkt = append(pkt, xmodemSOH)
	}
	pkt = append(pkt, seq, ^seq)
	pkt = append(pkt, data...)
	if crcMode {
		sum := crc16XModem(data)
		pkt = append(pkt, byte(sum>>8), byte(sum))
	} else {
		pkt = append(pkt, checksum8(data))
	}
	return pkt
}

// XModemSend sends r to the remote receiver using XMODEM.
func XModemSend(stream Stream, r io.Reader, cfg XModemConfig, onProgress func(sent int64)) (int64, error) {
	c, err := cfg.normalized()
	if err != nil {
		return 0, err
	}
	log := logEntry("app.services.protocol.XModemSend")

	crcMode, err := xmodemWaitStart(stream, c)
	if err != nil {
		return 0, err
	}
	log.WithField("crc", crcMode).Debug("starting xmodem send")

	var sent int64
	seq := byte(1)
	block := make([]byte, c.BlockSize)
	for {
		n, rerr := io.ReadFull(r, block)
		if n > 0 {
			data := make([]byte, c.BlockSize)
			copy(data, block[:n])
			for i := n; i < c.BlockSize; i++ {
				data[i] = xmodemSUB
			}
			if err := xmodemSendPacket(stream, buildXModemPacket(data, seq, crcMode), c); err != nil {
				return sent, fmt.Errorf("send block %d: %w", seq, err)
			}
			sent += int64(n)
			seq++
			if onProgress != nil {
				onProgress(sent)
			}
		}
		if rerr != nil {
			if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
				break
			}
			return sent, rerr
		}
	}

	if err := xmodemSendEOT(stream, c); err != nil {
		return sent, err
	}
	log.WithField("bytes", sent).Debug("xmodem send completed")
	return sent, nil
}

func xmodemWaitStart(s Stream, c XModemConfig) (bool, error) {
	retries := 0
	for {
		b, err := readByteTimeout(s, c.Timeout)
		if err != nil {
			if isTimeout(err) {
				retries++
				if retries >= c.MaxRetries {
					return false, fmt.Errorf("%w: timeout waiting for xmodem start", ErrProtocol)
				}
				continue
			}
			return false, err
		}
		switch b {
		case xmodemCRC:
			return true, nil
		case xmodemNAK:
			return false, nil
		case xmodemCAN:
			return false, ErrAborted
		}
	}
}

func xmodemSendPacket(s Stream, pkt []byte, c XModemConfig) error {
	attempts := 0
	for {
		if err := writeAll(s, pkt); err != nil {
			return err
		}
		resend := false
		for !resend {
			b, err := readByteTimeout(s, c.Timeout)
			if err != nil {
				if isTimeout(err) {
					attempts++
					if attempts >= c.MaxRetries {
						return fmt.Errorf("%w: timeout waiting for ack", ErrProtocol)
					}
					resend = true
					continue
				}
				return err
			}
			switch b {
			case xmodemACK:
				return nil
			case xmodemNAK:
				attempts++
				if attempts >= c.MaxRetries {
					return fmt.Errorf("%w: too many NAK", ErrProtocol)
				}
				resend = true
			case xmodemCAN:
				return ErrAborted
			}
		}
	}
}

func xmodemSendEOT(s Stream, c XModemConfig) error {
	attempts := 0
	for {
		if err := writeAll(s, []byte{xmodemEOT}); err != nil {
			return err
		}
		resend := false
		for !resend {
			b, err := readByteTimeout(s, c.Timeout)
			if err != nil {
				if isTimeout(err) {
					attempts++
					if attempts >= c.MaxRetries {
						return fmt.Errorf("%w: timeout waiting for eot ack", ErrProtocol)
					}
					resend = true
					continue
				}
				return err
			}
			switch b {
			case xmodemACK:
				return nil
			case xmodemNAK:
				attempts++
				if attempts >= c.MaxRetries {
					return fmt.Errorf("%w: too many NAK on EOT", ErrProtocol)
				}
				resend = true
			case xmodemCAN:
				return ErrAborted
			}
		}
	}
}

// XModemReceive receives data using XMODEM and writes it to w.
func XModemReceive(stream Stream, w io.Writer, cfg XModemConfig, onProgress func(received int64)) (int64, error) {
	c, err := cfg.normalized()
	if err != nil {
		return 0, err
	}
	log := logEntry("app.services.protocol.XModemReceive")

	request := byte(xmodemCRC)
	if c.Checksum {
		request = xmodemNAK
	}
	crcMode := !c.Checksum

	if err := writeAll(stream, []byte{request}); err != nil {
		return 0, err
	}

	var (
		total      int64
		pendingSUB []byte
		expected   = byte(1)
		retries    int
		started    bool
	)

	flushPending := func() error {
		if len(pendingSUB) == 0 {
			return nil
		}
		if err := writeAll(w, pendingSUB); err != nil {
			return err
		}
		total += int64(len(pendingSUB))
		pendingSUB = pendingSUB[:0]
		return nil
	}
	writeBlock := func(data []byte) error {
		if err := flushPending(); err != nil {
			return err
		}
		end := len(data)
		for end > 0 && data[end-1] == xmodemSUB {
			end--
		}
		if end > 0 {
			if err := writeAll(w, data[:end]); err != nil {
				return err
			}
			total += int64(end)
		}
		if end < len(data) {
			pendingSUB = append(pendingSUB[:0], data[end:]...)
		}
		if onProgress != nil {
			onProgress(total)
		}
		return nil
	}
	cancel := func() {
		_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
	}

	for {
		b, err := readByteTimeout(stream, c.Timeout)
		if err != nil {
			if isTimeout(err) {
				retries++
				if retries >= c.MaxRetries {
					cancel()
					return total, fmt.Errorf("%w: timeout waiting for xmodem data", ErrProtocol)
				}
				req := request
				if started {
					req = xmodemNAK
				}
				if err := writeAll(stream, []byte{req}); err != nil {
					return total, err
				}
				continue
			}
			return total, err
		}

		switch b {
		case xmodemEOT:
			if err := writeAll(stream, []byte{xmodemACK}); err != nil {
				return total, err
			}
			log.WithField("bytes", total).Debug("xmodem receive completed")
			return total, nil
		case xmodemCAN:
			return total, ErrAborted
		case xmodemSOH, xmodemSTX:
			started = true
			seq, data, perr := readXModemPacketBody(stream, b, crcMode, c)
			if perr != nil {
				retries++
				if retries >= c.MaxRetries {
					cancel()
					return total, fmt.Errorf("%w: %v", ErrProtocol, perr)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return total, err
				}
				continue
			}
			switch {
			case seq == expected:
				if err := writeBlock(data); err != nil {
					cancel()
					return total, err
				}
				expected++
				retries = 0
				if err := writeAll(stream, []byte{xmodemACK}); err != nil {
					return total, err
				}
			case seq == expected-1:
				if err := writeAll(stream, []byte{xmodemACK}); err != nil {
					return total, err
				}
			default:
				retries++
				if retries >= c.MaxRetries {
					cancel()
					return total, fmt.Errorf("%w: out of sequence block %d (want %d)", ErrProtocol, seq, expected)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return total, err
				}
			}
		default:
			// ignore noise
		}
	}
}

func readXModemPacketBody(s Stream, first byte, crcMode bool, c XModemConfig) (byte, []byte, error) {
	blockSize := XModemBlockSize128
	if first == xmodemSTX {
		blockSize = XModemBlockSize1K
	}

	header := make([]byte, 2)
	if err := readFullTimeout(s, header, c.Timeout); err != nil {
		return 0, nil, err
	}
	seq, comp := header[0], header[1]

	data := make([]byte, blockSize)
	if err := readFullTimeout(s, data, c.Timeout); err != nil {
		return 0, nil, err
	}

	checkLen := 1
	if crcMode {
		checkLen = 2
	}
	check := make([]byte, checkLen)
	if err := readFullTimeout(s, check, c.Timeout); err != nil {
		return 0, nil, err
	}

	if seq+comp != 0xFF {
		return 0, nil, fmt.Errorf("invalid block header")
	}
	if crcMode {
		want := crc16XModem(data)
		got := uint16(check[0])<<8 | uint16(check[1])
		if want != got {
			return 0, nil, fmt.Errorf("crc mismatch")
		}
	} else if checksum8(data) != check[0] {
		return 0, nil, fmt.Errorf("checksum mismatch")
	}
	return seq, data, nil
}
