package services

import (
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"go.bug.st/serial"
)

// fakeSerialPort is an in-memory serial.Port implementation for tests.
type fakeSerialPort struct {
	readCh   chan []byte
	writeCh  chan []byte
	closed   chan struct{}
	closeOne sync.Once
	mu       sync.Mutex
	leftover []byte
	deadline time.Time
}

func newFakeSerialPort() *fakeSerialPort {
	return &fakeSerialPort{
		readCh:  make(chan []byte, 64),
		writeCh: make(chan []byte, 64),
		closed:  make(chan struct{}),
	}
}

// newFakeSerialPortPair returns two cross-connected fake serial ports.
func newFakeSerialPortPair() (*fakeSerialPort, *fakeSerialPort) {
	serverToDevice := make(chan []byte, 256)
	deviceToServer := make(chan []byte, 256)

	server := newFakeSerialPort()
	server.readCh = deviceToServer
	server.writeCh = serverToDevice

	device := newFakeSerialPort()
	device.readCh = serverToDevice
	device.writeCh = deviceToServer

	return server, device
}

func (p *fakeSerialPort) Read(b []byte) (int, error) {
	p.mu.Lock()
	if len(p.leftover) > 0 {
		n := copy(b, p.leftover)
		p.leftover = p.leftover[n:]
		p.mu.Unlock()
		return n, nil
	}
	deadline := p.deadline
	p.mu.Unlock()

	var timer *time.Timer
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		d := time.Until(deadline)
		if d <= 0 {
			return 0, os.ErrDeadlineExceeded
		}
		timer = time.NewTimer(d)
		timeout = timer.C
		defer timer.Stop()
	}

	select {
	case data, ok := <-p.readCh:
		if !ok {
			return 0, io.EOF
		}
		n := copy(b, data)
		if n < len(data) {
			p.mu.Lock()
			p.leftover = append(p.leftover, data[n:]...)
			p.mu.Unlock()
		}
		return n, nil
	case <-p.closed:
		return 0, io.EOF
	case <-timeout:
		return 0, os.ErrDeadlineExceeded
	}
}

func (p *fakeSerialPort) SetReadDeadline(t time.Time) error {
	p.mu.Lock()
	p.deadline = t
	p.mu.Unlock()
	return nil
}

func (p *fakeSerialPort) Write(b []byte) (int, error) {
	cp := append([]byte(nil), b...)
	select {
	case p.writeCh <- cp:
		return len(b), nil
	case <-p.closed:
		return 0, io.EOF
	}
}

func (p *fakeSerialPort) SetMode(*serial.Mode) error { return nil }
func (p *fakeSerialPort) Drain() error               { return nil }
func (p *fakeSerialPort) ResetInputBuffer() error    { return nil }
func (p *fakeSerialPort) ResetOutputBuffer() error   { return nil }
func (p *fakeSerialPort) SetDTR(bool) error          { return nil }
func (p *fakeSerialPort) SetRTS(bool) error          { return nil }
func (p *fakeSerialPort) GetModemStatusBits() (*serial.ModemStatusBits, error) {
	return &serial.ModemStatusBits{}, nil
}
func (p *fakeSerialPort) SetReadTimeout(time.Duration) error { return nil }
func (p *fakeSerialPort) Break(time.Duration) error          { return nil }

func (p *fakeSerialPort) Close() error {
	p.closeOne.Do(func() {
		close(p.closed)
	})
	return nil
}

func TestPortSessionTransferRouting(t *testing.T) {
	port := newFakeSerialPort()
	defer port.Close()

	ps := &PortSession{
		PortName:    "TEST",
		Port:        port,
		subscribers: map[string]*Subscriber{},
		done:        make(chan struct{}),
	}
	sub := &Subscriber{ID: "term", Send: make(chan []byte, 8)}
	ps.subscribers[sub.ID] = sub
	go ps.readLoop()

	tio, err := ps.BeginTransfer()
	if err != nil {
		t.Fatalf("BeginTransfer failed: %v", err)
	}
	if _, err := ps.BeginTransfer(); !errors.Is(err, ErrTransferActive) {
		t.Fatalf("second BeginTransfer error = %v, want ErrTransferActive", err)
	}
	if _, err := ps.WriteTerminal([]byte("blocked")); !errors.Is(err, ErrTransferActive) {
		t.Fatalf("WriteTerminal while transferring error = %v, want ErrTransferActive", err)
	}

	// Data read from the serial port must go to the transfer stream, not subscribers.
	port.readCh <- []byte("proto")
	if err := tio.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("SetReadDeadline failed: %v", err)
	}
	buf := make([]byte, 5)
	if _, err := io.ReadFull(tio, buf); err != nil {
		t.Fatalf("TransferIO read failed: %v", err)
	}
	if string(buf) != "proto" {
		t.Fatalf("TransferIO read = %q, want proto", string(buf))
	}
	select {
	case data := <-sub.Send:
		t.Fatalf("subscriber unexpectedly received transfer data: %q", data)
	default:
	}

	if _, err := tio.Write([]byte("resp")); err != nil {
		t.Fatalf("TransferIO write failed: %v", err)
	}
	select {
	case got := <-port.writeCh:
		if string(got) != "resp" {
			t.Fatalf("serial write = %q, want resp", string(got))
		}
	case <-time.After(time.Second):
		t.Fatal("serial write not observed")
	}

	ps.EndTransfer(tio)
	if _, err := ps.WriteTerminal([]byte("term-from-ws")); err != nil {
		t.Fatalf("WriteTerminal after transfer failed: %v", err)
	}
	select {
	case got := <-port.writeCh:
		if string(got) != "term-from-ws" {
			t.Fatalf("serial write = %q, want term-from-ws", string(got))
		}
	case <-time.After(time.Second):
		t.Fatal("terminal serial write not observed")
	}

	port.readCh <- []byte("term-data")
	select {
	case data := <-sub.Send:
		if string(data) != "term-data" {
			t.Fatalf("subscriber got %q, want term-data", string(data))
		}
	case <-time.After(time.Second):
		t.Fatal("subscriber did not receive terminal data after transfer")
	}
}

func TestTransferIOReadTimeout(t *testing.T) {
	port := newFakeSerialPort()
	defer port.Close()
	ps := &PortSession{
		PortName:    "TEST",
		Port:        port,
		subscribers: map[string]*Subscriber{},
		done:        make(chan struct{}),
	}
	go ps.readLoop()

	tio, err := ps.BeginTransfer()
	if err != nil {
		t.Fatalf("BeginTransfer failed: %v", err)
	}
	defer ps.EndTransfer(tio)

	if err := tio.SetReadDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatalf("SetReadDeadline failed: %v", err)
	}
	buf := make([]byte, 4)
	_, err = tio.Read(buf)
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("Read error = %v, want os.ErrDeadlineExceeded", err)
	}
}

func TestTransferIOCancel(t *testing.T) {
	port := newFakeSerialPort()
	defer port.Close()
	ps := &PortSession{
		PortName:    "TEST",
		Port:        port,
		subscribers: map[string]*Subscriber{},
		done:        make(chan struct{}),
	}
	go ps.readLoop()

	tio, err := ps.BeginTransfer()
	if err != nil {
		t.Fatalf("BeginTransfer failed: %v", err)
	}
	defer ps.EndTransfer(tio)

	errCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 4)
		_, err := tio.Read(buf)
		errCh <- err
	}()
	time.Sleep(20 * time.Millisecond)
	tio.Cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, ErrTransferCancelled) {
			t.Fatalf("Read error = %v, want ErrTransferCancelled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled read did not return")
	}
}
