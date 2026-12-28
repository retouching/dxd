package thumbnail

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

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

func TestOnceStarted(t *testing.T) {
	t.Parallel()
	gone := errors.New("gone")
	for _, tt := range []struct {
		name    string
		refused time.Duration // how long the file belongs to root
		then    error
		want    error
	}{
		{name: "at once"},
		{name: "after the start", refused: 20 * time.Millisecond},
		{name: "program that ended", refused: 20 * time.Millisecond, then: gone, want: gone},
		{name: "never", refused: time.Hour, want: fs.ErrPermission},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				err := onceStarted(func() error {
					if time.Since(start) < tt.refused {
						return &fs.PathError{Op: "open", Path: "/proc/1/oom_score_adj", Err: fs.ErrPermission}
					}
					return tt.then
				})
				if !errors.Is(err, tt.want) {
					t.Errorf("onceStarted() error = %v; want %v", err, tt.want)
				}
				if waited := time.Since(start); waited > startLimit+time.Second {
					t.Errorf("onceStarted() waited %v; want at most %v", waited, startLimit)
				}
			})
		})
	}
}
