package thumbnail

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// maxData is the most memory that ffmpeg can reserve for its data. It uses far less, but each thread reserves 8 MiB, and each tile of a photo
// has its thread: 192 tiles, for 48 megapixels, reserve 2 GiB and use 500 MiB.
const maxData = 4 << 30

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
	return os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", process), []byte("1000"), 0)
}
