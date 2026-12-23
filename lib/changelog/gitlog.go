// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog

import (
	"bufio"
	"io"
	"regexp"
	"strings"
)

// Commit is a single raw commit record as read from `git log`, before it has
// been split into conventional-commit Entries.
type Commit struct {
	message   string
	shortHash string
	longHash  string
	author    string
}

// NewCommit returns a Commit with the given abbreviated hash, full hash,
// author and raw commit message (subject, body and footers). Use it to build
// the input of FromCommits without going through ParseGitLog.
func NewCommit(shortHash, longHash, author, message string) Commit {
	return Commit{message: message, shortHash: shortHash, longHash: longHash, author: author}
}

// ParseGitLog parses the output of a `git log` invocation formatted as:
//
//	--pretty=format::COMMIT_START:%nSHORT:%h%nLONG:%H%nAUTHOR:%an%nMESSAGE:%B:COMMIT_END:
//
// into a Release, classifying each conventional-commit message into regular
// changes or breaking changes.
//
// Field markers (SHORT:, LONG:, AUTHOR:, MESSAGE:) are recognised only outside
// the MESSAGE field. Once MESSAGE: has started, every line belongs to the
// message, whatever it looks like, until a line starting with :COMMIT_END: or
// :COMMIT_START: terminates it; hash and author fields are never overwritten
// from message lines. Lines of any length are accepted.
//
// Truncated input is tolerated rather than rejected: a commit still open at
// the end of the input, or one followed by :COMMIT_START: without a
// :COMMIT_END:, is kept as it was read so that a breaking change in it is not
// lost. A :COMMIT_END: with no open commit is ignored. No error is returned
// for these cases.
func ParseGitLog(log string) (*Release, error) {
	var commits []Commit
	reader := bufio.NewReader(strings.NewReader(log))
	var currentCommit Commit
	var currentField *string
	inMessage := false
	// pending is true while a commit has been started but not yet appended.
	pending := false

	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		if line == "" && err == io.EOF {
			break
		}
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")

		switch {
		case strings.HasPrefix(line, ":COMMIT_START:"):
			if pending {
				commits = append(commits, currentCommit)
			}
			pending = true
			currentCommit = Commit{}
			currentField = nil
			inMessage = false
		case strings.HasPrefix(line, ":COMMIT_END:"):
			if pending {
				commits = append(commits, currentCommit)
			}
			pending = false
			currentField = nil
			inMessage = false
		case inMessage:
			*currentField += "\n" + line
		case strings.HasPrefix(line, "SHORT:"):
			currentField = &currentCommit.shortHash
			*currentField = strings.TrimPrefix(line, "SHORT:")
		case strings.HasPrefix(line, "LONG:"):
			currentField = &currentCommit.longHash
			*currentField = strings.TrimPrefix(line, "LONG:")
		case strings.HasPrefix(line, "AUTHOR:"):
			currentField = &currentCommit.author
			*currentField = strings.TrimPrefix(line, "AUTHOR:")
		case strings.HasPrefix(line, "MESSAGE:"):
			currentField = &currentCommit.message
			*currentField = strings.TrimPrefix(line, "MESSAGE:")
			inMessage = true
		case currentField != nil:
			*currentField += "\n" + line
		}

		if err == io.EOF {
			break
		}
	}

	// Input cut off before the final :COMMIT_END: must not lose that commit.
	if pending {
		commits = append(commits, currentCommit)
	}

	return FromCommits(commits)
}

var commitRegex = regexp.MustCompile(`^(?P<Type>[A-Za-z]+)(?:\((?P<Scope>[^\)]*)\))?(?P<Bang>!)?: (?P<Subject>.+)$`)

var footerRegex = regexp.MustCompile(`^[A-Za-z][A-Za-z-]*(: | #)`)

// FromCommits classifies a slice of raw Commits into a Release. Create the
// commits with NewCommit.
func FromCommits(commits []Commit) (*Release, error) {
	release := &Release{}

	// The Conventional Commits spec treats BREAKING-CHANGE as a synonym.
	cutBreakingPrefix := func(line string) (string, bool) {
		for _, p := range []string{"BREAKING CHANGE:", "BREAKING-CHANGE:"} {
			if rest, ok := strings.CutPrefix(line, p); ok {
				return rest, true
			}
		}
		return "", false
	}

	for _, commit := range commits {
		lines := strings.Split(commit.message, "\n")
		var currentSubject, currentType, currentScope string
		var currentBang, hasFooter bool
		// bangSubjects holds subjects of "type!:" lines; they are reported as
		// breaking only if the commit has no explicit BREAKING CHANGE footer.
		type bangEntry struct{ subject, scope string }
		var bangSubjects []bangEntry
		flush := func() {
			if currentSubject == "" {
				return
			}
			eTyp, err := ParseEntryType(currentType, currentScope)
			if err == nil {
				release.Add(commit.shortHash, commit.longHash, commit.author, currentSubject, eTyp)
				if currentBang {
					bangSubjects = append(bangSubjects, bangEntry{currentSubject, currentScope})
				}
			}
			currentSubject = ""
		}
		// breaking holds a pending BREAKING CHANGE footer, which continues
		// over following lines until a blank line or another footer.
		var breaking []string
		inBreaking := false
		// headerSubject is the subject of the commit's first conventional
		// header; it stands in for a BREAKING CHANGE footer without text.
		var headerSubject, headerScope string
		endBreaking := func() {
			if inBreaking {
				text := strings.TrimSpace(strings.Join(breaking, " "))
				if text == "" {
					text = headerSubject
				}
				if text != "" {
					release.AddScopedBreakingChange(commit.shortHash, commit.longHash, commit.author, text, headerScope)
				}
			}
			breaking, inBreaking = nil, false
		}
		// Entry headers are only recognised before the first blank line;
		// afterwards lines are body or footers.
		inHeader := true

		for _, line := range lines {
			line = strings.TrimSpace(line)

			if line == "" {
				flush()
				endBreaking()
				inHeader = false
				continue
			}

			if subject, ok := cutBreakingPrefix(line); ok {
				flush()
				endBreaking()
				hasFooter = true
				inHeader = false
				inBreaking = true
				breaking = []string{strings.TrimSpace(subject)}
				continue
			}

			if inBreaking {
				if footerRegex.MatchString(line) {
					endBreaking()
				} else {
					breaking = append(breaking, line)
					continue
				}
			}

			if !inHeader {
				continue
			}

			if matches := commitRegex.FindStringSubmatch(line); matches != nil {
				// Add the previous entry
				flush()
				// Start a new entry
				currentType, currentScope, currentSubject = matches[1], matches[2], strings.TrimSpace(matches[4])
				if headerSubject == "" {
					headerSubject, headerScope = currentSubject, currentScope
				}
				currentBang = matches[3] == "!"
			} else if currentSubject != "" {
				// Wrapped subject line
				currentSubject += " " + line
			}
		}

		endBreaking()
		// Add the last entry if there's one pending
		flush()

		if !hasFooter {
			for _, b := range bangSubjects {
				release.AddScopedBreakingChange(commit.shortHash, commit.longHash, commit.author, b.subject, b.scope)
			}
		}
	}

	return release, nil
}
