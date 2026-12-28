package storage

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

// machineID returns the number that Linux draws at each start. The containers of a machine see the same one. Two copies of a virtual
// machine have different ones, unlike with /etc/machine-id.
func machineID() (string, error) {
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(id)), err
}

// folderID identifies the disk of an open folder on this machine, and the folder on this disk, whatever its path.
// Each subvolume of btrfs looks like a disk.
func folderID(folder *os.File) (disk, id string, err error) {
	info, err := folder.Stat()
	if err != nil {
		return "", "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", "", errors.ErrUnsupported
	}
	return fmt.Sprint(stat.Dev), fmt.Sprint(stat.Ino), nil
}
