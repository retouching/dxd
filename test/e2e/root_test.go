//go:build e2e

package e2e

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/test/authtest"
)

func TestRootAccount(t *testing.T) {
	t.Parallel()
	each(t, redisRoot, func(t *testing.T, a *app) {
		if err := a.command(t.Context(), "serve").Run(); err == nil {
			t.Fatal("dxd serve started without the tables")
		}
		root := a.open(t)
		if role := root.call(t, "GET", "/me", nil).must(t, http.StatusOK).text(t, "role"); role != "root" {
			t.Errorf("role = %q; want root", role)
		}
		a.run(t, rootPassword+" 2\n", "root", "password")
		root.call(t, "GET", "/me", nil).refused(t, http.StatusUnauthorized, "unauthenticated")
		root.login(t, rootPassword).refused(t, http.StatusUnauthorized, "invalid_credentials")
		root.login(t, rootPassword+" 2").must(t, http.StatusOK)
	})
}

// open creates the tables and the root account, starts the server and opens the registration. It returns the root account in sudo mode.
func (a *app) open(t *testing.T) *person {
	t.Helper()
	a.run(t, "", "migrate", "up")
	secret, codes := a.createRoot(t)
	a.start(t)

	root := a.visitor(t, "root-account")
	challenge := root.login(t, rootPassword).must(t, http.StatusOK).text(t, "challenge_token")
	root.open(t, root.call(t, "POST", "/auth/login/two-factor", object{"challenge_token": challenge, "code": codes[0]}).must(t, http.StatusOK))
	a.codes = codes[1:]
	// The code of the setup cannot be used again, but the next one is accepted early.
	next := authtest.Code(t, secret, time.Now().Add(30*time.Second))
	root.call(t, "POST", "/auth/sudo", object{"code": next}).must(t, http.StatusOK)
	root.call(t, "PATCH", "/admin/settings", object{"registration_mode": "open", "anonymous_uploads": true}).must(t, http.StatusOK)
	return root
}

// createRoot answers to the questions of the command and returns the TOTP secret and the recovery codes.
func (a *app) createRoot(t *testing.T) (secret string, codes []string) {
	t.Helper()
	command := a.command(t.Context(), "root", "create", "--username", "root-account")
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(input, rootPassword+"\n"); err != nil {
		t.Fatal(err)
	}
	for scanner := bufio.NewScanner(output); scanner.Scan(); {
		line := scanner.Text()
		if text, found := strings.CutPrefix(line, "secret: "); found {
			secret = a.secret(t, text)
			if _, err := io.WriteString(input, authtest.Code(t, secret, time.Now())+"\n"); err != nil {
				t.Fatal(err)
			}
		}
		if len(line) == 26 && line == strings.ToUpper(line) {
			codes = append(codes, a.secret(t, line))
		}
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("dxd root create: %v\n%s", err, a.log.String())
	}
	if secret == "" || len(codes) != 10 {
		t.Fatalf("dxd root create gave the secret %q and %d recovery codes; want 10", secret, len(codes))
	}
	return secret, codes
}
