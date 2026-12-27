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
	bytes := func(blocks uint64) int64 {
		size := uint64(max(stat.Bsize, 1))
		if blocks > math.MaxInt64/size {
			return math.MaxInt64
		}
		return int64(blocks * size) //nolint:gosec // checked above
	}
	return Space{Free: bytes(stat.Bavail), Total: bytes(stat.Blocks)}, nil
}
