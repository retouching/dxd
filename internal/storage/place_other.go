//go:build !linux && !windows

package storage

import (
	"errors"
	"os"
)

func machineID() (string, error) { return "", errors.ErrUnsupported }

// folderID knows nothing about the folder.
func folderID(*os.File) (disk, id string, err error) { return "", "", nil }
