package database

import (
	"errors"
	"math"
	"os"

	"golang.org/x/sys/windows"
)

// lockFile holds a file lock, which the system releases if the process stops.
func lockFile(path string) (release func(), err error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, lockMode) //nolint:gosec // the path comes from the config
	if err != nil {
		return nil, err
	}
	const alone = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	handle := windows.Handle(file.Fd())
	if err := windows.LockFileEx(handle, alone, 0, math.MaxUint32, math.MaxUint32, &windows.Overlapped{}); err != nil {
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			err = ErrLocked
		}
		return nil, errors.Join(err, file.Close())
	}
	return func() {
		_ = windows.UnlockFileEx(handle, 0, math.MaxUint32, math.MaxUint32, &windows.Overlapped{})
		_ = file.Close()
	}, nil
}
