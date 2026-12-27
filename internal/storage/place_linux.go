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

// folderID identifies an open folder on this machine, whatever its path.
func folderID(folder *os.File) (string, error) {
	info, err := folder.Stat()
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.ErrUnsupported
	}
	return fmt.Sprintf("%d/%d", stat.Dev, stat.Ino), nil
}
