package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	zmodem "github.com/xx25/go-zmodem"
)

// ZModemConfig configures a ZMODEM transfer.
type ZModemConfig struct {
	Timeout      time.Duration
	MaxRetries   int
	MaxFileSize  int64
	Use32BitCRC  bool
	MaxBlockSize int
}

func (c ZModemConfig) toLibraryConfig() *zmodem.Config {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxRetries := c.MaxRetries
	if maxRetries <= 0 {
		maxRetries = defaultMaxRetries
	}
	return &zmodem.Config{
		RecvTimeout:  timeout,
		MaxRetries:   maxRetries,
		MaxFileSize:  c.MaxFileSize,
		Use32BitCRC:  c.Use32BitCRC,
		MaxBlockSize: c.MaxBlockSize,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// ZModemFile describes a file to send with ZMODEM.
type ZModemFile struct {
	Name    string
	Size    int64
	ModTime time.Time
	Reader  io.Reader
}

// ZModemFileInfo describes an incoming ZMODEM file.
type ZModemFileInfo struct {
	Name      string
	Size      int64
	SizeKnown bool
	ModTime   time.Time
}

// ZModemResult describes a successfully received ZMODEM file.
type ZModemResult struct {
	ZModemFileInfo
	Bytes int64
}

// ZModemFileHandler opens a destination writer for an incoming file.
type ZModemFileHandler func(info ZModemFileInfo) (io.WriteCloser, error)

type zmodemSendHandler struct {
	files      []ZModemFile
	idx        int
	onProgress func(file string, sent, total int64)
}

func (h *zmodemSendHandler) NextFile() *zmodem.FileOffer {
	if h.idx >= len(h.files) {
		return nil
	}
	f := h.files[h.idx]
	h.idx++
	size := f.Size
	if size < 0 {
		size = 0
	}
	return &zmodem.FileOffer{
		Name:    f.Name,
		Size:    size,
		ModTime: f.ModTime,
		Mode:    0644,
		Reader:  f.Reader,
	}
}

func (h *zmodemSendHandler) AcceptFile(info zmodem.FileInfo) (io.WriteCloser, int64, error) {
	return nil, 0, errors.New("zmodem: unexpected file offer during send")
}

func (h *zmodemSendHandler) FileProgress(info zmodem.FileInfo, bytesTransferred int64) {
	if h.onProgress != nil {
		h.onProgress(info.Name, bytesTransferred, info.Size)
	}
}

func (h *zmodemSendHandler) FileCompleted(info zmodem.FileInfo, bytesTransferred int64, err error) {
}

type zmodemReceiveHandler struct {
	handler    ZModemFileHandler
	onProgress func(file string, received, total int64)
	mu         sync.Mutex
	results    []ZModemResult
}

func (h *zmodemReceiveHandler) NextFile() *zmodem.FileOffer {
	return nil
}

func (h *zmodemReceiveHandler) AcceptFile(info zmodem.FileInfo) (io.WriteCloser, int64, error) {
	if h.handler == nil {
		return nil, 0, zmodem.ErrSkip
	}
	w, err := h.handler(ZModemFileInfo{
		Name:      info.Name,
		Size:      info.Size,
		SizeKnown: true,
		ModTime:   info.ModTime,
	})
	if err != nil {
		return nil, 0, err
	}
	return w, 0, nil
}

func (h *zmodemReceiveHandler) FileProgress(info zmodem.FileInfo, bytesTransferred int64) {
	if h.onProgress != nil {
		h.onProgress(info.Name, bytesTransferred, info.Size)
	}
}

func (h *zmodemReceiveHandler) FileCompleted(info zmodem.FileInfo, bytesTransferred int64, err error) {
	if err != nil {
		return
	}
	h.mu.Lock()
	h.results = append(h.results, ZModemResult{
		ZModemFileInfo: ZModemFileInfo{
			Name:      info.Name,
			Size:      info.Size,
			SizeKnown: true,
			ModTime:   info.ModTime,
		},
		Bytes: bytesTransferred,
	})
	h.mu.Unlock()
}

// ZModemSend sends files using ZMODEM.
func ZModemSend(ctx context.Context, stream Stream, files []ZModemFile, cfg ZModemConfig, onProgress func(file string, sent, total int64)) error {
	log := logEntry("app.services.protocol.ZModemSend")
	if len(files) == 0 {
		return fmt.Errorf("%w: no files to send", ErrProtocol)
	}
	handler := &zmodemSendHandler{files: files, onProgress: onProgress}
	session := zmodem.NewSession(stream, handler, cfg.toLibraryConfig())
	if err := session.Send(ctx); err != nil {
		log.WithError(err).Debug("zmodem send failed")
		return err
	}
	log.Debug("zmodem send completed")
	return nil
}

// ZModemReceive receives files using ZMODEM.
func ZModemReceive(ctx context.Context, stream Stream, cfg ZModemConfig, handler ZModemFileHandler, onProgress func(file string, received, total int64)) ([]ZModemResult, error) {
	log := logEntry("app.services.protocol.ZModemReceive")
	if handler == nil {
		return nil, fmt.Errorf("%w: zmodem file handler is nil", ErrProtocol)
	}
	h := &zmodemReceiveHandler{handler: handler, onProgress: onProgress}
	session := zmodem.NewSession(stream, h, cfg.toLibraryConfig())
	err := session.Receive(ctx)
	h.mu.Lock()
	results := append([]ZModemResult(nil), h.results...)
	h.mu.Unlock()
	if err != nil {
		log.WithError(err).Debug("zmodem receive failed")
		return results, err
	}
	log.WithField("files", len(results)).Debug("zmodem receive completed")
	return results, nil
}
