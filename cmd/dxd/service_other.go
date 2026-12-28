//go:build !windows

package main

import "github.com/urfave/cli/v3"

func (*app) serviceCommands() []*cli.Command { return nil }

// runAsService does nothing: the other systems run a service like any program.
func (*app) runAsService([]string) (code int, ok bool) { return 0, false }
