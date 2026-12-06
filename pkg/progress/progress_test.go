package progress

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type lockedBuffer struct {
	lock sync.Mutex
	buf  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) lines() []string {
	b.lock.Lock()
	defer b.lock.Unlock()
	return strings.Split(strings.TrimSuffix(b.buf.String(), "\n"), "\n")
}

func TestTracker(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "a", "b"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a", "one"), []byte("12345"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a", "b", "two"), []byte("1234567"), 0o600))
	require.NoError(t, os.Symlink("one", filepath.Join(dir, "a", "link")))

	tracker, err := NewTracker(dir)
	require.NoError(t, err)
	// the link is a file to process, without bytes
	assert.Equal(t, "progress files=0/3 bytes=0/12", tracker.Line())

	out := &lockedBuffer{}
	stop := tracker.Start(out, time.Hour)
	tracker.AddFile()
	tracker.AddBytes(5)
	tracker.AddFile()
	tracker.AddFile()
	tracker.AddBytes(7)
	stop()
	stop()

	lines := out.lines()
	assert.Equal(t, "progress files=3/3 bytes=12/12", lines[len(lines)-1])
	assert.LessOrEqual(t, len(lines), 2)
}

func TestTrackerReportsRegularly(t *testing.T) {
	tracker, err := NewTracker(t.TempDir())
	require.NoError(t, err)

	out := &lockedBuffer{}
	stop := tracker.Start(out, time.Millisecond)
	assert.Eventually(t, func() bool { return len(out.lines()) >= 3 }, 5*time.Second, time.Millisecond)
	stop()
}

func TestNilTracker(t *testing.T) {
	var tracker *Tracker
	tracker.AddFile()
	tracker.AddBytes(1)
	tracker.Start(nil, time.Second)()
}

func TestNewTrackerFailsOnMissingInput(t *testing.T) {
	_, err := NewTracker(filepath.Join(t.TempDir(), "missing"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
