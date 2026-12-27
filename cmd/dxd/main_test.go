package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run starts a command in an empty folder, with the example config if there is one to write.
func run(t *testing.T, input, settings string, arguments ...string) (code int, output, errors string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dxd.toml")
	if settings != "" {
		settings = strings.ReplaceAll(settings, "data/", filepath.Dir(path)+"/")
		if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, err bytes.Buffer
	a := &app{input: strings.NewReader(input), output: &out, errors: &err}
	code = a.run(t.Context(), append([]string{"dxd", "--config", path}, arguments...))
	return code, out.String(), err.String()
}

// example returns the example config with new keys.
func example(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("../../dxd.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, keys, _ := run(t, "", "", "keys", "generate")
	return strings.Replace(string(content), "master_key = \"\"\ntoken_key = \"\"\n", keys, 1)
}

func TestExitCodes(t *testing.T) {
	t.Parallel()
	valid := example(t)
	tests := map[string]struct {
		settings  string
		arguments []string
		want      int
	}{
		"migrations":       {valid, []string{"migrate", "up"}, 0},
		"unknown setting":  {valid + "\n[other]\nkey = 1\n", []string{"migrate", "up"}, exitInvalidConfig},
		"example as it is": {strings.Replace(valid, "master_key", "# ", 1), []string{"serve"}, exitInvalidConfig},
		"no config":        {"", []string{"serve"}, exitInvalidConfig},
		"no migration yet": {valid, []string{"serve"}, exitError},
		"no root account":  {valid, []string{"root", "password"}, exitError},
		"unknown command":  {valid, []string{"other"}, exitError},
		"wrong username":   {valid, []string{"root", "create", "--username", "a b"}, exitError},
		"no server":        {strings.ReplaceAll(valid, ":8080", ":1"), []string{"healthcheck"}, exitError},
	}
	for name, tt := range tests {
		if code, _, problem := run(t, "", tt.settings, tt.arguments...); code != tt.want || (code != 0) != strings.Contains(problem, "dxd:") {
			t.Errorf("%s: dxd %v = %d, %q; want %d", name, tt.arguments, code, problem, tt.want)
		}
	}
}

func TestInvalidConfigNamesTheSetting(t *testing.T) {
	t.Parallel()
	settings := strings.Replace(example(t), `part_size = 16`, `part_size = 101`, 1)
	if _, _, problem := run(t, "", settings, "serve"); !strings.Contains(problem, "upload.part_size") {
		t.Errorf("error = %q; want the name of the setting", problem)
	}
	key := "c2VjcmV0LWtleS10aGF0LWlzLXRvby1zaG9ydA=="
	settings = strings.Replace(example(t), `token_key = "`, `token_key = "`+key, 1)
	if _, _, problem := run(t, "", settings, "serve"); !strings.Contains(problem, "security.token_key") || strings.Contains(problem, key) {
		t.Errorf("error = %q; want the name of the setting without its value", problem)
	}
}

func TestNewMasterKey(t *testing.T) {
	t.Parallel()
	_, keys, _ := run(t, "", "", "keys", "generate")
	_, value, _ := strings.Cut(strings.SplitN(keys, "\n", 2)[0], `"`)
	value = strings.TrimSuffix(value, `"`)
	want, err := newMasterKey(keys)
	if err != nil {
		t.Fatalf("newMasterKey() of the generated keys error = %v; want nil", err)
	}
	got, err := newMasterKey(" " + value + "\n")
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("newMasterKey() of a key alone = %d bytes, %v; want the same key", len(got), err)
	}
	for _, text := range []string{"", "short", "token_key = \"" + value + "\""} {
		if _, err := newMasterKey(text); err == nil {
			t.Errorf("newMasterKey(%q) error = nil; want an error", text)
		}
	}
}

func TestQuestionsEndWithTheProgram(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	blocked := make(chan struct{})
	defer close(blocked)
	if _, err := wait(ctx, func() (string, error) { <-blocked; return "", nil }); err == nil {
		t.Error("wait() error = nil after an interruption; want an error")
	}
}
