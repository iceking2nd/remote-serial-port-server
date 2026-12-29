package protocol

import (
	"bytes"
	"io"
	"sync"
	"testing"
	"time"
)

type bufferWriteCloser struct {
	bytes.Buffer
	closed bool
}

func (b *bufferWriteCloser) Close() error {
	b.closed = true
	return nil
}

type collectHandler struct {
	mu      sync.Mutex
	files   map[string]*bufferWriteCloser
	order   []string
	openErr error
}

func newCollectHandler() *collectHandler {
	return &collectHandler{files: make(map[string]*bufferWriteCloser)}
}

func (h *collectHandler) open(info YModemFileInfo) (io.WriteCloser, error) {
	if h.openErr != nil {
		return nil, h.openErr
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	w := &bufferWriteCloser{}
	h.files[info.Name] = w
	h.order = append(h.order, info.Name)
	return w, nil
}

func (h *collectHandler) get(name string) *bufferWriteCloser {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.files[name]
}

func TestYModemLoopbackSingleFile(t *testing.T) {
	for _, bs := range []int{128, 1024} {
		for _, size := range []int{1, 128, 129, 1024, 2048 + 7} {
			t.Run("bs"+itoa(bs)+"_size"+itoa(size), func(t *testing.T) {
				senderStream, receiverStream := newStreamPair(t)
				cfg := YModemConfig{BlockSize: bs, Timeout: 2 * time.Second, MaxRetries: 5}
				payload := testPayload(size)
				handler := newCollectHandler()

				type result struct {
					res []YModemResult
					err error
				}
				ch := make(chan result, 1)
				go func() {
					res, err := YModemReceive(receiverStream, cfg, handler.open, nil)
					ch <- result{res: res, err: err}
				}()

				sent, err := YModemSend(senderStream, []YModemFile{{
					Name:    "firmware.bin",
					Size:    int64(size),
					ModTime: time.Unix(1700000000, 0),
					Reader:  bytes.NewReader(payload),
				}}, cfg, nil)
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
				if len(res.res) != 1 {
					t.Fatalf("results = %d, want 1", len(res.res))
				}
				if res.res[0].Name != "firmware.bin" {
					t.Fatalf("name = %q", res.res[0].Name)
				}
				if res.res[0].Size != int64(size) {
					t.Fatalf("result size = %d, want %d", res.res[0].Size, size)
				}
				if res.res[0].Bytes != int64(size) {
					t.Fatalf("result bytes = %d, want %d", res.res[0].Bytes, size)
				}
				got := handler.get("firmware.bin")
				if got == nil {
					t.Fatal("file not received")
				}
				if !got.closed {
					t.Fatal("received file was not closed")
				}
				if !bytes.Equal(got.Bytes(), payload) {
					t.Fatalf("payload mismatch: got %d bytes, want %d", got.Len(), len(payload))
				}
			})
		}
	}
}

func TestYModemLoopbackBatch(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := YModemConfig{BlockSize: 128, Timeout: 2 * time.Second, MaxRetries: 5}

	type fileSpec struct {
		name string
		data []byte
	}
	specs := []fileSpec{
		{name: "boot.bin", data: testPayload(300)},
		{name: "empty.txt", data: []byte{}},
		{name: "config.json", data: testPayload(129)},
	}
	files := make([]YModemFile, 0, len(specs))
	var total int64
	for _, s := range specs {
		files = append(files, YModemFile{
			Name:    s.name,
			Size:    int64(len(s.data)),
			ModTime: time.Unix(1700000000, 0),
			Reader:  bytes.NewReader(s.data),
		})
		total += int64(len(s.data))
	}
	handler := newCollectHandler()

	type result struct {
		res []YModemResult
		err error
	}
	ch := make(chan result, 1)
	go func() {
		res, err := YModemReceive(receiverStream, cfg, handler.open, nil)
		ch <- result{res: res, err: err}
	}()

	sent, err := YModemSend(senderStream, files, cfg, nil)
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("receive failed: %v", res.err)
	}
	if sent != total {
		t.Fatalf("sent = %d, want %d", sent, total)
	}
	if len(res.res) != len(specs) {
		t.Fatalf("results = %d, want %d", len(res.res), len(specs))
	}
	for i, spec := range specs {
		if res.res[i].Name != spec.name || res.res[i].Bytes != int64(len(spec.data)) {
			t.Fatalf("result[%d] = %+v, want name=%s bytes=%d", i, res.res[i], spec.name, len(spec.data))
		}
		got := handler.get(spec.name)
		if got == nil {
			t.Fatalf("file %s not received", spec.name)
		}
		if !got.closed {
			t.Fatalf("file %s not closed", spec.name)
		}
		if !bytes.Equal(got.Bytes(), spec.data) {
			t.Fatalf("file %s payload mismatch", spec.name)
		}
	}
}

func TestYModemProgress(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := YModemConfig{BlockSize: 128, Timeout: 2 * time.Second, MaxRetries: 5}
	payload := testPayload(333)
	handler := newCollectHandler()

	var mu sync.Mutex
	sendLast := map[string]int64{}
	recvLast := map[string]int64{}
	sendProgress := func(file string, done, total int64) {
		mu.Lock()
		sendLast[file] = done
		mu.Unlock()
	}
	recvProgress := func(file string, done, total int64) {
		mu.Lock()
		recvLast[file] = done
		mu.Unlock()
	}

	type result struct {
		res []YModemResult
		err error
	}
	ch := make(chan result, 1)
	go func() {
		res, err := YModemReceive(receiverStream, cfg, handler.open, recvProgress)
		ch <- result{res: res, err: err}
	}()

	_, err := YModemSend(senderStream, []YModemFile{{
		Name:    "data.bin",
		Size:    int64(len(payload)),
		ModTime: time.Unix(1700000000, 0),
		Reader:  bytes.NewReader(payload),
	}}, cfg, sendProgress)
	if err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("receive failed: %v", res.err)
	}
	mu.Lock()
	defer mu.Unlock()
	if sendLast["data.bin"] != int64(len(payload)) {
		t.Fatalf("send progress last = %d, want %d", sendLast["data.bin"], len(payload))
	}
	if recvLast["data.bin"] != int64(len(payload)) {
		t.Fatalf("receive progress last = %d, want %d", recvLast["data.bin"], len(payload))
	}
}
