// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

// Package version parses, validates and compares semantic versions and
// derives the version of a running binary or of a directory checkout.
//
// Versions follow the semantics of golang.org/x/mod/semver: they carry a "v"
// prefix, and shorthand such as "v1" or "v1.2" is valid. Build metadata is
// ignored when comparing.
package version

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// PRE is the default pre-release identifier for development versions.
const PRE = "devel"

// Error represents a versioning error.
var Error = errors.New("version")

// Version is a semantic version string.
type Version string

// String returns the string representation of the version.
func (v Version) String() string {
	return string(v)
}

// Build returns the build metadata of the version, if any.
func (v Version) Build() string {
	return strings.TrimPrefix(semverBuild(v.String()), "+")
}

// IsValid reports whether v is a valid semantic version. Shorthand such as
// "v1.2" is valid; a version without the "v" prefix is not.
func (v Version) IsValid() bool {
	return semverIsValid(string(v))
}

// UnmarshalJSON decodes a JSON string into a canonical version. A missing
// "v" prefix is added and the core MAJOR[.MINOR[.PATCH]] is padded with ".0"
// up to three parts; the pre-release and build parts are left untouched, so
// "1.0-beta" becomes "v1.0.0-beta". An empty string, null or an invalid
// version is an error.
//
// [Parse] on the other hand does not canonicalise: it only adds the "v"
// prefix and keeps shorthand such as "v1.2" as given.
func (v *Version) UnmarshalJSON(b []byte) error {
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return err
	}
	if str == "" {
		return fmt.Errorf("%w: empty version", Error)
	}
	if str[0] != 'v' {
		str = "v" + str
	}
	core, rest := str, ""
	if i := strings.IndexAny(str, "-+"); i >= 0 {
		core, rest = str[:i], str[i:]
	}
	for n := strings.Count(core, "."); n < 2; n++ {
		core += ".0"
	}
	str = core + rest
	if !IsValid(str) {
		return fmt.Errorf("%w: invalid version: %s", Error, str)
	}
	*v = Version(str)

	return nil
}

// Parse parses a version string and returns a valid [Version]. It adds a
// missing "v" prefix but does not pad shorthand: Parse("1.2") is "v1.2",
// which is valid per x/mod semver. An invalid string is an error.
func Parse(v string) (Version, error) {
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !IsValid(v) {
		return Version(""), fmt.Errorf("%w: invalid version: %s", Error, v)
	}
	return Version(v), nil
}

// IsValid reports whether v is a valid semantic version with the "v" prefix.
// Shorthand such as "v1.2" is valid.
func IsValid(v string) bool {
	return semverIsValid(v)
}

// Prerelease extracts the pre-release part of a semantic version.
func Prerelease(v string) string {
	return strings.TrimPrefix(semverPrerelease(v), "-")
}

// IsDev checks if the version is a development version.
func IsDev(v string) bool {
	return Prerelease(v) == PRE
}

// Current returns the version of the running binary. It uses only the Go
// build info embedded in the binary and never the working directory or any git
// repository, so it is the same wherever the program runs.
//
// A module version from the build info is returned as is, with "+dirty"
// appended to a pseudo-version of a modified tree. Without one (a "(devel)"
// main module version) the vcs.revision, vcs.time and vcs.modified build
// settings give "v<major>.0.1-devel+git.<commit>[.<unix time>][.dirty]". When
// there is no build info or no vcs.revision, it returns the fallback version,
// which embeds the current time (see [OfDir]). To get the version of a
// checkout use [OfDir].
func Current() Version {
	bi, _ := debug.ReadBuildInfo() // nil without build info
	return fromBuildInfo(bi)
}

// pseudoVersionRe matches the tail of a Go pseudo-version, with optional
// build metadata.
var pseudoVersionRe = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}(\+[0-9A-Za-z.-]+)?$`)

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// fromBuildInfo derives the version of a binary from its build info only.
func fromBuildInfo(bi *debug.BuildInfo) Version {
	if bi == nil {
		return fallbackVersion()
	}

	// A module version from the build info is used as is. A pseudo-version
	// (like v0.40.2-0.20250622225330-8992fbf30020, set when built from a
	// checkout with -buildvcs) of a modified tree gets "+dirty".
	if semverIsValid(bi.Main.Version) && !strings.HasSuffix(bi.Main.Version, "-devel") {
		version := bi.Main.Version
		if pseudoVersionRe.MatchString(version) && !strings.HasSuffix(version, "+dirty") {
			for _, setting := range bi.Settings {
				if setting.Key == "vcs.modified" && setting.Value == "true" {
					version += "+dirty"
					break
				}
			}
		}
		return Version(version)
	}

	var (
		major    = 0
		commit   = ""
		modified = false
		date     = ""
	)

	// The major version of a module with a /vN path suffix is N.
	if mp := path.Base(bi.Main.Path); len(mp) > 1 && mp[0] == 'v' && isDigits(mp[1:]) {
		if m, err := strconv.Atoi(mp[1:]); err == nil && m >= 2 {
			major = m
		}
	}

	for _, setting := range bi.Settings {
		switch setting.Key {
		case "vcs.revision":
			commit = setting.Value
			if len(commit) > 7 {
				commit = commit[:7] // Short commit hash
			}
		case "vcs.modified":
			modified = (setting.Value == "true")
		case "vcs.time":
			if d, err := time.Parse(time.RFC3339, setting.Value); err == nil {
				date = fmt.Sprintf("%d", d.Unix())
			}
		}
	}

	if commit == "" {
		return fallbackVersion()
	}

	suffix := fmt.Sprintf("+git.%s", commit)
	if date != "" {
		suffix += "." + date
	}
	if modified {
		suffix += ".dirty"
	}

	return Version(fmt.Sprintf("v%d.0.1-devel%s", major, suffix))
}

// OfDir returns the version of the git checkout in dir; an empty dir or "."
// means the working directory. At an exact tag it is the tag, after a tag a
// Go style pseudo-version, and with uncommitted changes "+dirty" is appended.
// After a release tag the pseudo-version is based on the next patch version
// (v1.2.3 gives v1.2.4-0.<time>-<hash>); after a pre-release tag it extends
// the tag (v1.2.3-rc.1 gives v1.2.3-rc.1.0.<time>-<hash>). Build metadata of
// the tag is dropped after the tag; at the tag it is kept and a dirty tree adds
// ".dirty" to it (v1.2.3+meta gives v1.2.3+meta.dirty), so the result stays a
// valid version. A repository without a usable tag
// gives "v0.0.1-devel+git.<commit>[.<unix time>][.dirty]". Outside a git
// repository (or when git is unavailable) it returns the fallback version
// "v0.0.1-devel+<unix milliseconds>", which embeds the current time and so
// differs on every call.
func OfDir(dir string) Version {
	if dir == "" || dir == "." {
		if wd, err := os.Getwd(); err != nil {
			return fallbackVersion()
		} else {
			dir = wd
		}
	}

	var (
		major    = 0
		commit   string
		modified bool
		date     string
	)

	commit, modified, date = getGitInfo(dir)

	// If we still have no commit info, fallback to a basic devel version
	if commit == "" {
		return fallbackVersion()
	}

	if v, ok := gitVersion(dir, commit, modified, date); ok {
		return v
	}

	// Fallback to original format if we can't get tag info
	suffix := fmt.Sprintf("+git.%s", commit)
	if date != "" {
		suffix += "." + date
	}
	if modified {
		suffix += ".dirty"
	}

	return Version(fmt.Sprintf("v%d.0.1-devel%s", major, suffix))
}

// Compare returns an integer comparing two versions according to
// semantic version precedence.
// The result will be 0 if v == w, -1 if v < w, or +1 if v > w.
func Compare(v Version, w Version) int {
	return semverCompare(v.String(), w.String())
}

// getGitInfo attempts to get Git information using command line
func getGitInfo(wd string) (commit string, modified bool, date string) {
	// Check if we're in a Git repository
	if !isGitRepo(wd) {
		return "", false, ""
	}

	// Get commit hash
	if cmd := exec.Command("git", "rev-parse", "--short=7", "HEAD"); cmd.Err == nil {
		cmd.Dir = wd
		if output, err := cmd.Output(); err == nil {
			commit = strings.TrimSpace(string(output))
		}
	}

	// Check if working directory is dirty
	if cmd := exec.Command("git", "diff-index", "--quiet", "HEAD", "--"); cmd.Err == nil {
		cmd.Dir = wd
		if err := cmd.Run(); err != nil {
			modified = true
		}
	}

	// Get commit date
	if commit != "" {
		if cmd := exec.Command("git", "show", "-s", "--format=%ct", commit); cmd.Err == nil {
			cmd.Dir = wd
			if output, err := cmd.Output(); err == nil {
				date = strings.TrimSpace(string(output))
			}
		}
	}

	return commit, modified, date
}

// gitVersion builds the version of the checkout in wd. At an exact tag it is
// the tag itself; after it, a pseudo-version based on the incremented tag.
// ok is false when no usable tag or timestamp is available.
func gitVersion(wd, commit string, modified bool, date string) (v Version, ok bool) {
	baseVersion, atTag := getLatestTag(wd)
	if baseVersion == "" {
		return "", false
	}
	if atTag {
		if modified {
			if strings.Contains(baseVersion, "+") {
				baseVersion += ".dirty"
			} else {
				baseVersion += "+dirty"
			}
		}
		return Version(baseVersion), true
	}

	timestamp := ""
	if date != "" {
		if ts, err := strconv.ParseInt(date, 10, 64); err == nil {
			timestamp = time.Unix(ts, 0).UTC().Format("20060102150405")
		}
	} else {
		timestamp = getCommitTime(wd)
	}

	// 12-character commit hash, same as Go uses.
	commit12 := commit
	if fullCommit := getFullCommitHash(wd); len(fullCommit) >= 12 {
		commit12 = fullCommit[:12]
	}
	if timestamp == "" || commit12 == "" {
		return "", false
	}

	s := fmt.Sprintf("%s.%s-%s", baseVersion, timestamp, commit12)
	if modified {
		s += "+dirty"
	}
	return Version(s), true
}

// getLatestTag attempts to get the base version for pseudo-version (matching Go's logic)
// atTag reports that HEAD is the tag itself, so base is the tag; otherwise
// base is the [pseudoBase] of the tag.
func getLatestTag(wd string) (base string, atTag bool) {
	if !isGitRepo(wd) {
		return "", false
	}

	// Get the nearest tag that is an ancestor of HEAD and a valid semver.
	// The glob also matches names such as v1.x.y or v1.2.3.4, so every
	// invalid hit is excluded and describe asked again. One git call per
	// invalid tag nearer than the first valid one.
	excluded := map[string]struct{}{}
	args := []string{"describe", "--tags", "--abbrev=0", "--match=v*.*.*"}
	for {
		cmd := exec.Command("git", args...)
		if cmd.Err != nil {
			return "", false
		}
		cmd.Dir = wd
		output, err := cmd.Output()
		if err != nil {
			return "", false
		}
		tag := strings.TrimSpace(string(output))
		if semverIsValid(tag) {
			// Check if we have commits after this tag
			if hasCommitsAfterTag(wd, tag) {
				return pseudoBase(tag), false
			}
			return tag, true
		}
		if _, seen := excluded[tag]; seen || tag == "" {
			// exclude pattern did not remove it (glob characters in name)
			return "", false
		}
		excluded[tag] = struct{}{}
		args = append(args, "--exclude="+tag)
	}
}

// hasCommitsAfterTag checks if there are commits after the given tag
func hasCommitsAfterTag(wd, tag string) bool {
	if !isGitRepo(wd) {
		return false
	}

	// Check if HEAD is different from the tag
	cmd := exec.Command("git", "rev-list", "--count", tag+"..HEAD")
	cmd.Dir = wd
	if output, err := cmd.Output(); err == nil {
		count := strings.TrimSpace(string(output))
		if c, err := strconv.Atoi(count); err == nil && c > 0 {
			return true
		}
	}

	return false
}

// pseudoBase returns the part of a pseudo-version before ".<time>-<hash>".
// Build metadata of the tag is dropped. For a release tag it is the next patch
// version with "-0" (v1.2.3 gives v1.2.4-0); for a pre-release tag it is the tag
// with ".0" (v1.2.3-rc.1 gives v1.2.3-rc.1.0), as Go's pseudo-versions do.
func pseudoBase(tag string) string {
	if i := strings.IndexByte(tag, '+'); i >= 0 {
		tag = tag[:i]
	}
	if semverPrerelease(tag) != "" {
		return tag + ".0"
	}
	return incrementPatchVersion(tag) + "-0"
}

// incrementPatchVersion increments the patch version of a semver tag
func incrementPatchVersion(tag string) string {
	if !strings.HasPrefix(tag, "v") {
		return tag
	}

	// Parse version like v0.40.1
	parts := strings.Split(tag[1:], ".")
	if len(parts) != 3 {
		return tag
	}

	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return tag
		}
	}

	// Semver sets no upper bound on the numbers, so the patch is
	// incremented as a decimal string.
	return "v" + parts[0] + "." + parts[1] + "." + incrementDecimal(parts[2])
}

// incrementDecimal adds one to a string of ASCII digits of any length.
func incrementDecimal(s string) string {
	b := []byte(s)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] != '9' {
			b[i]++
			return string(b)
		}
		b[i] = '0'
	}
	return "1" + string(b)
}

// getCommitTime gets the commit time in Go's pseudo-version format (YYYYMMDDHHMMSS)
func getCommitTime(wd string) string {
	if !isGitRepo(wd) {
		return ""
	}

	// Get commit time for current HEAD in UTC
	if cmd := exec.Command("git", "show", "-s", "--format=%ct", "HEAD"); cmd.Err == nil {
		cmd.Dir = wd
		if output, err := cmd.Output(); err == nil {
			if ts, err := strconv.ParseInt(strings.TrimSpace(string(output)), 10, 64); err == nil {
				t := time.Unix(ts, 0).UTC()
				return t.Format("20060102150405")
			}
		}
	}

	return ""
}

// getFullCommitHash gets the full commit hash
func getFullCommitHash(wd string) string {
	if !isGitRepo(wd) {
		return ""
	}

	if cmd := exec.Command("git", "rev-parse", "HEAD"); cmd.Err == nil {
		cmd.Dir = wd
		if output, err := cmd.Output(); err == nil {
			return strings.TrimSpace(string(output))
		}
	}

	return ""
}

// isGitRepo checks if current directory is in a Git repository
func isGitRepo(wd string) bool {
	cmd := exec.Command("git", "rev-parse", "--git-dir")
	cmd.Dir = wd
	return cmd.Run() == nil
}

// fallbackVersion returns a basic development version when no VCS info is
// available. It embeds the current time in milliseconds, so it differs on
// every call.
func fallbackVersion() Version {
	return Version(fmt.Sprintf("v0.0.1-devel+%d", time.Now().UnixMilli()))
}
