package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// lockTimeout bounds how long a command waits for another cs2opt process.
var lockTimeout = 10 * time.Second

// lock takes the cross-process lock. Windows releases it when the handle is
// closed, including when the process dies, so a crash never leaves it held.
func (s *Store) lock() (func(), error) {
	name, err := windows.UTF16PtrFromString(filepath.Join(s.Dir, ".lock"))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_HIDDEN, 0)
	if err != nil {
		return nil, fmt.Errorf("history lock: %w", err)
	}
	deadline := time.Now().Add(lockTimeout)
	for {
		err = windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) || time.Now().After(deadline) {
			windows.CloseHandle(h)
			return nil, fmt.Errorf("history is in use by another cs2opt process: %w", err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped))
		windows.CloseHandle(h)
	}, nil
}
