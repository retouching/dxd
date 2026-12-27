//go:build !windows

package storage

// beingDeleted tells whether an action failed because another one is deleting the file. Only Windows shows this step.
func beingDeleted(error) bool { return false }
