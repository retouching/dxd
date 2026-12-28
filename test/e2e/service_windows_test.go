//go:build e2e

package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/retouching/dxd.moe/test/waittest"
)

// TestService runs the commands of the Windows guide in docs/installation.md, in a folder with another name.
func TestService(t *testing.T) {
	t.Parallel()
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("only an administrator can create a service")
	}
	a := newApp(t, setup{database: "sqlite://data/dxd.db", cache: "memory://"})
	a.moveToDrive(t)
	a.open(t)
	user := a.member(t, "issei")
	first := user.upload(t, "first.txt", []byte("first"), nil)
	a.stop(t)

	a.run(t, "", "service", "install")
	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		_ = a.powershell(ctx, "Stop-Service dxd").Run()
		_ = a.command(ctx, "service", "remove").Run() // the end of the test already did it, unless it failed
	})
	a.shell(t, `icacls `+a.folder+` /grant "NT SERVICE\dxd:(OI)(CI)RX"`)
	a.shell(t, `icacls `+a.folder+`\data /grant "NT SERVICE\dxd:(OI)(CI)M"`)
	a.shell(t, "Start-Service dxd")
	a.run(t, "", "healthcheck") // the service only counts as started once it answers
	user.wantFile(t, first.url, []byte("first"))
	second := user.upload(t, "second.txt", []byte("second"), nil)
	user.wantFile(t, second.url, []byte("second"))

	const process = `(Get-CimInstance Win32_Service -Filter "Name='dxd'").ProcessId`
	crashed := a.shell(t, process)
	a.shell(t, "Stop-Process -Force -Id "+crashed)
	waittest.Until(t, "Windows starts the service again", func() bool {
		id := a.shell(t, process)
		return id != "0" && id != crashed && a.command(t.Context(), "healthcheck").Run() == nil
	})
	user.wantFile(t, second.url, []byte("second"))

	a.exit(t, 1, "Stop-Service dxd", "service", "remove")
	a.shell(t, "Stop-Service dxd")
	events := a.shell(t, `Get-WinEvent -FilterHashtable @{LogName='Application'; ProviderName='dxd'} | ForEach-Object { "$(if ($_.Level -eq 2) { 'level=ERROR ' })$($_.Message)" }`)
	_, _ = a.log.Write([]byte(events)) // newApp looks for errors and secrets in it
	for _, message := range []string{`msg="dxd started"`, `msg="dxd is stopping"`} {
		if !strings.Contains(events, message) {
			t.Errorf("the log of Windows has no %s:\n%s", message, events)
		}
	}
	a.run(t, "", "service", "remove")
	a.exit(t, 1, "", "service", "remove")
}

// moveToDrive puts the program and its config in a folder that only administrators can open. The account of a service cannot open
// the folder of the tests, which belongs to one person.
func (a *app) moveToDrive(t *testing.T) {
	t.Helper()
	folder, err := os.MkdirTemp(os.Getenv("SystemDrive")+`\`, "dxd-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(folder); err != nil {
			t.Error(err)
		}
	})
	for name, source := range map[string]string{"dxd.exe": a.program, "dxd.toml": filepath.Join(a.folder, "dxd.toml")} {
		content, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.folder, a.program = folder, filepath.Join(folder, "dxd.exe")
	a.shell(t, `icacls `+folder+` /inheritance:r /grant:r "*S-1-5-32-544:(OI)(CI)F" "*S-1-5-18:(OI)(CI)F"`)
}

func (a *app) powershell(ctx context.Context, script string) *exec.Cmd {
	command := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference = 'Stop'; "+script) //nolint:gosec // the scripts are the ones of this file
	command.Dir = a.folder
	return command
}

// shell runs a line of PowerShell and returns what it writes.
func (a *app) shell(t *testing.T, script string) string {
	t.Helper()
	output, err := a.powershell(t.Context(), script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", script, err, output)
	}
	return strings.TrimSpace(string(output))
}
