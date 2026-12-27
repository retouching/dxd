package storage

import (
	"math"
	"os"

	"golang.org/x/sys/windows"
)

// lock takes the lock of an open file, alone or with others. It also works between processes that share the folder.
func lock(file *os.File, alone bool) error {
	var how uint32
	if alone {
		how = windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	return windows.LockFileEx(windows.Handle(file.Fd()), how, 0, 1, 0, lockedByte())
}

func unlock(file *os.File) error {
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, lockedByte())
}

// lockedByte is the position of the lock, past the end of any file: Windows refuses to write in a locked range, even with a shared lock.
func lockedByte() *windows.Overlapped { return &windows.Overlapped{OffsetHigh: math.MaxInt32} }
