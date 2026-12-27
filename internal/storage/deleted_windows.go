package storage

import (
	"errors"

	"golang.org/x/sys/windows"
)

// beingDeleted tells whether an action may have failed because another one is deleting the file. Until the deletion ends, Windows
// answers "access denied" to everything that uses its name. A folder without the right permissions gives the same error.
func beingDeleted(err error) bool { return errors.Is(err, windows.ERROR_ACCESS_DENIED) }
