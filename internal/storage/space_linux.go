package storage

import (
	"math"
	"syscall"
)

func diskSpace(folder string) (Space, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(folder, &stat); err != nil {
		return Space{}, err
	}
	return spaceOf(&stat), nil
}

// spaceOf counts blocks of Frsize bytes. Bsize is the best size for a read, which is larger on some file systems.
func spaceOf(stat *syscall.Statfs_t) Space {
	size := uint64(max(stat.Frsize, 1))
	if stat.Frsize == 0 { // this file system does not give it
		size = uint64(max(stat.Bsize, 1))
	}
	bytes := func(blocks uint64) int64 {
		if blocks > math.MaxInt64/size {
			return math.MaxInt64
		}
		return int64(blocks * size) //nolint:gosec // checked above
	}
	return Space{Free: bytes(stat.Bavail), Total: bytes(stat.Blocks)}
}
