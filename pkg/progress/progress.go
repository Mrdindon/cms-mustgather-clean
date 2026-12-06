// Package progress counts the files and bytes of the input which have been processed and reports them regularly.
package progress

import (
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Tracker counts processed files and bytes. All its methods can be called on a nil Tracker, which does nothing:
// callers don't need to care whether progress is reported.
type Tracker struct {
	totalFiles int64
	totalBytes int64
	files      atomic.Int64
	bytes      atomic.Int64
}

// NewTracker walks the input to find out how many files and bytes there are to process. Like the traversal, it
// counts everything which is not a directory as a file; only regular files have bytes to process.
func NewTracker(inputPath string) (*Tracker, error) {
	t := &Tracker{}
	err := filepath.WalkDir(inputPath, func(_ string, dirEntry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if dirEntry.IsDir() {
			return nil
		}
		t.totalFiles++
		if dirEntry.Type().IsRegular() {
			info, err := dirEntry.Info()
			if err != nil {
				return err
			}
			t.totalBytes += info.Size()
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to measure the input: %w", err)
	}
	return t, nil
}

// AddFile counts a file as processed, whether it was obfuscated, omitted or failed.
func (t *Tracker) AddFile() {
	if t != nil {
		t.files.Add(1)
	}
}

// AddBytes counts bytes of the input as processed.
func (t *Tracker) AddBytes(n int64) {
	if t != nil {
		t.bytes.Add(n)
	}
}

// Line returns the current progress, in a format made to be parsed:
//
//	progress files=1234/10792 bytes=120000000/289000000
func (t *Tracker) Line() string {
	return fmt.Sprintf("progress files=%d/%d bytes=%d/%d", t.files.Load(), t.totalFiles, t.bytes.Load(), t.totalBytes)
}

// Start writes a line of progress to w, now and then at every interval. The returned function stops that, after
// writing a last line; it can be called more than once.
func (t *Tracker) Start(w io.Writer, interval time.Duration) (stop func()) {
	if t == nil {
		return func() {}
	}

	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			_, _ = fmt.Fprintln(w, t.Line())
			select {
			case <-done:
				return
			case <-ticker.C:
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			<-stopped
			_, _ = fmt.Fprintln(w, t.Line())
		})
	}
}
