//go:build !linux

package storage

import "errors"

func diskSpace(string) (Space, error) { return Space{}, errors.ErrUnsupported }
