package hfhub

import (
	"io"
	"sync"
)

// ProgressAction represents the current phase or state of a progress tracking operation.
type ProgressAction string

const (
	// ActionDiscover indicates that the system is discovering files or calculating total sizes.
	ActionDiscover ProgressAction = "discover"
	// ActionStart indicates that the operation has commenced.
	ActionStart ProgressAction = "start"
	// ActionUpdate indicates a progress update with the number of bytes processed.
	ActionUpdate ProgressAction = "update"
	// ActionDone indicates that the operation completed successfully.
	ActionDone ProgressAction = "done"
	// ActionError indicates that the operation failed.
	ActionError ProgressAction = "error"
)

// ProgressEvent encapsulates status information and metrics for an ongoing operation.
type ProgressEvent struct {
	Action     ProgressAction
	Path       string
	TotalBytes int64
	BytesDone  int64
	Message    string
	Error      error
}

// ProgressCallback defines the signature for functions that receive progress updates.
type ProgressCallback func(ProgressEvent)

// progressTracker manages the state of a single tracked operation and dispatches updates to a callback.
type progressTracker struct {
	path       string
	totalBytes int64
	bytesDone  int64
	cb         ProgressCallback
	mu         sync.Mutex
}

// trackReader wraps an io.Reader to automatically track progress during read operations.
type trackReader struct {
	r  io.Reader
	pt *progressTracker
}

// Read reads data into p and updates the progress tracker with the number of bytes read.
func (tr *trackReader) Read(p []byte) (int, error) {
	n, err := tr.r.Read(p)
	if n > 0 && tr.pt != nil {
		tr.pt.Add(n)
	}
	return n, err
}

// trackWriter wraps an io.Writer to automatically track progress during write operations.
type trackWriter struct {
	w  io.Writer
	pt *progressTracker
}

// Add increments the count of processed bytes and triggers the progress callback with an update event.
func (pt *progressTracker) Add(n int) {
	if pt == nil || pt.cb == nil {
		return
	}
	pt.mu.Lock()
	pt.bytesDone += int64(n)
	bd := pt.bytesDone
	pt.mu.Unlock()

	pt.cb(ProgressEvent{
		Action:     ActionUpdate,
		Path:       pt.path,
		TotalBytes: pt.totalBytes,
		BytesDone:  bd,
	})
}

// Write writes data from p and updates the progress tracker with the number of bytes written.
func (tw *trackWriter) Write(p []byte) (int, error) {
	n, err := tw.w.Write(p)
	if n > 0 && tw.pt != nil {
		tw.pt.Add(n)
	}
	return n, err
}
