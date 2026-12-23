// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	git "github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/format/gitignore"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/session"
)

// Error is the sentinel wrapped by every error this package returns from a
// failed git operation; test for it with errors.Is. The underlying cause
// (usually the failed git command) is wrapped alongside it.
var Error = errors.New("gitutils")

// execRaw and execRun are indirection points so tests can substitute a fake
// command runner instead of actually invoking `git` - cli.ExecRaw/cli.Run
// require a real, fully-booted *session.Context internally (for logging and
// context cancellation), which nothing in this repo constructs standalone
// in tests. Substituting these lets tests exercise this package's own
// argument-building and output-parsing logic deterministically, without a
// real session or a real git binary.
var (
	execRaw = cli.ExecRaw
	execRun = cli.Run
)

// IsRepository reports whether path is a valid Git repository (bare or
// with a worktree). It opens the repository via go-git rather than merely
// checking for a ".git" entry, so a directory with an empty or otherwise
// malformed ".git" (e.g. missing HEAD/objects/refs) correctly reports
// false instead of a false positive.
func IsRepository(path string) bool {
	_, err := git.PlainOpen(path)
	return err == nil
}

// FindRepositoryRoot locates the root directory of the Git repository containing wd.
// It returns:
//   - dir: the absolute path to the repository root (or the original wd if none found)
//   - found: true if a ".git" folder was discovered, false otherwise
//   - err: any error encountered resolving the absolute path of wd
//
// Starting at wd, this function ascends parent directories until it finds a
// ".git" directory. If found, it returns that directory and found=true.
// If no repository is detected, it returns the original wd and found=false.
//
// A wd at or below a repository's ".git" directory (for example in a git
// hook) resolves to the worktree root, not to the ".git" directory. A bare
// repository, whose directory is not named ".git", resolves to itself.
func FindRepositoryRoot(wd string) (dir string, found bool, err error) {
	dir, err = filepath.Abs(wd)
	if err != nil {
		return wd, false, err
	}
	for {
		// go-git opens a ".git" directory as a bare repository. It is the
		// metadata of the worktree above it, not a repository root itself.
		if filepath.Base(dir) != ".git" && IsRepository(dir) {
			return dir, true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// filepath.Abs already made dir absolute, so the only way
			// ascending stops making progress is at the filesystem root.
			break
		}
		dir = parent
	}
	return wd, false, nil
}

// NewIgnoreMatcher builds a gitignore.Matcher from patterns (in .gitignore
// syntax), scoped under domain - the slash-separated path components the
// patterns are relative to (nil for the repository root).
func NewIgnoreMatcher(patterns []string, domain []string) gitignore.Matcher {
	var ps []gitignore.Pattern
	for _, p := range patterns {
		pat := gitignore.ParsePattern(p, domain)
		ps = append(ps, pat)
	}

	return gitignore.NewMatcher(ps)
}

// Dirty reports whether path has uncommitted changes under wd. It reports
// false when git status fails; callers that must not treat a failure as
// "clean" (release, commit paths) should use CheckDirty instead.
func Dirty(sess *session.Context, wd string, path string) bool {
	dirty, err := CheckDirty(sess, wd, path)
	return err == nil && dirty
}

// CheckDirty is like Dirty but returns the git status failure (wrapping
// Error) instead of reporting a clean tree.
func CheckDirty(sess *session.Context, wd string, path string) (bool, error) {
	statusCmd := exec.Command("git", "status", "--porcelain", "--untracked-files=all", "--", path)
	statusCmd.Dir = wd
	status, err := execRaw(sess, statusCmd)
	if err != nil {
		return false, fmt.Errorf("%w: status: %w", Error, err)
	}
	return len(bytes.TrimSpace(status)) > 0, nil
}

// CurrentBranch returns the checked out branch name, also on an unborn
// branch (a repository without commits). It returns an error
// wrapping Error when HEAD is detached.
func CurrentBranch(sess *session.Context, wd string) (string, error) {
	branchCmd := exec.Command("git", "branch", "--show-current")
	branchCmd.Dir = wd
	branch, err := execRaw(sess, branchCmd)
	if err != nil {
		return "", fmt.Errorf("%w: current branch: %w", Error, err)
	}

	name := strings.TrimSpace(string(branch))
	// --show-current prints nothing on a detached HEAD; "HEAD" is what
	// older callers and fakes report for it.
	if name == "" || name == "HEAD" {
		return "", fmt.Errorf("%w: current branch: detached HEAD", Error)
	}
	return name, nil
}

// CurrentRemote returns the name and URL of the remote that the checked out
// branch tracks. It needs an upstream configured for the branch (see
// `git rev-parse --abbrev-ref @{u}`) and fails with an error wrapping Error
// when there is none, when HEAD is detached, or when git cannot resolve the
// remote or its URL. Remote names containing slashes are supported.
func CurrentRemote(sess *session.Context, wd string) (name, url string, err error) {
	// Get remote name
	remoteNameCmd := exec.Command("git", "rev-parse", "--abbrev-ref", "@{u}")
	remoteNameCmd.Dir = wd
	_, err = execRaw(sess, remoteNameCmd)
	if err != nil {
		err = fmt.Errorf("%w: current remote: %w", Error, err)
		return
	}
	// Remote names may contain slashes (team/fork), so the upstream ref
	// cannot be split; ask git for the branch's configured remote.
	branch, err := CurrentBranch(sess, wd)
	if err != nil {
		return
	}
	remoteCmd := exec.Command("git", "config", "--get", fmt.Sprintf("branch.%s.remote", branch))
	remoteCmd.Dir = wd
	remoteOut, err := execRaw(sess, remoteCmd)
	if err != nil {
		err = fmt.Errorf("%w: current remote: %w", Error, err)
		return
	}
	name = strings.TrimSpace(string(remoteOut))

	// Get origin URL
	remoteConfigKey := fmt.Sprintf("remote.%s.url", name)
	remoteURLCmd := exec.Command("git", "config", "--get", remoteConfigKey)
	remoteURLCmd.Dir = wd
	remoteURL, err := execRaw(sess, remoteURLCmd)
	if err != nil {
		err = fmt.Errorf("%w: current remote url: %w", Error, err)
		return
	}
	url = strings.TrimSpace(string(remoteURL))

	return
}

// configValue reads a single `git config <key>` value for wd.
func configValue(sess *session.Context, wd, key string) (string, error) {
	cmd := exec.Command("git", "config", key)
	cmd.Dir = wd
	out, err := execRaw(sess, cmd)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", Error, key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CommitterIdentity reads the configured git committer name and email for
// wd (i.e. `git config user.name`/`user.email`).
func CommitterIdentity(sess *session.Context, wd string) (name, email string, err error) {
	nameCmd := exec.Command("git", "config", "user.name")
	nameCmd.Dir = wd
	nameOut, err := execRaw(sess, nameCmd)
	if err != nil {
		return "", "", fmt.Errorf("%w: committer name: %w", Error, err)
	}
	name = strings.TrimSpace(string(nameOut))

	emailCmd := exec.Command("git", "config", "user.email")
	emailCmd.Dir = wd
	emailOut, err := execRaw(sess, emailCmd)
	if err != nil {
		return "", "", fmt.Errorf("%w: committer email: %w", Error, err)
	}
	email = strings.TrimSpace(string(emailOut))

	return name, email, nil
}

// RemoteTagExists reports whether tag exists on origin. It reports false
// when the remote cannot be queried, which is indistinguishable from a
// missing tag; release code must use CheckRemoteTagExists.
func RemoteTagExists(sess *session.Context, wd string, origin, tag string) bool {
	ok, err := CheckRemoteTagExists(sess, wd, origin, tag)
	return err == nil && ok
}

// CheckRemoteTagExists is like RemoteTagExists but returns the ls-remote
// failure (wrapping Error), so an unreachable remote is not mistaken for a
// missing tag.
func CheckRemoteTagExists(sess *session.Context, wd string, origin, tag string) (bool, error) {
	tagCmd := exec.Command("git", "ls-remote", "--tags", "--", origin, tag)
	tagCmd.Dir = wd
	tagOutput, err := execRaw(sess, tagCmd)
	if err != nil {
		return false, fmt.Errorf("%w: ls-remote %s: %w", Error, origin, err)
	}
	return tagRefMatches(string(tagOutput), tag), nil
}

// TagExists reports whether tag exists locally. It reports false when git
// fails; release code must use CheckTagExists.
func TagExists(sess *session.Context, wd string, tag string) bool {
	ok, err := CheckTagExists(sess, wd, tag)
	return err == nil && ok
}

// CheckTagExists is like TagExists but returns the git failure (wrapping
// Error) instead of reporting a missing tag.
func CheckTagExists(sess *session.Context, wd string, tag string) (bool, error) {
	tagCmd := exec.Command("git", "tag", "-l", "--", tag)
	tagCmd.Dir = wd
	tagOutput, err := execRaw(sess, tagCmd)
	if err != nil {
		return false, fmt.Errorf("%w: tag list: %w", Error, err)
	}
	return tagRefMatches(string(tagOutput), tag), nil
}

// tagRefMatches reports whether output (from `git tag -l <tag>`, which
// lists just the tag name per line, or `git ls-remote --tags <remote>
// <tag>`, which lists "<hash>\trefs/tags/<tag>" per line, with dereferenced
// annotated tags also getting a "^{}"-suffixed line) contains a line that
// refers to exactly tag - not merely a substring match, which would
// wrongly report e.g. "v1.2" as existing when only "v1.2.0" does.
func tagRefMatches(output, tag string) bool {
	want := "refs/tags/" + tag
	for line := range strings.Lines(output) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		ref := fields[len(fields)-1]
		if ref == tag || ref == want || ref == want+"^{}" {
			return true
		}
	}
	return false
}

// Commit stages and commits the changes under the paths in arg, relative to
// wd; with no paths it uses ".". It returns nil without committing when
// `git status --porcelain --untracked-files=all` reports those paths clean, so
// the answer does not depend on status.showUntrackedFiles. Only arg is staged and
// committed, so other dirty or already staged files stay out of the commit.
// The commit carries a Signed-off-by trailer (git commit -s). Failures of
// git status, add or commit are returned wrapping Error.
func Commit(sess *session.Context, wd string, arg []string, commitMsg string) error {
	// Scope everything to arg so unrelated changes (dirty or already staged)
	// neither trigger nor join the commit.
	paths := arg
	if len(paths) == 0 {
		paths = []string{"."}
	}
	statusCmd := exec.Command("git", append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, paths...)...)
	statusCmd.Dir = wd
	status, err := execRaw(sess, statusCmd)
	if err != nil {
		return fmt.Errorf("%w: status: %w", Error, err)
	}
	if len(bytes.TrimSpace(status)) == 0 {
		return nil
	}
	gitadd := exec.Command("git", append([]string{"add", "--"}, paths...)...)
	gitadd.Dir = wd
	if err := execRun(sess, gitadd); err != nil {
		return fmt.Errorf("%w: add: %w", Error, err)
	}

	gitcommit := exec.Command("git", append([]string{"commit", "-sm", commitMsg, "--"}, paths...)...)
	gitcommit.Dir = wd
	if err := execRun(sess, gitcommit); err != nil {
		return fmt.Errorf("%w: commit: %w", Error, err)
	}

	return nil
}

// Clone clones remote into dir, which must not already exist as a non-empty
// directory. The parent is created if needed, so a caller need not prepare the
// destination.
//
// Cloning is a network operation with side effects on disk, so it belongs
// behind an explicit command rather than anything that runs implicitly.
func Clone(sess *session.Context, remote, dir string) error {
	if remote == "" {
		return fmt.Errorf("%w: clone: no remote", Error)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("%w: clone: %w", Error, err)
	}
	gitClone := exec.Command("git", "clone", "--", remote, dir)
	if err := execRun(sess, gitClone); err != nil {
		return fmt.Errorf("%w: clone %s: %w", Error, remote, err)
	}
	return nil
}

// Tag creates the annotated, GPG-signed tag (git tag -s) with message at HEAD
// in wd. It does not push the tag. Signing needs a configured signing key
// (user.signingkey or a default key), so Tag fails with an error wrapping
// Error when none is available or when the tag already exists.
func Tag(sess *session.Context, wd, tag, message string) error {
	gitTag := exec.Command("git", "tag", "-s", "-m", message, "--", tag)
	gitTag.Dir = wd
	if err := execRun(sess, gitTag); err != nil {
		return fmt.Errorf("%w: tag: %w", Error, err)
	}

	return nil
}
