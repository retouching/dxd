//go:build !linux && !windows

package storage

import (
	"errors"
	"os"
)

func machineID() (string, error) { return "", errors.ErrUnsupported }

func folderID(*os.File) (string, error) { return "", errors.ErrUnsupported }
