package storage

import (
	"math"
	"syscall"
	"testing"
)

func TestSpaceOf(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		stat syscall.Statfs_t
		want Space
	}{
		"same sizes":            {syscall.Statfs_t{Bsize: 4096, Frsize: 4096, Blocks: 10, Bavail: 3}, Space{Free: 3 * 4096, Total: 10 * 4096}},
		"larger reads":          {syscall.Statfs_t{Bsize: 1 << 20, Frsize: 4096, Blocks: 10, Bavail: 3}, Space{Free: 3 * 4096, Total: 10 * 4096}},
		"no size of the blocks": {syscall.Statfs_t{Bsize: 512, Blocks: 10, Bavail: 3}, Space{Free: 3 * 512, Total: 10 * 512}},
		"too large":             {syscall.Statfs_t{Bsize: 4096, Frsize: 4096, Blocks: math.MaxUint64, Bavail: 1}, Space{Free: 4096, Total: math.MaxInt64}},
	} {
		if got := spaceOf(&tt.stat); got != tt.want {
			t.Errorf("%s: spaceOf() = %+v; want %+v", name, got, tt.want)
		}
	}
}
