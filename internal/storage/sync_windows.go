package storage

import "os"

// syncName writes the new name of an open file to the disk, so a rename survives a crash. Windows refuses to sync a folder that is open for
// reading. The sync of a file also writes its metadata, which holds its name.
func syncName(_ *os.Root, file *os.File) error { return file.Sync() }
