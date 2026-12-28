package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/urfave/cli/v3"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	serviceName = "dxd"
	// serviceAccount is an account of Windows for this service only. It has no password, and only the access that the administrator gives it.
	serviceAccount = `NT SERVICE\` + serviceName

	// startHint and stopHint are the milliseconds after which Windows considers that dxd no longer answers.
	// A stop waits for the transfers in progress.
	startHint = 60_000
	stopHint  = 40_000
	// failuresReset is the number of seconds without a failure after which the next one counts as the first.
	failuresReset = 24 * 60 * 60

	eventID = 1
	// maxEvent is below the 31,839 characters that Windows accepts in an event.
	maxEvent = 30_000
)

var (
	errNotAdministrator = errors.New("only an administrator can manage services, open PowerShell as an administrator")
	errServiceRuns      = errors.New("the service is not stopped, run this first: Stop-Service " + serviceName)
)

func (a *app) serviceCommands() []*cli.Command {
	return []*cli.Command{{Name: "service", Usage: "manage the Windows service", Commands: []*cli.Command{
		{Name: "install", Usage: "create the service, which starts with Windows", Action: a.installService},
		{Name: "remove", Usage: "delete the service", Action: a.removeService},
	}}}
}

func (a *app) installService(_ context.Context, command *cli.Command) (err error) {
	if _, _, err := a.load(command, a.errors); err != nil {
		return err
	}
	settings, err := filepath.Abs(command.String("config"))
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	manager, err := connect()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, manager.Disconnect()) }()
	service, err := manager.CreateService(serviceName, program, mgr.Config{
		StartType: mgr.StartAutomatic, ErrorControl: mgr.ErrorNormal, ServiceStartName: serviceAccount,
		DisplayName: "dxd", Description: "dxd file host",
	}, "serve", "--config", settings)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, service.Close()) }()
	if err := configure(service); err != nil {
		return errors.Join(err, service.Delete())
	}
	a.print("installed the service " + serviceName + ", which runs as " + serviceAccount)
	return nil
}

// configure makes Windows start the service again after a failure, wait for its transfers before a shutdown, and show its log.
func configure(service *mgr.Service) error {
	err := service.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: time.Minute}, // and for the next ones
	}, failuresReset)
	if err != nil {
		return err
	}
	if err := service.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return err
	}
	timeout := uint32(stopHint)
	info := (*byte)(unsafe.Pointer(&timeout)) //nolint:gosec // SERVICE_PRESHUTDOWN_INFO has this only field
	if err := windows.ChangeServiceConfig2(service.Handle, windows.SERVICE_CONFIG_PRESHUTDOWN_INFO, info); err != nil {
		return err
	}
	if err := eventlog.Remove(serviceName); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return eventlog.InstallAsEventCreate(serviceName, eventlog.Info|eventlog.Warning|eventlog.Error)
}

func (a *app) removeService(context.Context, *cli.Command) (err error) {
	manager, err := connect()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, manager.Disconnect()) }()
	service, err := manager.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, service.Close()) }()
	status, err := service.Query()
	if err != nil {
		return err
	}
	if status.State != svc.Stopped {
		return errServiceRuns
	}
	if err := service.Delete(); err != nil {
		return err
	}
	if err := eventlog.Remove(serviceName); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	a.print("removed the service " + serviceName)
	return nil
}

func connect() (*mgr.Mgr, error) {
	manager, err := mgr.Connect()
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return nil, errNotAdministrator
	}
	return manager, err
}

// runAsService runs dxd if Windows started it as a service. It returns once the service stops.
func (a *app) runAsService(arguments []string) (code int, ok bool) {
	if is, err := svc.IsWindowsService(); err != nil || !is {
		return 0, false
	}
	log, err := eventlog.Open(serviceName)
	if err != nil {
		return exitError, true
	}
	defer func() { _ = log.Close() }()
	a.errors = eventWriter(log.Error)
	a.handler = func(level slog.Leveler) slog.Handler { return newEventHandler(log.Info, log.Warning, log.Error, level) }
	if err := svc.Run(serviceName, &service{app: a, arguments: arguments}); err != nil {
		_, _ = fmt.Fprintln(a.errors, "dxd:", err)
		return exitError, true
	}
	return 0, true
}

// service links the server and the orders of Windows.
type service struct {
	app       *app
	arguments []string
}

// Execute runs the server until Windows stops it, or until it fails.
func (s *service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (specific bool, code uint32) {
	status <- svc.Status{State: svc.StartPending, WaitHint: startHint}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	started, ended := make(chan struct{}, 1), make(chan int, 1)
	s.app.started = func() { started <- struct{}{} }
	go func() { ended <- s.app.run(ctx, s.arguments) }()
	for {
		select {
		case <-started:
			status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptPreShutdown}
		case result := <-ended:
			return result != 0, uint32(result) //nolint:gosec // exit codes are never negative
		case request := <-requests:
			if request.Cmd == svc.Interrogate {
				status <- request.CurrentStatus
				continue
			}
			status <- svc.Status{State: svc.StopPending, WaitHint: stopHint}
			stop()
		}
	}
}

// eventWriter adds each line to the log of Windows, with the level of this function.
type eventWriter func(id uint32, text string) error

func (w eventWriter) Write(line []byte) (int, error) {
	text := strings.TrimSpace(string(line))
	if len(text) > maxEvent {
		text = strings.ToValidUTF8(text[:maxEvent], "")
	}
	if err := w(eventID, text); err != nil {
		return 0, err
	}
	return len(line), nil
}

// eventHandler gives each record to the writer of its level. Events have their own time and level.
type eventHandler struct{ info, warning, failure slog.Handler }

func newEventHandler(info, warning, failure eventWriter, level slog.Leveler) slog.Handler {
	options := &slog.HandlerOptions{Level: level, ReplaceAttr: func(groups []string, attribute slog.Attr) slog.Attr {
		if len(groups) == 0 && (attribute.Key == slog.TimeKey || attribute.Key == slog.LevelKey) {
			return slog.Attr{}
		}
		return attribute
	}}
	return eventHandler{slog.NewTextHandler(info, options), slog.NewTextHandler(warning, options), slog.NewTextHandler(failure, options)}
}

func (h eventHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.info.Enabled(ctx, level)
}

func (h eventHandler) Handle(ctx context.Context, record slog.Record) error {
	switch {
	case record.Level >= slog.LevelError:
		return h.failure.Handle(ctx, record)
	case record.Level >= slog.LevelWarn:
		return h.warning.Handle(ctx, record)
	}
	return h.info.Handle(ctx, record)
}

func (h eventHandler) WithAttrs(attributes []slog.Attr) slog.Handler {
	return eventHandler{h.info.WithAttrs(attributes), h.warning.WithAttrs(attributes), h.failure.WithAttrs(attributes)}
}

func (h eventHandler) WithGroup(name string) slog.Handler {
	return eventHandler{h.info.WithGroup(name), h.warning.WithGroup(name), h.failure.WithGroup(name)}
}
