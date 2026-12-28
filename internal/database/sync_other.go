//go:build !windows

package database

import (
	"errors"
	"os"
	"path/filepath"
)

// syncName writes the new name of a file to the disk, so a rename survives a crash. The folder holds this name.
func syncName(path string) error {
	folder, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}
