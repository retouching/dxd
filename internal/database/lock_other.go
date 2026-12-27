//go:build !unix && !windows

package database

import "errors"

func lockFile(string) (release func(), err error) { return nil, errors.ErrUnsupported }
