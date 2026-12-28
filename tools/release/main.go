// Command release publishes a version of dxd. It dates the notes of the changelog, moves the module to a new major version, then commits,
// tags and pushes. GitHub tests, builds and publishes what the tag names.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	branch    = "master"
	changelog = "CHANGELOG.md"
	// skipMessage is for a commit above the tag: the CI already runs for the tag, and does not run a second time for the branch.
	skipMessage = "chore: skip the CI [skip ci]"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/release 2.0.0")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	r := &releaser{folder: ".", environ: os.Environ(), output: os.Stdout, now: time.Now()}
	err := r.publish(ctx, os.Args[1])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

// releaser publishes the repository of a folder.
type releaser struct {
	folder  string
	environ []string
	output  io.Writer
	now     time.Time
}

// publish checks everything before its first change, and pushes the branch and the tag together or not at all.
func (r *releaser) publish(ctx context.Context, text string) error {
	wanted, err := parseVersion(text)
	if err != nil {
		return err
	}
	if err := r.check(ctx, wanted); err != nil {
		return err
	}
	if err := r.update(ctx, wanted); err != nil {
		return err
	}
	push := []string{"push", "--atomic", "origin", branch, wanted.tag()}
	for _, arguments := range [][]string{
		{"commit", "--all", "--message", "chore: release " + wanted.String()},
		{"tag", wanted.tag()},
		{"commit", "--allow-empty", "--message", skipMessage},
	} {
		if _, err := r.run(ctx, "git", arguments...); err != nil {
			return err
		}
	}
	if _, err := r.run(ctx, "git", push...); err != nil {
		return fmt.Errorf("%w\nthe version is ready but not pushed, try again with: git %s", err, strings.Join(push, " "))
	}
	_, err = fmt.Fprintf(r.output, "%s is pushed. GitHub publishes it once the CI passes.\n", wanted.tag())
	return err
}

// check refuses what would publish something else than the commits of the branch.
func (r *releaser) check(ctx context.Context, wanted version) error {
	current, err := r.run(ctx, "git", "branch", "--show-current")
	if err != nil {
		return err
	}
	if current != branch {
		return fmt.Errorf("the current branch is %q, not %s", current, branch)
	}
	changes, err := r.run(ctx, "git", "status", "--porcelain")
	if err != nil {
		return err
	}
	if changes != "" {
		return fmt.Errorf("these changes have no commit:\n%s", changes)
	}
	if _, err := r.run(ctx, "git", "fetch", "--tags", "origin", branch); err != nil {
		return err
	}
	missing, err := r.run(ctx, "git", "rev-list", "HEAD..FETCH_HEAD")
	if err != nil {
		return err
	}
	if missing != "" {
		return errors.New("origin has commits that are not here, pull them first")
	}
	tags, err := r.run(ctx, "git", "tag", "--list")
	if err != nil {
		return err
	}
	for tag := range strings.FieldsSeq(tags) {
		if published, err := parseVersion(tag); err == nil && slices.Compare(wanted[:], published[:]) <= 0 {
			return fmt.Errorf("%s is not after %s, which exists", wanted, published)
		}
	}
	return nil
}

// update changes the files that name the version.
func (r *releaser) update(ctx context.Context, wanted version) error {
	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	content, err := root.ReadFile(changelog)
	if err != nil {
		return err
	}
	dated, err := dateNotes(string(content), wanted, r.now)
	if err != nil {
		return err
	}
	if err := root.WriteFile(changelog, []byte(dated), 0o644); err != nil {
		return err
	}
	return r.moveModule(ctx, root, wanted)
}

var (
	unreleased     = regexp.MustCompile(`(?m)^## \[Unreleased\]\n`)
	nextHeading    = regexp.MustCompile(`(?m)^(## |\[[^\]]+\]: )`)
	unreleasedLink = regexp.MustCompile(`(?m)^\[Unreleased\]: (https://\S+)/(?:commits|compare)/\S+(\n|$)`)
	module         = regexp.MustCompile(`(?m)^module (\S+?)(/v\d+)?$`)
)

// dateNotes gives the notes of the next version their number and their date, and leaves an empty section for the version after it.
func dateNotes(content string, wanted version, now time.Time) (string, error) {
	heading := unreleased.FindStringIndex(content)
	if heading == nil {
		return "", errors.New("the changelog has no section [Unreleased]")
	}
	notes := content[heading[1]:]
	if next := nextHeading.FindStringIndex(notes); next != nil {
		notes = notes[:next[0]]
	}
	if strings.TrimSpace(notes) == "" {
		return "", errors.New("the changelog has nothing under [Unreleased]")
	}
	if !unreleasedLink.MatchString(content) {
		return "", errors.New("the changelog has no link for [Unreleased]")
	}
	content = content[:heading[1]] + fmt.Sprintf("\n## [%s] - %s\n", wanted, now.Format(time.DateOnly)) + content[heading[1]:]
	links := fmt.Sprintf("[Unreleased]: ${1}/compare/%[2]s...%[3]s\n[%[1]s]: ${1}/releases/tag/%[2]s\n", wanted, wanted.tag(), branch)
	return unreleasedLink.ReplaceAllString(content, links), nil
}

// moveModule gives the module the path of its major version. Without it, Go does not use the tag, and the program does not know its version.
func (r *releaser) moveModule(ctx context.Context, root *os.Root, wanted version) error {
	content, err := root.ReadFile("go.mod")
	if err != nil {
		return err
	}
	found := module.FindStringSubmatch(string(content))
	if found == nil {
		return errors.New("go.mod has no module")
	}
	from, to := found[1]+found[2], found[1]+"/v"+strconv.Itoa(wanted[0])
	if from == to || found[2] == "" && wanted[0] < 2 {
		return nil
	}
	if found[2] == "" { // its path is also the one of the repository in the docs
		return fmt.Errorf("the module %s has no major version, rename it to %s first", from, to)
	}
	files, err := r.run(ctx, "git", "ls-files", "-z", "*.go", "go.mod", ".golangci.yml")
	if err != nil {
		return err
	}
	for name := range strings.SplitSeq(strings.TrimSuffix(files, "\x00"), "\x00") {
		name = filepath.FromSlash(name)
		content, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		if moved := strings.ReplaceAll(string(content), from, to); moved != string(content) {
			if err := root.WriteFile(name, []byte(moved), 0o644); err != nil {
				return err
			}
		}
	}
	_, err = r.run(ctx, "go", "build", "./...")
	return err
}

// run returns what a program prints. Its errors hold what the program says about them.
func (r *releaser) run(ctx context.Context, program string, arguments ...string) (string, error) {
	command := exec.CommandContext(ctx, program, arguments...) //nolint:gosec // the programs are git and go
	command.Dir, command.Env = r.folder, r.environ
	output, err := command.Output()
	if err != nil {
		var detail []byte
		if failed, ok := errors.AsType[*exec.ExitError](err); ok {
			detail = failed.Stderr
		}
		return "", fmt.Errorf("%s %s: %w\n%s", program, strings.Join(arguments, " "), err, detail)
	}
	return strings.TrimSpace(string(output)), nil
}

// version has its major, minor and patch numbers.
type version [3]int

func parseVersion(text string) (version, error) {
	var parsed version
	numbers := strings.Split(strings.TrimPrefix(text, "v"), ".")
	if len(numbers) != len(parsed) {
		return version{}, fmt.Errorf("%q is not a version such as 2.0.0", text)
	}
	for i, number := range numbers {
		value, err := strconv.Atoi(number)
		if err != nil || value < 0 || strconv.Itoa(value) != number {
			return version{}, fmt.Errorf("%q is not a version such as 2.0.0", text)
		}
		parsed[i] = value
	}
	return parsed, nil
}

func (v version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

func (v version) tag() string { return "v" + v.String() }
