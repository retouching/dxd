// Command dxd is a self-hosted file host.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/config"
	"github.com/retouching/dxd.moe/internal/httpapi"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/server"
)

const (
	exitError         = 1
	exitInvalidConfig = 2
)

func main() {
	cache.QuietRedis()
	a := &app{input: os.Stdin, output: os.Stdout, errors: os.Stderr, environ: os.Environ()}
	if code, ok := a.runAsService(os.Args); ok {
		os.Exit(code)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop) // a second signal ends the process at once
	code := a.run(ctx, os.Args)
	stop()
	os.Exit(code)
}

// app holds what commands read and write.
type app struct {
	input   io.Reader
	lines   *bufio.Reader // input that is not a terminal
	output  io.Writer
	errors  io.Writer
	environ []string

	// Set when Windows runs dxd as a service.
	started func()                          // tells it that the server answers
	handler func(slog.Leveler) slog.Handler // writes the log of the server
}

func (a *app) run(ctx context.Context, args []string) int {
	err := a.command().Run(ctx, args)
	if err == nil {
		return 0
	}
	_, _ = fmt.Fprintln(a.errors, "dxd:", err)
	if errors.Is(err, config.ErrInvalid) {
		return exitInvalidConfig
	}
	return exitError
}

func (a *app) command() *cli.Command {
	return &cli.Command{
		Name:           "dxd",
		Usage:          "self-hosted file host",
		Version:        version(),
		Reader:         a.input,
		Writer:         a.output,
		ErrWriter:      a.errors,
		ExitErrHandler: func(context.Context, *cli.Command, error) {}, // run prints the error once
		Flags:          []cli.Flag{&cli.StringFlag{Name: "config", Usage: "path of the config file", Value: "dxd.toml", TakesFile: true}},
		Commands: append([]*cli.Command{
			{Name: "serve", Usage: "start the server", Action: a.serve},
			{Name: "migrate", Usage: "manage the database tables", Commands: []*cli.Command{
				{Name: "up", Usage: "apply the pending migrations", Action: a.migrateUp},
				{Name: "status", Usage: "list the migrations", Action: a.migrateStatus},
			}},
			{Name: "keys", Usage: "manage the secret keys", Commands: []*cli.Command{
				{Name: "generate", Usage: "print new keys for the config", Action: a.generateKeys},
				{
					Name: "rotate", Usage: "change the master key, with the server stopped", Action: a.rotateKeys,
					Flags: []cli.Flag{&cli.StringFlag{Name: "new-key-file", Usage: "path of a file that holds the new master key", Required: true, TakesFile: true}},
				},
			}},
			{Name: "root", Usage: "manage the root account", Commands: []*cli.Command{
				{
					Name: "create", Usage: "create the root account and set up its TOTP", Action: a.createRoot,
					Flags: []cli.Flag{&cli.StringFlag{Name: "username", Usage: "username of the root account", Value: "root"}},
				},
				{Name: "password", Usage: "change the password", Action: a.changeRootPassword},
				{Name: "totp", Usage: "set up TOTP again", Action: a.setUpRootTOTP},
			}},
			{Name: "healthcheck", Usage: "check the running server", Action: a.healthcheck},
		}, a.serviceCommands()...),
	}
}

func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "unknown"
	}
	return info.Main.Version
}

// load reads the config. The commands write their log with this writer.
func (a *app) load(command *cli.Command, log io.Writer) (*config.Config, server.Options, error) {
	settings, err := config.Load(command.String("config"), a.environ)
	if err != nil {
		return nil, server.Options{}, err
	}
	var handler slog.Handler = slog.NewTextHandler(log, &slog.HandlerOptions{Level: settings.Server.LogLevel})
	if a.handler != nil {
		handler = a.handler(settings.Server.LogLevel)
	}
	return settings, server.Options{
		Version: version(), Log: slog.New(httpapi.LogHandler(handler)), Now: time.Now, Hashing: password.DefaultParams(),
	}, nil
}

func (a *app) print(text ...any) { _, _ = fmt.Fprintln(a.output, text...) }
