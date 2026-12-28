package database

import (
	"errors"
	"os"
)

// syncName writes the new name of a file to the disk, so a rename survives a crash. Windows refuses to sync a folder that is open for
// reading. The sync of a file also writes its metadata, which holds its name.
func syncName(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // the path comes from the config
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
