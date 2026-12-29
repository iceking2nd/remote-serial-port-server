package protocol

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// YModemConfig configures a YMODEM transfer.
type YModemConfig struct {
	// BlockSize is the data block size: 128 or 1024. Defaults to 1024.
	BlockSize  int
	Timeout    time.Duration
	MaxRetries int
}

func (c YModemConfig) normalized() (YModemConfig, error) {
	if c.BlockSize == 0 {
		c.BlockSize = XModemBlockSize1K
	}
	if c.BlockSize != XModemBlockSize128 && c.BlockSize != XModemBlockSize1K {
		return c, fmt.Errorf("%w: invalid ymodem block size %d", ErrProtocol, c.BlockSize)
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = defaultMaxRetries
	}
	return c, nil
}

// YModemFile describes a file to send with YMODEM.
type YModemFile struct {
	Name    string
	Size    int64
	ModTime time.Time
	Reader  io.Reader
}

// YModemFileInfo describes a file received with YMODEM.
type YModemFileInfo struct {
	Name      string
	Size      int64
	SizeKnown bool
	ModTime   time.Time
}

// YModemResult describes a successfully received YMODEM file.
type YModemResult struct {
	YModemFileInfo
	Bytes int64
}

// YModemFileHandler opens a destination writer for an incoming file.
type YModemFileHandler func(info YModemFileInfo) (io.WriteCloser, error)

func buildYModemHeader(info YModemFileInfo) []byte {
	size := info.Size
	if size < 0 {
		size = 0
	}
	meta := strconv.FormatInt(size, 10)
	if info.ModTime.Unix() > 0 {
		meta += " " + strconv.FormatInt(info.ModTime.Unix(), 8)
	}
	meta += " 100644"

	block := make([]byte, XModemBlockSize128)
	maxName := len(block) - 1 - len(meta)
	if maxName < 1 {
		maxName = 1
	}
	name := info.Name
	if len(name) > maxName {
		name = name[:maxName]
	}
	n := copy(block, name)
	block[n] = 0
	copy(block[n+1:], meta)
	return block
}

func parseYModemHeader(block []byte) (YModemFileInfo, bool, error) {
	var info YModemFileInfo
	idx := bytes.IndexByte(block, 0)
	if idx < 0 {
		return info, false, fmt.Errorf("missing filename terminator")
	}
	name := string(block[:idx])
	if name == "" {
		for _, b := range block {
			if b != 0 {
				return info, false, fmt.Errorf("empty filename with non-zero metadata")
			}
		}
		return info, true, nil
	}

	info.Name = name
	rest := block[idx+1:]
	if end := bytes.IndexByte(rest, 0); end >= 0 {
		rest = rest[:end]
	}
	fields := strings.Fields(string(rest))
	if len(fields) > 0 {
		if v, err := strconv.ParseInt(fields[0], 10, 64); err == nil && v >= 0 {
			info.Size = v
			info.SizeKnown = true
		}
	}
	if len(fields) > 1 {
		if v, err := strconv.ParseInt(fields[1], 8, 64); err == nil && v > 0 {
			info.ModTime = time.Unix(v, 0)
		}
	}
	return info, false, nil
}

// YModemSend sends one or more files using YMODEM batch mode.
func YModemSend(stream Stream, files []YModemFile, cfg YModemConfig, onProgress func(file string, sent, total int64)) (int64, error) {
	c, err := cfg.normalized()
	if err != nil {
		return 0, err
	}
	log := logEntry("app.services.protocol.YModemSend")
	if len(files) == 0 {
		return 0, fmt.Errorf("%w: no files to send", ErrProtocol)
	}

	if err := ymodemWaitC(stream, c); err != nil {
		return 0, err
	}

	var totalSent int64
	for _, f := range files {
		if f.Name == "" {
			return totalSent, fmt.Errorf("%w: empty filename", ErrProtocol)
		}
		if f.Reader == nil {
			return totalSent, fmt.Errorf("%w: nil reader for %s", ErrProtocol, f.Name)
		}

		info := YModemFileInfo{Name: f.Name, Size: f.Size, SizeKnown: f.Size >= 0, ModTime: f.ModTime}
		header := buildYModemHeader(info)
		if err := ymodemSendPacketExpectAck(stream, buildXModemPacket(header, 0, true), c); err != nil {
			return totalSent, fmt.Errorf("send header %s: %w", f.Name, err)
		}
		if err := ymodemWaitC(stream, c); err != nil {
			return totalSent, fmt.Errorf("wait data request %s: %w", f.Name, err)
		}

		total := f.Size
		if total < 0 {
			total = 0
		}
		var fileSent int64
		seq := byte(1)
		block := make([]byte, c.BlockSize)
		for {
			n, rerr := io.ReadFull(f.Reader, block)
			if n > 0 {
				data := make([]byte, c.BlockSize)
				copy(data, block[:n])
				for i := n; i < c.BlockSize; i++ {
					data[i] = xmodemSUB
				}
				if err := ymodemSendPacketExpectAck(stream, buildXModemPacket(data, seq, true), c); err != nil {
					return totalSent, fmt.Errorf("send block %s seq %d: %w", f.Name, seq, err)
				}
				fileSent += int64(n)
				totalSent += int64(n)
				seq++
				if onProgress != nil {
					onProgress(f.Name, fileSent, total)
				}
			}
			if rerr != nil {
				if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
					break
				}
				return totalSent, rerr
			}
		}

		if err := ymodemSendEOT(stream, c); err != nil {
			return totalSent, fmt.Errorf("send eot %s: %w", f.Name, err)
		}
	}

	// Batch end: an all-zero header block.
	endBlock := make([]byte, XModemBlockSize128)
	if err := ymodemSendPacketExpectAck(stream, buildXModemPacket(endBlock, 0, true), c); err != nil {
		return totalSent, fmt.Errorf("send batch end: %w", err)
	}
	log.WithField("bytes", totalSent).Debug("ymodem send completed")
	return totalSent, nil
}

func ymodemWaitC(s Stream, c YModemConfig) error {
	retries := 0
	for {
		b, err := readByteTimeout(s, c.Timeout)
		if err != nil {
			if isTimeout(err) {
				retries++
				if retries >= c.MaxRetries {
					return fmt.Errorf("%w: timeout waiting for 'C'", ErrProtocol)
				}
				continue
			}
			return err
		}
		switch b {
		case xmodemCRC:
			return nil
		case xmodemCAN:
			return ErrAborted
		}
	}
}

// ymodemSendPacketExpectAck sends a packet and waits for an ACK, resending on NAK/timeout.
func ymodemSendPacketExpectAck(s Stream, pkt []byte, c YModemConfig) error {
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

func ymodemSendEOT(s Stream, c YModemConfig) error {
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

// YModemReceive receives one or more files using YMODEM batch mode.
func YModemReceive(stream Stream, cfg YModemConfig, handler YModemFileHandler, onProgress func(file string, received, total int64)) ([]YModemResult, error) {
	c, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	if handler == nil {
		return nil, fmt.Errorf("%w: ymodem file handler is nil", ErrProtocol)
	}
	log := logEntry("app.services.protocol.YModemReceive")

	var results []YModemResult
	for {
		if err := writeAll(stream, []byte{xmodemCRC}); err != nil {
			return results, err
		}
		headerBlock, err := ymodemReceiveHeaderBlock(stream, c)
		if err != nil {
			return results, err
		}
		info, empty, err := parseYModemHeader(headerBlock)
		if err != nil {
			_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
			return results, fmt.Errorf("%w: invalid ymodem header: %v", ErrProtocol, err)
		}
		if empty {
			if err := writeAll(stream, []byte{xmodemACK}); err != nil {
				return results, err
			}
			log.WithField("files", len(results)).Debug("ymodem receive completed")
			return results, nil
		}

		writer, err := handler(info)
		if err != nil {
			_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
			return results, err
		}

		// Acknowledge the header and request the first data block.
		if err := writeAll(stream, []byte{xmodemACK, xmodemCRC}); err != nil {
			_ = writer.Close()
			return results, err
		}
		received, recvErr := ymodemReceiveData(stream, writer, info, c, onProgress)
		closeErr := writer.Close()
		if recvErr != nil {
			return results, fmt.Errorf("receive %s: %w", info.Name, recvErr)
		}
		if closeErr != nil {
			return results, closeErr
		}
		results = append(results, YModemResult{YModemFileInfo: info, Bytes: received})
	}
}

func ymodemReceiveHeaderBlock(stream Stream, c YModemConfig) ([]byte, error) {
	retries := 0
	for {
		b, err := readByteTimeout(stream, c.Timeout)
		if err != nil {
			if isTimeout(err) {
				retries++
				if retries >= c.MaxRetries {
					_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
					return nil, fmt.Errorf("%w: timeout waiting for ymodem header", ErrProtocol)
				}
				if err := writeAll(stream, []byte{xmodemCRC}); err != nil {
					return nil, err
				}
				continue
			}
			return nil, err
		}
		switch b {
		case xmodemEOT:
			// Tolerate a duplicate EOT from the sender.
			if err := writeAll(stream, []byte{xmodemACK}); err != nil {
				return nil, err
			}
		case xmodemCAN:
			return nil, ErrAborted
		case xmodemSOH, xmodemSTX:
			seq, data, perr := readXModemPacketBody(stream, b, true, XModemConfig{Timeout: c.Timeout})
			if perr != nil {
				retries++
				if retries >= c.MaxRetries {
					_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
					return nil, fmt.Errorf("%w: ymodem header: %v", ErrProtocol, perr)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return nil, err
				}
				continue
			}
			if seq != 0 {
				retries++
				if retries >= c.MaxRetries {
					_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
					return nil, fmt.Errorf("%w: unexpected ymodem header sequence %d", ErrProtocol, seq)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return nil, err
				}
				continue
			}
			return data, nil
		default:
			// ignore noise
		}
	}
}

func ymodemReceiveData(stream Stream, w io.Writer, info YModemFileInfo, c YModemConfig, onProgress func(file string, received, total int64)) (int64, error) {
	expected := byte(1)
	var received int64
	retries := 0
	for {
		b, err := readByteTimeout(stream, c.Timeout)
		if err != nil {
			if isTimeout(err) {
				retries++
				if retries >= c.MaxRetries {
					_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
					return received, fmt.Errorf("%w: timeout waiting for data block", ErrProtocol)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return received, err
				}
				continue
			}
			return received, err
		}

		switch b {
		case xmodemEOT:
			if err := writeAll(stream, []byte{xmodemACK}); err != nil {
				return received, err
			}
			return received, nil
		case xmodemCAN:
			return received, ErrAborted
		case xmodemSOH, xmodemSTX:
			seq, data, perr := readXModemPacketBody(stream, b, true, XModemConfig{Timeout: c.Timeout})
			if perr != nil {
				retries++
				if retries >= c.MaxRetries {
					_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
					return received, fmt.Errorf("%w: data block: %v", ErrProtocol, perr)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return received, err
				}
				continue
			}
			switch {
			case seq == expected:
				payload := data
				if info.SizeKnown {
					remaining := info.Size - received
					if remaining < 0 {
						remaining = 0
					}
					if int64(len(payload)) > remaining {
						payload = payload[:remaining]
					}
				}
				if len(payload) > 0 {
					if err := writeAll(w, payload); err != nil {
						_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
						return received, err
					}
					received += int64(len(payload))
				}
				expected++
				retries = 0
				if err := writeAll(stream, []byte{xmodemACK}); err != nil {
					return received, err
				}
				total := info.Size
				if !info.SizeKnown {
					total = 0
				}
				if onProgress != nil {
					onProgress(info.Name, received, total)
				}
			case seq == expected-1:
				if err := writeAll(stream, []byte{xmodemACK}); err != nil {
					return received, err
				}
			default:
				retries++
				if retries >= c.MaxRetries {
					_ = writeAll(stream, []byte{xmodemCAN, xmodemCAN})
					return received, fmt.Errorf("%w: unexpected data block sequence %d (want %d)", ErrProtocol, seq, expected)
				}
				if err := writeAll(stream, []byte{xmodemNAK}); err != nil {
					return received, err
				}
			}
		default:
			// ignore noise
		}
	}
}
