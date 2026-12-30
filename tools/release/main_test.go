package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

const notes = `# Changelog

## [Unreleased]

### Added

- A button.

[Unreleased]: https://github.com/someone/app/commits/master
`

// open gives a clone of a repository with one commit, and its origin.
func open(t *testing.T) (clone, origin *releaser) {
	t.Helper()
	folder := t.TempDir()
	config := filepath.Join(folder, "config")
	write(t, config, "[user]\nname = Issei\nemail = issei@example.com\n[init]\ndefaultBranch = master\n")
	at := func(name string) *releaser {
		path := filepath.Join(folder, name)
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return &releaser{
			folder: path, environ: append(os.Environ(), "GIT_CONFIG_GLOBAL="+config, "GIT_CONFIG_NOSYSTEM=1", "GOWORK=off"),
			output: &bytes.Buffer{}, now: time.Date(2027, time.January, 31, 12, 0, 0, 0, time.UTC),
		}
	}
	origin, clone = at("origin"), at("clone")
	origin.must(t, "git", "init", "--bare")
	clone.must(t, "git", "init")
	clone.must(t, "git", "remote", "add", "origin", origin.folder)
	clone.write(t, changelog, notes)
	clone.write(t, "go.mod", "module github.com/someone/app/v2\n\ngo 1.27\n")
	clone.write(t, "main.go", "package main\n\nimport \"github.com/someone/app/v2/door\"\n\nfunc main() { door.Open() }\n")
	clone.write(t, "door/door.go", "package door\n\nfunc Open() {}\n")
	clone.commit(t, "feat: add a button")
	clone.must(t, "git", "push", "origin", "master")
	return clone, origin
}

func (r *releaser) must(t *testing.T, program string, arguments ...string) string {
	t.Helper()
	output, err := r.run(t.Context(), program, arguments...)
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func (r *releaser) write(t *testing.T, name, content string) {
	t.Helper()
	write(t, filepath.Join(r.folder, filepath.FromSlash(name)), content)
}

func (r *releaser) commit(t *testing.T, message string) {
	t.Helper()
	r.must(t, "git", "add", "--all")
	r.must(t, "git", "commit", "--message", message)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPublish(t *testing.T) {
	t.Parallel()
	clone, origin := open(t)
	if err := clone.publish(t.Context(), "2.0.0"); err != nil {
		t.Fatal(err)
	}
	want := `# Changelog

## [Unreleased]

## [2.0.0] - 2027-01-31

### Added

- A button.

[Unreleased]: https://github.com/someone/app/compare/v2.0.0...master
[2.0.0]: https://github.com/someone/app/releases/tag/v2.0.0`
	if got := origin.must(t, "git", "show", "v2.0.0:"+changelog); got != want {
		t.Errorf("changelog of the tag:\n%s\nwant:\n%s", got, want)
	}
	if got := origin.must(t, "git", "log", "--format=%s", "v2.0.0"); got != "chore: release 2.0.0\nfeat: add a button" {
		t.Errorf("commits of the tag:\n%s", got)
	}
	if branch, tag := origin.must(t, "git", "rev-parse", "master"), origin.must(t, "git", "rev-parse", "v2.0.0"); branch != tag {
		t.Errorf("the branch is at %s; want the commit of the tag, %s", branch, tag)
	}

	clone.write(t, changelog, strings.Replace(clone.must(t, "git", "show", "HEAD:"+changelog), "## [Unreleased]\n", "## [Unreleased]\n\n- A window.\n", 1))
	clone.commit(t, "feat!: add a window")
	if err := clone.publish(t.Context(), "v3.0.0"); err != nil {
		t.Fatal(err)
	}
	for name, part := range map[string]string{
		"go.mod":  "module github.com/someone/app/v3\n",
		"main.go": `import "github.com/someone/app/v3/door"`,
		changelog: "## [Unreleased]\n\n## [3.0.0] - 2027-01-31\n\n- A window.\n\n## [2.0.0] - 2027-01-31\n\n### Added\n",
	} {
		if got := origin.must(t, "git", "show", "v3.0.0:"+name); !strings.Contains(got, part) {
			t.Errorf("%s of the tag has no %q:\n%s", name, part, got)
		}
	}
	links := "/compare/v3.0.0...master\n[3.0.0]: https://github.com/someone/app/releases/tag/v3.0.0\n[2.0.0]: https://github.com/someone/app/releases/tag/v2.0.0"
	if got := origin.must(t, "git", "show", "v3.0.0:"+changelog); !strings.HasSuffix(got, links) {
		t.Errorf("links of the changelog:\n%s\nwant the end:\n%s", got, links)
	}
}

func TestPublishRefuses(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		version string
		before  func(t *testing.T, clone, origin *releaser)
		want    string
	}{
		"a text":           {"latest", nil, "is not a version"},
		"two numbers":      {"2.0", nil, "is not a version"},
		"a leading zero":   {"2.01.0", nil, "is not a version"},
		"another branch":   {"2.0.0", func(t *testing.T, clone, _ *releaser) { clone.must(t, "git", "switch", "--create", "next") }, `"next", not master`},
		"a loose change":   {"2.0.0", func(t *testing.T, clone, _ *releaser) { clone.write(t, "notes.txt", "later") }, "no commit"},
		"a version before": {"2.0.9", func(t *testing.T, clone, _ *releaser) { clone.must(t, "git", "tag", "v2.0.10") }, "2.0.9 is not after 2.0.10"},
		"the same version": {"2.0.0", func(t *testing.T, clone, _ *releaser) { clone.must(t, "git", "tag", "v2.0.0") }, "2.0.0 is not after 2.0.0"},
		"commits elsewhere": {"2.0.0", func(t *testing.T, clone, _ *releaser) {
			clone.commitEmpty(t)
			clone.must(t, "git", "push", "origin", "master")
			clone.must(t, "git", "reset", "--hard", "HEAD~1")
		}, "pull them first"},
		"no notes": {"2.0.0", func(t *testing.T, clone, _ *releaser) {
			clone.write(t, changelog, strings.Replace(notes, "### Added\n\n- A button.\n\n", "", 1))
			clone.commit(t, "docs: remove the notes")
		}, "nothing under [Unreleased]"},
		"an origin that refuses the tag": {"2.0.0", func(t *testing.T, _, origin *releaser) {
			hook := "#!/bin/sh\ncase \"$1\" in refs/tags/*) exit 1 ;; esac\n"
			if err := os.WriteFile(filepath.Join(origin.folder, "hooks", "update"), []byte(hook), 0o700); err != nil { //nolint:gosec // git runs it
				t.Fatal(err)
			}
		}, "git push --atomic origin master v2.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			clone, origin := open(t)
			if tt.before != nil {
				tt.before(t, clone, origin)
			}
			before := origin.must(t, "git", "rev-parse", "master")
			err := clone.publish(t.Context(), tt.version)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v; want one with %q", err, tt.want)
			}
			if after := origin.must(t, "git", "rev-parse", "master"); after != before {
				t.Error("a refused version changes the branch of the origin")
			}
		})
	}
}

func (r *releaser) commitEmpty(t *testing.T) {
	t.Helper()
	r.must(t, "git", "commit", "--allow-empty", "--message", "fix: close the door")
}

// TestSkippedChecks runs the command of release.yml on what GitHub gets from the tag.
func TestSkippedChecks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("release.yml only runs on Linux")
	}
	workflow, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	command := regexp.MustCompile(`(?m)^ +run: (if git log .+)$`).FindSubmatch(workflow)
	if command == nil {
		t.Fatal("release.yml does not read the commit before the release")
	}
	for name, tt := range map[string]struct {
		messages []string
		want     string
	}{
		"no skip":        {nil, ""},
		"skip":           {[]string{"chore: skip the CI [skip ci]"}, "skip=true\n"},
		"an older skip":  {[]string{"chore: skip the CI [skip ci]", "fix: close the door"}, ""},
		"another marker": {[]string{"docs: explain skip ci"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			clone, origin := open(t)
			for _, message := range tt.messages {
				clone.must(t, "git", "commit", "--allow-empty", "--message", message)
			}
			if err := clone.publish(t.Context(), "2.0.0"); err != nil {
				t.Fatal(err)
			}
			folder := t.TempDir()
			output := filepath.Join(folder, "output")
			github := &releaser{folder: filepath.Join(folder, "tag"), environ: append(clone.environ, "GITHUB_OUTPUT="+output)}
			clone.must(t, "git", "clone", "--depth", "2", "--branch", "v2.0.0", "file://"+origin.folder, github.folder)
			github.must(t, "bash", "-e", "-c", string(command[1]))
			got, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("output = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestWorkflowLeavesTheCommitToTheTag(t *testing.T) {
	t.Parallel()
	workflow, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "!startsWith(github.event.head_commit.message, '" + message + "')"; !strings.Contains(string(workflow), want) {
		t.Errorf("ci.yml has no %s", want)
	}
}
