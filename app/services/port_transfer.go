package services

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/iceking2nd/remote-serial-port-server/global"
)

var (
	// ErrTransferActive is returned when a port already has an active transfer.
	ErrTransferActive = errors.New("port transfer already active")
	// ErrTransferCancelled is returned when a transfer stream is cancelled.
	ErrTransferCancelled = errors.New("transfer cancelled")
	// ErrTransferClosed is returned when a transfer stream is closed.
	ErrTransferClosed = errors.New("transfer stream closed")
)

type transferRoute struct {
	chunks     chan []byte
	done       chan struct{}
	cancel     chan struct{}
	doneOnce   sync.Once
	cancelOnce sync.Once
}

func (r *transferRoute) closeDone() {
	r.doneOnce.Do(func() {
		close(r.done)
	})
}

func (r *transferRoute) closeCancel() {
	r.cancelOnce.Do(func() {
		close(r.cancel)
	})
}

// TransferIO adapts a PortSession to a deadline-aware byte stream used by
// protocol engines during a file transfer.
type TransferIO struct {
	session  *PortSession
	route    *transferRoute
	deadline time.Time
	leftover []byte
}

// BeginTransfer takes exclusive ownership of the serial port data path.
func (ps *PortSession) BeginTransfer() (*TransferIO, error) {
	log := global.Log.WithField("function", "app.services.PortSession.BeginTransfer")

	ps.writeMu.Lock()
	defer ps.writeMu.Unlock()
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if ps.transfer != nil {
		return nil, ErrTransferActive
	}
	route := &transferRoute{
		chunks: make(chan []byte, 256),
		done:   make(chan struct{}),
		cancel: make(chan struct{}),
	}
	ps.transfer = route
	log.WithField("port", ps.PortName).Debug("transfer route started")
	return &TransferIO{session: ps, route: route}, nil
}

// EndTransfer releases the transfer route. It is safe to call more than once.
func (ps *PortSession) EndTransfer(tio *TransferIO) {
	if tio == nil || tio.route == nil {
		return
	}
	log := global.Log.WithField("function", "app.services.PortSession.EndTransfer")

	ps.mu.Lock()
	if ps.transfer == tio.route {
		ps.transfer = nil
		tio.route.closeDone()
		log.WithField("port", ps.PortName).Debug("transfer route ended")
	}
	ps.mu.Unlock()
}

// SetReadDeadline sets the deadline for future Read calls.
func (tio *TransferIO) SetReadDeadline(deadline time.Time) error {
	tio.deadline = deadline
	return nil
}

// Read reads bytes routed from the serial port.
func (tio *TransferIO) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(tio.leftover) > 0 {
		n := copy(p, tio.leftover)
		tio.leftover = tio.leftover[n:]
		return n, nil
	}

	select {
	case <-tio.route.cancel:
		return 0, ErrTransferCancelled
	default:
	}

	var timer *time.Timer
	var timeout <-chan time.Time
	if !tio.deadline.IsZero() {
		d := time.Until(tio.deadline)
		if d <= 0 {
			return 0, os.ErrDeadlineExceeded
		}
		timer = time.NewTimer(d)
		timeout = timer.C
		defer timer.Stop()
	}

	select {
	case data := <-tio.route.chunks:
		n := copy(p, data)
		if n < len(data) {
			tio.leftover = append(tio.leftover[:0], data[n:]...)
		}
		return n, nil
	case <-tio.route.cancel:
		return 0, ErrTransferCancelled
	case <-tio.route.done:
		return 0, ErrTransferClosed
	case <-timeout:
		return 0, os.ErrDeadlineExceeded
	}
}

// Write writes bytes to the serial port while the transfer route is active.
func (tio *TransferIO) Write(p []byte) (int, error) {
	select {
	case <-tio.route.cancel:
		return 0, ErrTransferCancelled
	case <-tio.route.done:
		return 0, ErrTransferClosed
	default:
	}

	tio.session.writeMu.Lock()
	defer tio.session.writeMu.Unlock()

	select {
	case <-tio.route.cancel:
		return 0, ErrTransferCancelled
	case <-tio.route.done:
		return 0, ErrTransferClosed
	default:
	}
	return tio.session.Port.Write(p)
}

// Cancel aborts the transfer stream and unblocks pending reads.
func (tio *TransferIO) Cancel() {
	if tio == nil || tio.route == nil {
		return
	}
	tio.route.closeCancel()
}

var _ io.ReadWriter = (*TransferIO)(nil)
