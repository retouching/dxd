package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/retouching/dxd.moe/internal/account"
	"github.com/retouching/dxd.moe/internal/auth"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/password"
	"github.com/retouching/dxd.moe/internal/server"
)

const codeTries = 3

func (a *app) openAccounts(ctx context.Context, command *cli.Command) (*server.Accounts, error) {
	settings, options, err := a.load(command, a.errors)
	if err != nil {
		return nil, err
	}
	return server.OpenAccounts(ctx, settings, options)
}

func (a *app) createRoot(ctx context.Context, command *cli.Command) (err error) {
	username := command.String("username")
	if !account.ValidUsername(username) {
		return errors.New("the username must have 3 to 32 letters, digits, hyphens or underscores")
	}
	accounts, err := a.openAccounts(ctx, command)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, accounts.Close()) }()
	text, err := a.newPassword(ctx)
	if err != nil {
		return err
	}
	if err := accounts.Accounts.CreateRoot(ctx, username, text); err != nil {
		return err
	}
	a.print("root account created:", username)
	if err := a.setUpTOTP(ctx, accounts); err != nil {
		return fmt.Errorf(`the account exists without TOTP, run "dxd root totp": %w`, err)
	}
	return nil
}

func (a *app) changeRootPassword(ctx context.Context, command *cli.Command) (err error) {
	accounts, err := a.openAccounts(ctx, command)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, accounts.Close()) }()
	text, err := a.newPassword(ctx)
	if err != nil {
		return err
	}
	if err := accounts.Accounts.SetRootPassword(ctx, text); err != nil {
		return err
	}
	a.print("password changed, every session of the root account is closed")
	return nil
}

func (a *app) setUpRootTOTP(ctx context.Context, command *cli.Command) (err error) {
	accounts, err := a.openAccounts(ctx, command)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, accounts.Close()) }()
	return a.setUpTOTP(ctx, accounts)
}

func (a *app) setUpTOTP(ctx context.Context, accounts *server.Accounts) error {
	setup, err := accounts.Auth.SetUpRootTwoFactor(ctx)
	if errors.Is(err, database.ErrNotFound) {
		return account.ErrRootMissing
	}
	if err != nil {
		return err
	}
	a.print("Add this secret to an authenticator app:")
	a.print("secret:", setup.Secret)
	a.print("url:", setup.URL)
	a.print("This secret expires in", int(auth.SetupLifetime.Minutes()), "minutes.")
	var codes []string
	for try := 1; ; try++ {
		code, err := a.ask(ctx, "Code of the app: ")
		if err != nil {
			return err
		}
		codes, err = accounts.Auth.ConfirmRootTwoFactor(ctx, code)
		if err == nil {
			break
		}
		if !errors.Is(err, auth.ErrInvalidCode) || try == codeTries {
			return err
		}
		a.print("wrong code")
	}
	a.print("TOTP is active. Each of these recovery codes works once:")
	for _, code := range codes {
		a.print(code)
	}
	return nil
}

// newPassword asks for a password, twice in a terminal.
func (a *app) newPassword(ctx context.Context) (string, error) {
	text, err := a.askHidden(ctx, "New password: ")
	if err != nil {
		return "", err
	}
	if !password.Valid(text) {
		return "", fmt.Errorf("the password must have at least %d characters", password.MinLength)
	}
	if _, terminal := a.terminal(); terminal {
		again, err := a.askHidden(ctx, "Same password again: ")
		if err != nil {
			return "", err
		}
		if again != text {
			return "", errors.New("the passwords are different")
		}
	}
	return text, nil
}

func (a *app) terminal() (descriptor int, ok bool) {
	file, ok := a.input.(*os.File)
	if !ok {
		return 0, false
	}
	descriptor = int(file.Fd())
	return descriptor, term.IsTerminal(descriptor)
}

func (a *app) askHidden(ctx context.Context, question string) (string, error) {
	descriptor, terminal := a.terminal()
	if !terminal {
		return a.ask(ctx, question)
	}
	state, err := term.GetState(descriptor)
	if err != nil {
		return "", err
	}
	defer func() { _ = term.Restore(descriptor, state) }() // the text is still hidden after an interruption
	_, _ = fmt.Fprint(a.output, question)
	text, err := wait(ctx, func() (string, error) {
		text, err := term.ReadPassword(descriptor)
		return string(text), err
	})
	a.print()
	return text, err
}

func (a *app) ask(ctx context.Context, question string) (string, error) {
	_, _ = fmt.Fprint(a.output, question)
	if a.lines == nil {
		a.lines = bufio.NewReader(a.input)
	}
	return wait(ctx, func() (string, error) {
		line, err := a.lines.ReadString('\n')
		if errors.Is(err, io.EOF) && line == "" {
			return "", errors.New("no answer")
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	})
}

// wait stops waiting for an answer when the context ends. The read itself ends with the process.
func wait(ctx context.Context, read func() (string, error)) (string, error) {
	type result struct {
		text string
		err  error
	}
	answers := make(chan result, 1)
	go func() {
		text, err := read()
		answers <- result{text: text, err: err}
	}()
	select {
	case answer := <-answers:
		return answer.text, answer.err
	case <-ctx.Done():
		return "", errors.New("interrupted")
	}
}
