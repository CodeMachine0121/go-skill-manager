package hub

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLibraryLockDomain_OneChangeAtATimeAcrossProcesses(t *testing.T) {
	root := t.TempDir()
	first, second := NewLibraryLockDomain(root), NewLibraryLockDomain(root)

	release, err := first.Acquire(context.Background())
	require.NoError(t, err)
	waiting, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, blocked := second.Acquire(waiting)
	release()
	releaseSecond, err := second.Acquire(context.Background())

	assert.ErrorIs(t, blocked, context.DeadlineExceeded, "another skillmgr waits while the library is held")
	require.NoError(t, err, "and gets it once the holder is done")
	releaseSecond()
}

func TestLibraryLockDomain_CanBeTakenAgainOnceReleased(t *testing.T) {
	root := t.TempDir()
	first := NewLibraryLockDomain(root)
	release, err := first.Acquire(context.Background())
	require.NoError(t, err)
	release()
	release, err = first.Acquire(context.Background())
	require.NoError(t, err, "the same skillmgr can change the library again")
	release()
}
