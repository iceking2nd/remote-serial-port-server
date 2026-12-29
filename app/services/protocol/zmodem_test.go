package protocol

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"
)

type zmodemCollectHandler struct {
	mu    sync.Mutex
	files map[string]*bufferWriteCloser
}

func newZModemCollectHandler() *zmodemCollectHandler {
	return &zmodemCollectHandler{files: make(map[string]*bufferWriteCloser)}
}

func (h *zmodemCollectHandler) open(info ZModemFileInfo) (io.WriteCloser, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := &bufferWriteCloser{}
	h.files[info.Name] = w
	return w, nil
}

func (h *zmodemCollectHandler) get(name string) *bufferWriteCloser {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.files[name]
}

func TestZModemLoopback(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := ZModemConfig{Timeout: 3 * time.Second, MaxRetries: 5}
	payload := testPayload(5000)
	handler := newZModemCollectHandler()

	type result struct {
		res []ZModemResult
		err error
	}
	ch := make(chan result, 1)
	go func() {
		res, err := ZModemReceive(context.Background(), receiverStream, cfg, handler.open, nil)
		ch <- result{res: res, err: err}
	}()

	sentFiles := []ZModemFile{{
		Name:    "firmware.bin",
		Size:    int64(len(payload)),
		ModTime: time.Unix(1700000000, 0),
		Reader:  bytes.NewReader(payload),
	}}
	if err := ZModemSend(context.Background(), senderStream, sentFiles, cfg, nil); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("receive failed: %v", res.err)
	}
	if len(res.res) != 1 {
		t.Fatalf("results = %d, want 1", len(res.res))
	}
	if res.res[0].Name != "firmware.bin" || res.res[0].Bytes != int64(len(payload)) {
		t.Fatalf("unexpected result: %+v", res.res[0])
	}
	got := handler.get("firmware.bin")
	if got == nil {
		t.Fatal("file not received")
	}
	if !bytes.Equal(got.Bytes(), payload) {
		t.Fatalf("payload mismatch: got %d bytes, want %d", got.Len(), len(payload))
	}
}

func TestZModemLoopbackBatchAndProgress(t *testing.T) {
	senderStream, receiverStream := newStreamPair(t)
	cfg := ZModemConfig{Timeout: 3 * time.Second, MaxRetries: 5}

	type fileSpec struct {
		name string
		data []byte
	}
	specs := []fileSpec{
		{name: "a.bin", data: testPayload(700)},
		{name: "b.txt", data: testPayload(2000)},
	}
	var wgMu sync.Mutex
	recvLast := map[string]int64{}
	progress := func(file string, done, total int64) {
		wgMu.Lock()
		recvLast[file] = done
		wgMu.Unlock()
	}
	handler := newZModemCollectHandler()

	type result struct {
		res []ZModemResult
		err error
	}
	ch := make(chan result, 1)
	go func() {
		res, err := ZModemReceive(context.Background(), receiverStream, cfg, handler.open, progress)
		ch <- result{res: res, err: err}
	}()

	files := make([]ZModemFile, 0, len(specs))
	for _, s := range specs {
		files = append(files, ZModemFile{
			Name:    s.name,
			Size:    int64(len(s.data)),
			ModTime: time.Unix(1700000000, 0),
			Reader:  bytes.NewReader(s.data),
		})
	}
	if err := ZModemSend(context.Background(), senderStream, files, cfg, nil); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("receive failed: %v", res.err)
	}
	if len(res.res) != len(specs) {
		t.Fatalf("results = %d, want %d", len(res.res), len(specs))
	}
	for i, spec := range specs {
		if res.res[i].Name != spec.name || res.res[i].Bytes != int64(len(spec.data)) {
			t.Fatalf("result[%d] = %+v, want name=%s bytes=%d", i, res.res[i], spec.name, len(spec.data))
		}
		got := handler.get(spec.name)
		if got == nil || !bytes.Equal(got.Bytes(), spec.data) {
			t.Fatalf("file %s mismatch", spec.name)
		}
	}
	wgMu.Lock()
	defer wgMu.Unlock()
	for _, spec := range specs {
		if recvLast[spec.name] != int64(len(spec.data)) {
			t.Fatalf("progress for %s = %d, want %d", spec.name, recvLast[spec.name], len(spec.data))
		}
	}
}
