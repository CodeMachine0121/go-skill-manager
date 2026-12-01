package hub

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const (
	// lockFileName is the file whose lock every skillmgr holds while it changes the library.
	lockFileName = "lock"
	// lockWait is how long a change waits for another skillmgr to finish before giving up.
	lockWait = 30 * time.Second
	// lockRetry is how often a waiting change tries again.
	lockRetry = 50 * time.Millisecond
)

// LibraryLockDomain lets one change at a time load, change and save the library, whether the others run in this
// skillmgr (the screen's background work) or in another one (a command in a second terminal).
type LibraryLockDomain struct {
	path string
	// local serialises the changes of this process; the file lock is held by the process, not by one change.
	local *sync.Mutex
}

// NewLibraryLockDomain locks the library rooted at root.
func NewLibraryLockDomain(root string) LibraryLockDomain {
	return LibraryLockDomain{path: filepath.Join(root, MetadataDirectory, lockFileName), local: new(sync.Mutex)}
}

// Acquire waits until no other change holds the library, then holds it until the returned release is called.
func (lock LibraryLockDomain) Acquire(ctx context.Context) (func(), error) {
	lock.local.Lock()
	if err := os.MkdirAll(filepath.Dir(lock.path), directoryMode); err != nil {
		lock.local.Unlock()
		return nil, fmt.Errorf("create %s: %w", filepath.Dir(lock.path), err)
	}
	file, err := os.OpenFile(lock.path, os.O_RDWR|os.O_CREATE, fileMode)
	if err != nil {
		lock.local.Unlock()
		return nil, fmt.Errorf("open %s: %w", lock.path, err)
	}
	release := func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
		lock.local.Unlock()
	}
	deadline := time.Now().Add(lockWait)
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			release()
			return nil, fmt.Errorf("lock %s: %w", lock.path, err)
		}
		if time.Now().After(deadline) {
			release()
			return nil, ErrLibraryBusy
		}
		select {
		case <-ctx.Done():
			release()
			return nil, fmt.Errorf("wait for the library: %w", ctx.Err())
		case <-time.After(lockRetry):
		}
	}
}
