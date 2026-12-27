package storage

import (
	"math"
	"strings"

	"golang.org/x/sys/windows"
)

func diskSpace(folder string) (Space, error) {
	path, err := windows.UTF16PtrFromString(strings.TrimRight(folder, `\`) + `\`) // the name of a network share must end with a backslash
	if err != nil {
		return Space{}, err
	}
	var free, total uint64
	if err := windows.GetDiskFreeSpaceEx(path, &free, &total, nil); err != nil {
		return Space{}, err
	}
	return Space{Free: int64(min(free, math.MaxInt64)), Total: int64(min(total, math.MaxInt64))}, nil
}
