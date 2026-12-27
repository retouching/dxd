package thumbnail

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// limited checks the limits of this process.
func limited() error {
	for resource, want := range map[int]uint64{unix.RLIMIT_DATA: maxData, unix.RLIMIT_FSIZE: 0, unix.RLIMIT_CORE: 1} {
		var got unix.Rlimit
		if err := unix.Getrlimit(resource, &got); err != nil || got.Max != want {
			return fmt.Errorf("limit %d = %+v, %w; want %d", resource, got, err, want)
		}
	}
	if score, err := os.ReadFile("/proc/self/oom_score_adj"); err != nil || strings.TrimSpace(string(score)) != "1000" {
		return fmt.Errorf("oom_score_adj = %q, %w; want 1000", score, err)
	}
	return nil
}
