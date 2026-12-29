package protocol

import (
	"errors"
	"io"
	"os"
	"time"
)

// Stream is a bidirectional byte stream with read deadline support.
type Stream interface {
	io.Reader
	io.Writer
	SetReadDeadline(time.Time) error
}

const (
	defaultTimeout    = 10 * time.Second
	defaultMaxRetries = 10
)

var (
	// ErrAborted indicates the remote peer canceled the transfer.
	ErrAborted = errors.New("transfer aborted by remote")
	// ErrProtocol indicates a protocol level error.
	ErrProtocol = errors.New("protocol error")
)

func isTimeout(err error) bool {
	return errors.Is(err, os.ErrDeadlineExceeded)
}

func writeAll(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		p = p[n:]
	}
	return nil
}

func readByteTimeout(s Stream, timeout time.Duration) (byte, error) {
	var b [1]byte
	if err := s.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return 0, err
	}
	_, err := io.ReadFull(s, b[:])
	return b[0], err
}

func readFullTimeout(s Stream, buf []byte, timeout time.Duration) error {
	if err := s.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	_, err := io.ReadFull(s, buf)
	return err
}
