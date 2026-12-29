package protocol

import (
	"net"
	"testing"
)

// newStreamPair creates a loopback TCP connection pair that satisfies Stream.
func newStreamPair(t *testing.T) (Stream, Stream) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	type acceptResult struct {
		conn net.Conn
		err  error
	}
	ch := make(chan acceptResult, 1)
	go func() {
		c, err := ln.Accept()
		ch <- acceptResult{conn: c, err: err}
	}()

	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		client.Close()
		t.Fatalf("accept failed: %v", res.err)
	}

	t.Cleanup(func() {
		client.Close()
		res.conn.Close()
	})
	return client, res.conn
}

// testPayload returns deterministic binary data, avoiding a trailing SUB byte.
func testPayload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((i*37 + i/7) % 251)
	}
	if n > 0 && b[n-1] == xmodemSUB {
		b[n-1] = xmodemSUB - 1
	}
	return b
}
