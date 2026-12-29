package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/iceking2nd/remote-serial-port-server/app/services/protocol"
	"github.com/iceking2nd/remote-serial-port-server/global"
	"github.com/sirupsen/logrus"
	"go.bug.st/serial"
)

// TransferProtocol identifies a file transfer protocol.
type TransferProtocol string

const (
	TransferProtocolXModem TransferProtocol = "xmodem"
	TransferProtocolYModem TransferProtocol = "ymodem"
	TransferProtocolZModem TransferProtocol = "zmodem"
)

func (p TransferProtocol) valid() bool {
	switch p {
	case TransferProtocolXModem, TransferProtocolYModem, TransferProtocolZModem:
		return true
	default:
		return false
	}
}

// TransferDirection identifies the transfer direction from the browser's perspective.
type TransferDirection string

const (
	TransferDirectionSend    TransferDirection = "send"
	TransferDirectionReceive TransferDirection = "receive"
)

// TransferState is the lifecycle state of a transfer.
type TransferState string

const (
	TransferStateRunning   TransferState = "running"
	TransferStateCompleted TransferState = "completed"
	TransferStateFailed    TransferState = "failed"
	TransferStateCancelled TransferState = "cancelled"
)

// TransferFile describes a file involved in a transfer.
type TransferFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// TransferStatus is the JSON-visible snapshot of a transfer.
type TransferStatus struct {
	ID          string            `json:"id"`
	Port        string            `json:"port"`
	Protocol    TransferProtocol  `json:"protocol"`
	Direction   TransferDirection `json:"direction"`
	State       TransferState     `json:"state"`
	CurrentFile string            `json:"current_file"`
	BytesDone   int64             `json:"bytes_done"`
	BytesTotal  int64             `json:"bytes_total"`
	Files       []TransferFile    `json:"files"`
	Error       string            `json:"error,omitempty"`
	StartedAt   time.Time         `json:"started_at"`
	FinishedAt  *time.Time        `json:"finished_at,omitempty"`
}

// TransferUploadFile is a local file provided for a send transfer.
type TransferUploadFile struct {
	Path string
	Name string
	Size int64
}

// TransferRequest describes a transfer to start.
type TransferRequest struct {
	PortName        string
	Mode            *serial.Mode
	Protocol        TransferProtocol
	Direction       TransferDirection
	Files           []TransferUploadFile
	WorkDir         string
	XModemBlockSize int
	XModemChecksum  bool
	Timeout         time.Duration
	MaxRetries      int
}

var (
	// ErrInvalidTransfer is returned when a transfer request is invalid.
	ErrInvalidTransfer = errors.New("invalid transfer request")
	// ErrTransferNotFound is returned when a transfer ID does not exist.
	ErrTransferNotFound = errors.New("transfer not found")
)

// TransferManager manages active and recently completed file transfers.
type TransferManager struct {
	pm           *PortManager
	mu           sync.Mutex
	transfers    map[string]*transferSession
	cleanupAfter time.Duration
}

var defaultTransferManager *TransferManager
var transferOnce sync.Once

// GetTransferManager returns the singleton TransferManager instance.
func GetTransferManager() *TransferManager {
	transferOnce.Do(func() {
		defaultTransferManager = newTransferManager(GetPortManager())
	})
	return defaultTransferManager
}

func newTransferManager(pm *PortManager) *TransferManager {
	return &TransferManager{
		pm:           pm,
		transfers:    make(map[string]*transferSession),
		cleanupAfter: 30 * time.Minute,
	}
}

type transferSession struct {
	mu         sync.RWMutex
	status     TransferStatus
	cancelled  bool
	workDir    string
	fileDone   map[string]int64
	fileTotal  map[string]int64
	downloads  map[string]string
	usedNames  map[string]bool
	listed     map[string]bool
	nameMap    map[string]string
	savedNames []string

	cancel       context.CancelFunc
	route        *TransferIO
	portSession  *PortSession
	subscriberID string
	done         chan struct{}
}

func newTransferSession(id string, req TransferRequest, workDir string) *transferSession {
	s := &transferSession{
		status: TransferStatus{
			ID:        id,
			Port:      req.PortName,
			Protocol:  req.Protocol,
			Direction: req.Direction,
			State:     TransferStateRunning,
			StartedAt: time.Now(),
		},
		workDir:   workDir,
		fileDone:  make(map[string]int64),
		fileTotal: make(map[string]int64),
		downloads: make(map[string]string),
		usedNames: make(map[string]bool),
		listed:    make(map[string]bool),
		nameMap:   make(map[string]string),
		done:      make(chan struct{}),
	}
	if req.Direction == TransferDirectionSend {
		for _, f := range req.Files {
			s.status.Files = append(s.status.Files, TransferFile{Name: f.Name, Size: f.Size})
			s.fileTotal[f.Name] = f.Size
			s.listed[f.Name] = true
		}
		s.recomputeLocked()
	}
	return s
}

// SanitizeFileName returns a safe base filename for received files.
func SanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		name = name[idx+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		if strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "received.bin"
	}
	if len(name) > 255 {
		ext := filepath.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		name = name[:255-len(ext)] + ext
	}
	return name
}

func validateTransferRequest(req TransferRequest) error {
	if req.PortName == "" {
		return fmt.Errorf("%w: port is required", ErrInvalidTransfer)
	}
	if req.Mode == nil {
		return fmt.Errorf("%w: serial mode is required", ErrInvalidTransfer)
	}
	if !req.Protocol.valid() {
		return fmt.Errorf("%w: unsupported protocol %q", ErrInvalidTransfer, req.Protocol)
	}
	switch req.Direction {
	case TransferDirectionSend, TransferDirectionReceive:
	default:
		return fmt.Errorf("%w: unsupported direction %q", ErrInvalidTransfer, req.Direction)
	}
	if req.Direction == TransferDirectionSend {
		if len(req.Files) == 0 {
			return fmt.Errorf("%w: at least one file is required", ErrInvalidTransfer)
		}
		if req.Protocol == TransferProtocolXModem && len(req.Files) > 1 {
			return fmt.Errorf("%w: xmodem supports only one file", ErrInvalidTransfer)
		}
		for _, f := range req.Files {
			if f.Path == "" || f.Name == "" {
				return fmt.Errorf("%w: file path and name are required", ErrInvalidTransfer)
			}
			if f.Size < 0 {
				return fmt.Errorf("%w: invalid file size", ErrInvalidTransfer)
			}
		}
	}
	if req.XModemBlockSize != 0 && req.XModemBlockSize != 128 && req.XModemBlockSize != 1024 {
		return fmt.Errorf("%w: invalid xmodem block size %d", ErrInvalidTransfer, req.XModemBlockSize)
	}
	return nil
}

// StartTransfer opens (or reuses) the serial port, takes exclusive ownership of
// its data path, and launches the protocol engine in the background.
func (tm *TransferManager) StartTransfer(req TransferRequest) (*TransferStatus, error) {
	log := global.Log.WithField("function", "app.services.TransferManager.StartTransfer")
	if err := validateTransferRequest(req); err != nil {
		return nil, err
	}
	tm.sweep()

	id := uuid.New().String()
	workDir := req.WorkDir
	if workDir == "" {
		dir, err := os.MkdirTemp("", "rsps-transfer-")
		if err != nil {
			return nil, fmt.Errorf("create transfer workdir: %w", err)
		}
		workDir = dir
	}
	cleanupWorkDir := true
	defer func() {
		if cleanupWorkDir {
			_ = os.RemoveAll(workDir)
		}
	}()

	log = log.WithFields(logrus.Fields{
		"id":        id,
		"port":      req.PortName,
		"protocol":  req.Protocol,
		"direction": req.Direction,
	})

	subscriber := &Subscriber{ID: "transfer-" + id, Send: make(chan []byte, 1)}
	portSession, err := tm.pm.OpenPort(req.PortName, req.Mode, subscriber)
	if err != nil {
		log.WithError(err).Warn("failed to open serial port for transfer")
		return nil, err
	}
	tio, err := portSession.BeginTransfer()
	if err != nil {
		tm.pm.RemoveSubscriber(req.PortName, subscriber.ID)
		log.WithError(err).Warn("failed to start transfer route")
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	sess := newTransferSession(id, req, workDir)
	sess.portSession = portSession
	sess.subscriberID = subscriber.ID
	sess.route = tio
	sess.cancel = cancel

	tm.mu.Lock()
	tm.transfers[id] = sess
	tm.mu.Unlock()
	cleanupWorkDir = false

	go tm.run(ctx, sess, req, tio)

	st := sess.snapshot()
	log.Info("transfer started")
	return &st, nil
}

func (tm *TransferManager) run(ctx context.Context, sess *transferSession, req TransferRequest, tio *TransferIO) {
	log := global.Log.WithFields(logrus.Fields{
		"function":  "app.services.TransferManager.run",
		"id":        sess.status.ID,
		"port":      req.PortName,
		"protocol":  req.Protocol,
		"direction": req.Direction,
	})

	var err error
	switch req.Protocol {
	case TransferProtocolXModem:
		if req.Direction == TransferDirectionSend {
			err = tm.runXModemSend(sess, req, tio)
		} else {
			err = tm.runXModemReceive(sess, req, tio)
		}
	case TransferProtocolYModem:
		if req.Direction == TransferDirectionSend {
			err = tm.runYModemSend(sess, req, tio)
		} else {
			err = tm.runYModemReceive(sess, req, tio)
		}
	case TransferProtocolZModem:
		if req.Direction == TransferDirectionSend {
			err = tm.runZModemSend(ctx, sess, req, tio)
		} else {
			err = tm.runZModemReceive(ctx, sess, req, tio)
		}
	default:
		err = fmt.Errorf("%w: unsupported protocol %q", ErrInvalidTransfer, req.Protocol)
	}

	sess.mu.RLock()
	cancelled := sess.cancelled
	sess.mu.RUnlock()

	sess.cancel()
	tm.pm.RemoveSubscriber(req.PortName, sess.subscriberID)
	sess.portSession.EndTransfer(tio)

	now := time.Now()
	sess.mu.Lock()
	sess.status.FinishedAt = &now
	switch {
	case cancelled || errors.Is(err, ErrTransferCancelled) || errors.Is(err, context.Canceled):
		sess.status.State = TransferStateCancelled
		sess.status.Error = ""
	case err != nil:
		sess.status.State = TransferStateFailed
		sess.status.Error = err.Error()
	default:
		sess.status.State = TransferStateCompleted
	}
	bytesDone := sess.status.BytesDone
	sess.mu.Unlock()

	switch sess.state() {
	case TransferStateCancelled:
		log.Info("transfer cancelled")
	case TransferStateFailed:
		log.WithError(err).Error("transfer failed")
	default:
		log.WithField("bytes", bytesDone).Info("transfer completed")
	}

	if req.Direction == TransferDirectionSend {
		_ = os.RemoveAll(sess.workDir)
	}
	close(sess.done)
}

func (s *transferSession) state() TransferState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status.State
}

func (s *transferSession) snapshot() TransferStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := s.status
	st.Files = append([]TransferFile(nil), s.status.Files...)
	return st
}

func (s *transferSession) recomputeLocked() {
	var done, total int64
	for _, v := range s.fileDone {
		done += v
	}
	for _, v := range s.fileTotal {
		total += v
	}
	s.status.BytesDone = done
	s.status.BytesTotal = total
}

func (s *transferSession) reportProgress(file string, done, total int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mapped := s.nameMap[file]; mapped != "" {
		file = mapped
	}
	if done < 0 {
		done = 0
	}
	s.fileDone[file] = done
	if total > 0 {
		s.fileTotal[file] = total
	}
	s.status.CurrentFile = file
	s.recomputeLocked()
}

func (s *transferSession) reserveNameLocked(original string) string {
	base := SanitizeFileName(original)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := base
	for i := 1; s.usedNames[name]; i++ {
		name = fmt.Sprintf("%s(%d)%s", stem, i, ext)
	}
	s.usedNames[name] = true
	s.savedNames = append(s.savedNames, name)
	return name
}

func (s *transferSession) reserveReceivedName(original string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := s.reserveNameLocked(original)
	s.nameMap[original] = saved
	return saved
}

func (s *transferSession) openReceivedFile(original string) (io.WriteCloser, error) {
	s.mu.Lock()
	saved := s.reserveNameLocked(original)
	s.nameMap[original] = saved
	path := filepath.Join(s.workDir, saved)
	s.mu.Unlock()

	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create received file: %w", err)
	}
	return f, nil
}

func (s *transferSession) resultSavedName(original string, index int) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if index < len(s.savedNames) {
		return s.savedNames[index]
	}
	if mapped := s.nameMap[original]; mapped != "" {
		return mapped
	}
	return SanitizeFileName(original)
}

func (s *transferSession) addReceivedFile(name, path string, size int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloads[name] = path
	if !s.listed[name] {
		s.status.Files = append(s.status.Files, TransferFile{Name: name, Size: size})
		s.listed[name] = true
	}
	s.fileDone[name] = size
	s.recomputeLocked()
}

func (tm *TransferManager) runXModemSend(sess *transferSession, req TransferRequest, tio *TransferIO) error {
	log := global.Log.WithField("function", "app.services.TransferManager.runXModemSend")
	f := req.Files[0]
	file, err := os.Open(f.Path)
	if err != nil {
		return fmt.Errorf("open upload file: %w", err)
	}
	defer file.Close()

	cfg := protocol.XModemConfig{
		BlockSize:  req.XModemBlockSize,
		Checksum:   req.XModemChecksum,
		Timeout:    req.Timeout,
		MaxRetries: req.MaxRetries,
	}
	sent, err := protocol.XModemSend(tio, file, cfg, func(n int64) {
		sess.reportProgress(f.Name, n, f.Size)
	})
	if err != nil {
		return err
	}
	sess.reportProgress(f.Name, sent, f.Size)
	log.WithFields(logrus.Fields{"file": f.Name, "bytes": sent}).Debug("xmodem send finished")
	return nil
}

func (tm *TransferManager) runXModemReceive(sess *transferSession, req TransferRequest, tio *TransferIO) error {
	log := global.Log.WithField("function", "app.services.TransferManager.runXModemReceive")
	saved := sess.reserveReceivedName("xmodem-received.bin")
	path := filepath.Join(sess.workDir, saved)
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create received file: %w", err)
	}

	cfg := protocol.XModemConfig{
		BlockSize:  req.XModemBlockSize,
		Checksum:   req.XModemChecksum,
		Timeout:    req.Timeout,
		MaxRetries: req.MaxRetries,
	}
	received, err := protocol.XModemReceive(tio, file, cfg, func(n int64) {
		sess.reportProgress(saved, n, 0)
	})
	closeErr := file.Close()
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	sess.addReceivedFile(saved, path, received)
	log.WithFields(logrus.Fields{"file": saved, "bytes": received}).Debug("xmodem receive finished")
	return nil
}

func (tm *TransferManager) openUploadFiles(req TransferRequest) ([]*os.File, []protocol.YModemFile, error) {
	files := make([]protocol.YModemFile, 0, len(req.Files))
	opened := make([]*os.File, 0, len(req.Files))
	for _, uf := range req.Files {
		fh, err := os.Open(uf.Path)
		if err != nil {
			for _, f := range opened {
				_ = f.Close()
			}
			return nil, nil, fmt.Errorf("open upload file %s: %w", uf.Name, err)
		}
		opened = append(opened, fh)
		var modTime time.Time
		size := uf.Size
		if st, err := fh.Stat(); err == nil {
			modTime = st.ModTime()
			if size < 0 {
				size = st.Size()
			}
		}
		files = append(files, protocol.YModemFile{
			Name:    uf.Name,
			Size:    size,
			ModTime: modTime,
			Reader:  fh,
		})
	}
	return opened, files, nil
}

func (tm *TransferManager) runYModemSend(sess *transferSession, req TransferRequest, tio *TransferIO) error {
	opened, files, err := tm.openUploadFiles(req)
	if err != nil {
		return err
	}
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()

	cfg := protocol.YModemConfig{Timeout: req.Timeout, MaxRetries: req.MaxRetries}
	_, err = protocol.YModemSend(tio, files, cfg, func(file string, sent, total int64) {
		sess.reportProgress(file, sent, total)
	})
	return err
}

func (tm *TransferManager) runYModemReceive(sess *transferSession, req TransferRequest, tio *TransferIO) error {
	cfg := protocol.YModemConfig{Timeout: req.Timeout, MaxRetries: req.MaxRetries}
	handler := func(info protocol.YModemFileInfo) (io.WriteCloser, error) {
		return sess.openReceivedFile(info.Name)
	}
	results, err := protocol.YModemReceive(tio, cfg, handler, func(file string, received, total int64) {
		sess.reportProgress(file, received, total)
	})
	if err != nil {
		return err
	}
	for i, res := range results {
		saved := sess.resultSavedName(res.Name, i)
		sess.addReceivedFile(saved, filepath.Join(sess.workDir, saved), res.Bytes)
	}
	return nil
}

func (tm *TransferManager) openZModemFiles(req TransferRequest) ([]*os.File, []protocol.ZModemFile, error) {
	files := make([]protocol.ZModemFile, 0, len(req.Files))
	opened := make([]*os.File, 0, len(req.Files))
	for _, uf := range req.Files {
		fh, err := os.Open(uf.Path)
		if err != nil {
			for _, f := range opened {
				_ = f.Close()
			}
			return nil, nil, fmt.Errorf("open upload file %s: %w", uf.Name, err)
		}
		opened = append(opened, fh)
		var modTime time.Time
		size := uf.Size
		if st, err := fh.Stat(); err == nil {
			modTime = st.ModTime()
			if size < 0 {
				size = st.Size()
			}
		}
		files = append(files, protocol.ZModemFile{
			Name:    uf.Name,
			Size:    size,
			ModTime: modTime,
			Reader:  fh,
		})
	}
	return opened, files, nil
}

func (tm *TransferManager) runZModemSend(ctx context.Context, sess *transferSession, req TransferRequest, tio *TransferIO) error {
	opened, files, err := tm.openZModemFiles(req)
	if err != nil {
		return err
	}
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()

	cfg := protocol.ZModemConfig{Timeout: req.Timeout, MaxRetries: req.MaxRetries}
	return protocol.ZModemSend(ctx, tio, files, cfg, func(file string, sent, total int64) {
		sess.reportProgress(file, sent, total)
	})
}

func (tm *TransferManager) runZModemReceive(ctx context.Context, sess *transferSession, req TransferRequest, tio *TransferIO) error {
	cfg := protocol.ZModemConfig{Timeout: req.Timeout, MaxRetries: req.MaxRetries}
	handler := func(info protocol.ZModemFileInfo) (io.WriteCloser, error) {
		return sess.openReceivedFile(info.Name)
	}
	results, err := protocol.ZModemReceive(ctx, tio, cfg, handler, func(file string, received, total int64) {
		sess.reportProgress(file, received, total)
	})
	if err != nil {
		return err
	}
	for i, res := range results {
		saved := sess.resultSavedName(res.Name, i)
		sess.addReceivedFile(saved, filepath.Join(sess.workDir, saved), res.Bytes)
	}
	return nil
}

// GetTransferStatus returns a snapshot of a transfer.
func (tm *TransferManager) GetTransferStatus(id string) (TransferStatus, bool) {
	tm.mu.Lock()
	sess, ok := tm.transfers[id]
	tm.mu.Unlock()
	if !ok {
		return TransferStatus{}, false
	}
	return sess.snapshot(), true
}

// TransferDownload returns the local path of a received file.
func (tm *TransferManager) TransferDownload(id, name string) (string, bool) {
	tm.mu.Lock()
	sess, ok := tm.transfers[id]
	tm.mu.Unlock()
	if !ok {
		return "", false
	}
	sess.mu.RLock()
	path, ok := sess.downloads[name]
	sess.mu.RUnlock()
	return path, ok
}

// CancelTransfer cancels a running transfer.
func (tm *TransferManager) CancelTransfer(id string) error {
	log := global.Log.WithField("function", "app.services.TransferManager.CancelTransfer")
	tm.mu.Lock()
	sess, ok := tm.transfers[id]
	tm.mu.Unlock()
	if !ok {
		return ErrTransferNotFound
	}

	sess.mu.Lock()
	if sess.status.State != TransferStateRunning {
		sess.mu.Unlock()
		return nil
	}
	sess.cancelled = true
	cancel := sess.cancel
	route := sess.route
	sess.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if route != nil {
		route.Cancel()
	}
	log.WithField("id", id).Info("cancelling transfer")
	return nil
}

// CloseTransfer releases a transfer and deletes its working directory.
func (tm *TransferManager) CloseTransfer(id string) error {
	log := global.Log.WithField("function", "app.services.TransferManager.CloseTransfer")
	tm.mu.Lock()
	sess, ok := tm.transfers[id]
	tm.mu.Unlock()
	if !ok {
		return ErrTransferNotFound
	}

	if sess.state() == TransferStateRunning {
		_ = tm.CancelTransfer(id)
	}
	select {
	case <-sess.done:
	case <-time.After(5 * time.Second):
		log.WithField("id", id).Warn("timed out waiting for transfer to stop before close")
	}

	tm.mu.Lock()
	delete(tm.transfers, id)
	tm.mu.Unlock()

	if sess.workDir != "" {
		if err := os.RemoveAll(sess.workDir); err != nil {
			log.WithError(err).WithField("id", id).Warn("failed to remove transfer workdir")
		}
	}
	return nil
}

func (tm *TransferManager) sweep() {
	if tm.cleanupAfter <= 0 {
		return
	}
	now := time.Now()
	var dirs []string
	tm.mu.Lock()
	for id, sess := range tm.transfers {
		sess.mu.RLock()
		state := sess.status.State
		finished := sess.status.FinishedAt
		sess.mu.RUnlock()
		if state != TransferStateRunning && finished != nil && now.Sub(*finished) > tm.cleanupAfter {
			delete(tm.transfers, id)
			dirs = append(dirs, sess.workDir)
		}
	}
	tm.mu.Unlock()
	for _, dir := range dirs {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
}
