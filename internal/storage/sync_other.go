//go:build !windows

package storage

import (
	"errors"
	"os"
)

// syncName writes the new name of an open file to the disk, so a rename survives a crash. The folder holds this name.
func syncName(root *os.Root, _ *os.File) error {
	folder, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}
