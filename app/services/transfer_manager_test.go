package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iceking2nd/remote-serial-port-server/app/services/protocol"
	"go.bug.st/serial"
)

type testFileCollector struct {
	mu    sync.Mutex
	files map[string]*bytes.Buffer
}

func newTestFileCollector() *testFileCollector {
	return &testFileCollector{files: make(map[string]*bytes.Buffer)}
}

type nopWriteCloser struct {
	*bytes.Buffer
}

func (n *nopWriteCloser) Close() error { return nil }

func (c *testFileCollector) openY(info protocol.YModemFileInfo) (io.WriteCloser, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	buf := &bytes.Buffer{}
	c.files[info.Name] = buf
	return &nopWriteCloser{buf}, nil
}

func (c *testFileCollector) openZ(info protocol.ZModemFileInfo) (io.WriteCloser, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	buf := &bytes.Buffer{}
	c.files[info.Name] = buf
	return &nopWriteCloser{buf}, nil
}

func (c *testFileCollector) get(name string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if b, ok := c.files[name]; ok {
		return append([]byte(nil), b.Bytes()...)
	}
	return nil
}

func newTestTransferManager(serverPort *fakeSerialPort) *TransferManager {
	pm := &PortManager{
		sessions: make(map[string]*PortSession),
		openSerial: func(string, *serial.Mode) (serial.Port, error) {
			return serverPort, nil
		},
	}
	return newTransferManager(pm)
}

func waitTransferFinished(t *testing.T, tm *TransferManager, id string) TransferStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, ok := tm.GetTransferStatus(id)
		if !ok {
			t.Fatalf("transfer %s disappeared", id)
		}
		if st.State != TransferStateRunning {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("transfer %s did not finish, status=%+v", id, st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func makeTestPayload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((i*31 + i/5) % 251)
	}
	return b
}

func writeUploadFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write upload file: %v", err)
	}
	return p
}

// deviceReceive runs the receiving side of a protocol on the fake device port.
func deviceReceive(proto TransferProtocol, device *fakeSerialPort, name string) ([]byte, error) {
	timeout := 2 * time.Second
	switch proto {
	case TransferProtocolXModem:
		var buf bytes.Buffer
		_, err := protocol.XModemReceive(device, &buf, protocol.XModemConfig{Timeout: timeout, MaxRetries: 5}, nil)
		return buf.Bytes(), err
	case TransferProtocolYModem:
		c := newTestFileCollector()
		if _, err := protocol.YModemReceive(device, protocol.YModemConfig{Timeout: timeout, MaxRetries: 5}, c.openY, nil); err != nil {
			return nil, err
		}
		return c.get(name), nil
	case TransferProtocolZModem:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c := newTestFileCollector()
		if _, err := protocol.ZModemReceive(ctx, device, protocol.ZModemConfig{Timeout: timeout, MaxRetries: 5}, c.openZ, nil); err != nil {
			return nil, err
		}
		return c.get(name), nil
	}
	return nil, errors.New("unknown protocol")
}

// deviceSend runs the sending side of a protocol on the fake device port.
func deviceSend(proto TransferProtocol, device *fakeSerialPort, name string, data []byte) error {
	timeout := 2 * time.Second
	switch proto {
	case TransferProtocolXModem:
		_, err := protocol.XModemSend(device, bytes.NewReader(data), protocol.XModemConfig{Timeout: timeout, MaxRetries: 5}, nil)
		return err
	case TransferProtocolYModem:
		_, err := protocol.YModemSend(device, []protocol.YModemFile{{
			Name:   name,
			Size:   int64(len(data)),
			Reader: bytes.NewReader(data),
		}}, protocol.YModemConfig{Timeout: timeout, MaxRetries: 5}, nil)
		return err
	case TransferProtocolZModem:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return protocol.ZModemSend(ctx, device, []protocol.ZModemFile{{
			Name:   name,
			Size:   int64(len(data)),
			Reader: bytes.NewReader(data),
		}}, protocol.ZModemConfig{Timeout: timeout, MaxRetries: 5}, nil)
	}
	return errors.New("unknown protocol")
}

func TestTransferManagerSendReceiveAllProtocols(t *testing.T) {
	protocols := []TransferProtocol{TransferProtocolXModem, TransferProtocolYModem, TransferProtocolZModem}
	payload := makeTestPayload(1500)

	for _, proto := range protocols {
		t.Run(string(proto)+"_send", func(t *testing.T) {
			server, device := newFakeSerialPortPair()
			defer server.Close()
			defer device.Close()
			tm := newTestTransferManager(server)
			path := writeUploadFile(t, "host.bin", payload)

			devCh := make(chan error, 1)
			devData := make(chan []byte, 1)
			go func() {
				data, err := deviceReceive(proto, device, "host.bin")
				devData <- data
				devCh <- err
			}()

			st, err := tm.StartTransfer(TransferRequest{
				PortName:   "FAKE",
				Mode:       &serial.Mode{BaudRate: 115200, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit},
				Protocol:   proto,
				Direction:  TransferDirectionSend,
				Files:      []TransferUploadFile{{Path: path, Name: "host.bin", Size: int64(len(payload))}},
				Timeout:    2 * time.Second,
				MaxRetries: 5,
			})
			if err != nil {
				t.Fatalf("StartTransfer failed: %v", err)
			}
			final := waitTransferFinished(t, tm, st.ID)
			if final.State != TransferStateCompleted {
				t.Fatalf("state = %s, error=%q", final.State, final.Error)
			}
			if final.BytesDone != int64(len(payload)) || final.BytesTotal != int64(len(payload)) {
				t.Fatalf("bytes = %d/%d, want %d", final.BytesDone, final.BytesTotal, len(payload))
			}
			if len(final.Files) != 1 || final.Files[0].Name != "host.bin" || final.Files[0].Size != int64(len(payload)) {
				t.Fatalf("files = %+v", final.Files)
			}

			select {
			case err := <-devCh:
				if err != nil {
					t.Fatalf("device receive failed: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("device receive did not finish")
			}
			got := <-devData
			if !bytes.Equal(got, payload) {
				t.Fatalf("device received %d bytes, mismatch", len(got))
			}
		})

		t.Run(string(proto)+"_receive", func(t *testing.T) {
			server, device := newFakeSerialPortPair()
			defer server.Close()
			defer device.Close()
			tm := newTestTransferManager(server)

			devCh := make(chan error, 1)
			go func() {
				devCh <- deviceSend(proto, device, "device.bin", payload)
			}()

			st, err := tm.StartTransfer(TransferRequest{
				PortName:   "FAKE",
				Mode:       &serial.Mode{BaudRate: 115200, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit},
				Protocol:   proto,
				Direction:  TransferDirectionReceive,
				Timeout:    2 * time.Second,
				MaxRetries: 5,
			})
			if err != nil {
				t.Fatalf("StartTransfer failed: %v", err)
			}
			final := waitTransferFinished(t, tm, st.ID)
			if final.State != TransferStateCompleted {
				t.Fatalf("state = %s, error=%q", final.State, final.Error)
			}
			if final.BytesDone != int64(len(payload)) {
				t.Fatalf("bytesDone = %d, want %d", final.BytesDone, len(payload))
			}
			if proto != TransferProtocolXModem && final.BytesTotal != int64(len(payload)) {
				t.Fatalf("bytesTotal = %d, want %d", final.BytesTotal, len(payload))
			}
			if len(final.Files) != 1 {
				t.Fatalf("files = %+v, want 1 file", final.Files)
			}
			expectedName := "device.bin"
			if proto == TransferProtocolXModem {
				expectedName = "xmodem-received.bin"
			}
			if final.Files[0].Name != expectedName || final.Files[0].Size != int64(len(payload)) {
				t.Fatalf("file = %+v, want name=%s size=%d", final.Files[0], expectedName, len(payload))
			}
			downloadPath, ok := tm.TransferDownload(st.ID, expectedName)
			if !ok {
				t.Fatalf("download path not found for %s", expectedName)
			}
			got, err := os.ReadFile(downloadPath)
			if err != nil {
				t.Fatalf("read downloaded file: %v", err)
			}
			if !bytes.Equal(got, payload) {
				t.Fatalf("downloaded content mismatch: got %d bytes, want %d", len(got), len(payload))
			}

			select {
			case err := <-devCh:
				if err != nil {
					t.Fatalf("device send failed: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("device send did not finish")
			}

			if err := tm.CloseTransfer(st.ID); err != nil {
				t.Fatalf("CloseTransfer failed: %v", err)
			}
			if _, err := os.Stat(downloadPath); !os.IsNotExist(err) {
				t.Fatalf("download file still exists after close: %v", err)
			}
			if _, ok := tm.GetTransferStatus(st.ID); ok {
				t.Fatal("transfer status still present after close")
			}
		})
	}
}

func TestTransferManagerReceiveSanitizesFilename(t *testing.T) {
	server, device := newFakeSerialPortPair()
	defer server.Close()
	defer device.Close()
	tm := newTestTransferManager(server)
	payload := makeTestPayload(321)

	devCh := make(chan error, 1)
	go func() {
		devCh <- deviceSend(TransferProtocolYModem, device, "../evil.bin", payload)
	}()

	st, err := tm.StartTransfer(TransferRequest{
		PortName:   "FAKE",
		Mode:       &serial.Mode{BaudRate: 115200, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit},
		Protocol:   TransferProtocolYModem,
		Direction:  TransferDirectionReceive,
		Timeout:    2 * time.Second,
		MaxRetries: 5,
	})
	if err != nil {
		t.Fatalf("StartTransfer failed: %v", err)
	}
	final := waitTransferFinished(t, tm, st.ID)
	if final.State != TransferStateCompleted {
		t.Fatalf("state = %s, error=%q", final.State, final.Error)
	}
	if len(final.Files) != 1 || final.Files[0].Name != "evil.bin" {
		t.Fatalf("files = %+v, want sanitized name evil.bin", final.Files)
	}
	downloadPath, ok := tm.TransferDownload(st.ID, "evil.bin")
	if !ok {
		t.Fatal("sanitized download path not found")
	}
	if strings.Contains(filepath.Base(downloadPath), "..") {
		t.Fatalf("unsafe download path: %s", downloadPath)
	}
	got, err := os.ReadFile(downloadPath)
	if err != nil {
		t.Fatalf("read received file: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("received content mismatch")
	}
	select {
	case err := <-devCh:
		if err != nil {
			t.Fatalf("device send failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("device send did not finish")
	}
	_ = tm.CloseTransfer(st.ID)
}

func TestTransferManagerBusyAndCancel(t *testing.T) {
	server, device := newFakeSerialPortPair()
	defer server.Close()
	defer device.Close()
	tm := newTestTransferManager(server)
	// Device does nothing, so the sender waits for the initial 'C'.
	path := writeUploadFile(t, "host.bin", makeTestPayload(100))
	req := TransferRequest{
		PortName:   "FAKE",
		Mode:       &serial.Mode{BaudRate: 115200, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit},
		Protocol:   TransferProtocolXModem,
		Direction:  TransferDirectionSend,
		Files:      []TransferUploadFile{{Path: path, Name: "host.bin", Size: 100}},
		Timeout:    5 * time.Second,
		MaxRetries: 5,
	}
	st, err := tm.StartTransfer(req)
	if err != nil {
		t.Fatalf("StartTransfer failed: %v", err)
	}
	if _, err := tm.StartTransfer(req); !errors.Is(err, ErrTransferActive) {
		t.Fatalf("second StartTransfer error = %v, want ErrTransferActive", err)
	}
	if err := tm.CancelTransfer(st.ID); err != nil {
		t.Fatalf("CancelTransfer failed: %v", err)
	}
	final := waitTransferFinished(t, tm, st.ID)
	if final.State != TransferStateCancelled {
		t.Fatalf("state = %s, error=%q, want cancelled", final.State, final.Error)
	}
	if err := tm.CancelTransfer("no-such-id"); !errors.Is(err, ErrTransferNotFound) {
		t.Fatalf("CancelTransfer unknown error = %v, want ErrTransferNotFound", err)
	}
	if err := tm.CloseTransfer(st.ID); err != nil {
		t.Fatalf("CloseTransfer failed: %v", err)
	}
}

func TestTransferManagerInvalidRequest(t *testing.T) {
	tm := newTransferManager(&PortManager{sessions: make(map[string]*PortSession)})
	mode := &serial.Mode{BaudRate: 115200, DataBits: 8}
	path := writeUploadFile(t, "a.bin", []byte("x"))
	cases := []TransferRequest{
		{Mode: mode, Protocol: TransferProtocolXModem, Direction: TransferDirectionSend, Files: []TransferUploadFile{{Path: path, Name: "a.bin", Size: 1}}},
		{PortName: "P", Mode: nil, Protocol: TransferProtocolXModem, Direction: TransferDirectionSend, Files: []TransferUploadFile{{Path: path, Name: "a.bin", Size: 1}}},
		{PortName: "P", Mode: mode, Protocol: "bad", Direction: TransferDirectionSend, Files: []TransferUploadFile{{Path: path, Name: "a.bin", Size: 1}}},
		{PortName: "P", Mode: mode, Protocol: TransferProtocolXModem, Direction: "bad"},
		{PortName: "P", Mode: mode, Protocol: TransferProtocolXModem, Direction: TransferDirectionSend},
		{PortName: "P", Mode: mode, Protocol: TransferProtocolXModem, Direction: TransferDirectionSend, Files: []TransferUploadFile{{Path: path, Name: "a.bin", Size: 1}, {Path: path, Name: "b.bin", Size: 1}}},
		{PortName: "P", Mode: mode, Protocol: TransferProtocolXModem, Direction: TransferDirectionSend, Files: []TransferUploadFile{{Path: path, Name: "a.bin", Size: 1}}, XModemBlockSize: 999},
	}
	for i, req := range cases {
		if _, err := tm.StartTransfer(req); !errors.Is(err, ErrInvalidTransfer) {
			t.Fatalf("case %d error = %v, want ErrInvalidTransfer", i, err)
		}
	}
}
