package thumbnail

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// maxData is the most memory that ffmpeg can reserve for its data. It uses far less, but each thread reserves 8 MiB, and each tile of a photo
// has its thread: 192 tiles, for 48 megapixels, reserve 2 GiB and use 500 MiB.
const maxData = 4 << 30

// startLimit is the longest wait for the end of the start of a program. It takes about a millisecond.
const startLimit = 5 * time.Second

// restrict limits a process: its memory, no file, and no copy of its memory on the disk after a crash.
func restrict(process int) error {
	for _, limit := range []struct {
		resource int
		most     uint64
	}{
		{unix.RLIMIT_DATA, maxData},
		{unix.RLIMIT_FSIZE, 0},
		{unix.RLIMIT_CORE, 1}, // with 0, Linux still gives the copy to the program that collects them
	} {
		if err := unix.Prlimit(process, limit.resource, &unix.Rlimit{Cur: limit.most, Max: limit.most}, nil); err != nil {
			return err
		}
	}
	// When the machine has no memory left, Linux stops ffmpeg first and not dxd.
	return onceStarted(func() error { return os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", process), []byte("1000"), 0) })
}

// onceStarted writes to a file in /proc of a program that just started. These files belong to root until Linux has ended its start,
// which can be a moment after exec.Cmd.Start returns.
func onceStarted(write func() error) error {
	for end := time.Now().Add(startLimit); ; time.Sleep(time.Millisecond) {
		if err := write(); !errors.Is(err, fs.ErrPermission) || time.Now().After(end) {
			return err
		}
	}
}
