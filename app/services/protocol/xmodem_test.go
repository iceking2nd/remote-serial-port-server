package protocol

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

func TestXModemLoopback(t *testing.T) {
	sizes := []int{0, 1, 127, 128, 129, 300, 2048, 2048 + 5}
	blockSizes := []int{128, 1024}

	for _, bs := range blockSizes {
		for _, size := range sizes {
			name := "bs" + itoa(bs) + "_size" + itoa(size)
			t.Run(name, func(t *testing.T) {
				senderStream, receiverStream := newStreamPair(t)
				cfg := XModemConfig{BlockSize: bs, Timeout: 2 * time.Second, MaxRetries: 5}
				payload := testPayload(size)

				type result struct {
					n    int64
					err  error
					data []byte
				}
				ch := make(chan result, 1)
				go func() {
					var buf bytes.Buffer
					n, err := XModemReceive(receiverStream, &buf, cfg, nil)
					ch <- result{n: n, err: err, data: buf.Bytes()}
				}()

				sent, err := XModemSend(senderStream, bytes.NewReader(payload), cfg, nil)
				if err != nil {
					t.Fatalf("send failed: %v", err)
				}
				res := <-ch
				if res.err != nil {
					t.Fatalf("receive failed: %v", res.err)
				}
				if sent != int64(size) {
					t.Fatalf("sent = %d, want %d", sent, size)
				}
				if res.n != int64(size) {
					t.Fatalf("received n = %d, want %d", res.n, size)
				}
				if !bytes.Equal(res.data, payload) {
					t.Fatalf("payload mismatch: got %d bytes, want %d", len(res.data), len(payload))
				}
			})
		}
	}
}

func TestXModemChecksumMode(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := XModemConfig{BlockSize: 128, Checksum: true, Timeout: 2 * time.Second, MaxRetries: 5}
	payload := testPayload(500)

	type result struct {
		n    int64
		err  error
		data []byte
	}
	ch := make(chan result, 1)
	go func() {
		var buf bytes.Buffer
		n, err := XModemReceive(receiverStream, &buf, cfg, nil)
		ch <- result{n: n, err: err, data: buf.Bytes()}
	}()

	sent, err := XModemSend(senderStream, bytes.NewReader(payload), cfg, nil)
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("receive failed: %v", res.err)
	}
	if sent != int64(len(payload)) || res.n != int64(len(payload)) {
		t.Fatalf("sent=%d received=%d, want %d", sent, res.n, len(payload))
	}
	if !bytes.Equal(res.data, payload) {
		t.Fatalf("payload mismatch")
	}
}

func TestXModemProgress(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := XModemConfig{BlockSize: 128, Timeout: 2 * time.Second, MaxRetries: 5}
	payload := testPayload(700)

	var mu sync.Mutex
	var sendLast, recvLast int64
	sendProgress := func(n int64) {
		mu.Lock()
		sendLast = n
		mu.Unlock()
	}
	recvProgress := func(n int64) {
		mu.Lock()
		recvLast = n
		mu.Unlock()
	}

	type result struct {
		n   int64
		err error
	}
	ch := make(chan result, 1)
	go func() {
		n, err := XModemReceive(receiverStream, &bytes.Buffer{}, cfg, recvProgress)
		ch <- result{n: n, err: err}
	}()

	sent, err := XModemSend(senderStream, bytes.NewReader(payload), cfg, sendProgress)
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("receive failed: %v", res.err)
	}
	if sent != int64(len(payload)) || res.n != int64(len(payload)) {
		t.Fatalf("unexpected sizes: sent=%d recv=%d", sent, res.n)
	}
	mu.Lock()
	defer mu.Unlock()
	if sendLast != int64(len(payload)) {
		t.Fatalf("send progress last = %d, want %d", sendLast, len(payload))
	}
	if recvLast != int64(len(payload)) {
		t.Fatalf("receive progress last = %d, want %d", recvLast, len(payload))
	}
}

func TestXModemSenderAbortOnCancel(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := XModemConfig{BlockSize: 128, Timeout: 500 * time.Millisecond, MaxRetries: 2}
	payload := testPayload(300)

	go func() {
		// Fake receiver: request CRC mode then send CAN to abort after reading data.
		_, _ = receiverStream.Write([]byte{xmodemCRC})
		buf := make([]byte, 3+128+2)
		_ = readFullForTest(receiverStream, buf)
		_, _ = receiverStream.Write([]byte{xmodemCAN})
	}()

	_, err := XModemSend(senderStream, bytes.NewReader(payload), cfg, nil)
	if err == nil {
		t.Fatal("expected error when sender receives CAN, got nil")
	}
}

func readFullForTest(s Stream, buf []byte) error {
	_ = s.SetReadDeadline(time.Now().Add(2 * time.Second))
	n := 0
	for n < len(buf) {
		m, err := s.Read(buf[n:])
		if err != nil {
			return err
		}
		n += m
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
