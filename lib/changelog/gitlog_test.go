// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func commitBlock(short, long, author, message string) string {
	return strings.Join([]string{
		":COMMIT_START:",
		"SHORT:" + short,
		"LONG:" + long,
		"AUTHOR:" + author,
		"MESSAGE:" + message,
		":COMMIT_END:",
	}, "\n")
}

func TestParseGitLogBasicEntries(t *testing.T) {
	log := strings.Join([]string{
		commitBlock("abc1111", "abc1111full", "Jane Doe", "feat: add new widget"),
		commitBlock("abc2222", "abc2222full", "John Roe", "fix(cli): correct flag parsing"),
	}, "\n")

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Equal(t, 2, len(r.Entries()), "unexpected entry count")
	testutils.Equal(t, 0, len(r.Breaking()), "expected no breaking changes")

	testutils.Equal(t, "add new widget", r.Entries()[0].Subject, "unexpected first subject")
	testutils.Equal(t, "feat", r.Entries()[0].Typ.Typ, "unexpected first type")

	testutils.Equal(t, "correct flag parsing", r.Entries()[1].Subject, "unexpected second subject")
	testutils.Equal(t, "cli", r.Entries()[1].Typ.Scope, "unexpected second scope")
}

func TestParseGitLogBreakingChange(t *testing.T) {
	msg := "feat(api): rework client\n\nBREAKING CHANGE: client constructor signature changed"
	log := commitBlock("def3333", "def3333full", "Jane Doe", msg)

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "expected the feat line to also be recorded as a regular entry")
	testutils.Equal(t, 1, len(r.Breaking()), "expected one breaking change")
	testutils.Equal(t, "client constructor signature changed", r.Breaking()[0].Subject, "unexpected breaking subject")
	testutils.Assert(t, r.HasMajorUpdate(), "expected a major update")
}

func TestParseGitLogMultilineSubject(t *testing.T) {
	msg := "fix: correct a bug\nthat spans two lines"
	log := commitBlock("ghi4444", "ghi4444full", "Jane Doe", msg)

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count")
	testutils.Equal(t, "correct a bug that spans two lines", r.Entries()[0].Subject, "expected multiline subject to be joined")
}

func TestParseGitLogUnrecognizedTypeSkipped(t *testing.T) {
	log := commitBlock("jkl5555", "jkl5555full", "Jane Doe", "notarealtype: should be skipped")

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Assert(t, r.Empty(), "expected an unrecognized commit type to be skipped entirely")
}

func TestParseGitLogEmpty(t *testing.T) {
	r, err := ParseGitLog("")
	testutils.NoError(t, err)
	testutils.Assert(t, r.Empty(), "expected an empty log to produce an empty release")
}

func TestFromCommitsDirect(t *testing.T) {
	commits := []Commit{
		{shortHash: "a", longHash: "afull", author: "Jane", message: "chore: tidy up"},
	}
	r, err := FromCommits(commits)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count")
	testutils.Assert(t, r.HasPatchUpdate(), "expected chore to be classified as a patch update")
}

// TestFromCommitsMultipleEntriesOneUnrecognized covers a single commit whose
// message contains two conventional-commit lines, the first with an
// unrecognized type. Only the previous (first) entry is looked up via
// ParseEntryType before starting the new one, so this exercises that
// skip-on-error path independently from the final pending-entry path.
func TestFromCommitsMultipleEntriesOneUnrecognized(t *testing.T) {
	commits := []Commit{
		{shortHash: "a", longHash: "afull", author: "Jane", message: "notarealtype: skipped\nfix: kept"},
	}
	r, err := FromCommits(commits)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "expected only the recognized entry to be recorded")
	testutils.Equal(t, "kept", r.Entries()[0].Subject, "unexpected surviving subject")
}

func TestParseGitLogBangBreaking(t *testing.T) {
	log := strings.Join([]string{
		commitBlock("aaa1111", "aaa1111full", "Jane Doe", "feat!: x"),
		commitBlock("bbb2222", "bbb2222full", "Jane Doe", "fix(scope)!: y"),
	}, "\n")

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Equal(t, 2, len(r.Entries()), "expected both commits as regular entries")
	testutils.Equal(t, "feat", r.Entries()[0].Typ.Typ, "unexpected first type")
	testutils.Equal(t, "x", r.Entries()[0].Subject, "unexpected first subject")
	testutils.Equal(t, "fix", r.Entries()[1].Typ.Typ, "unexpected second type")
	testutils.Equal(t, "scope", r.Entries()[1].Typ.Scope, "scope should be kept")
	testutils.Equal(t, 2, len(r.Breaking()), "expected two breaking entries")
	testutils.Equal(t, "", r.Breaking()[0].Typ.Scope, "unscoped header has no scope")
	testutils.Equal(t, "scope", r.Breaking()[1].Typ.Scope, "scope should be kept in the breaking entry")
	testutils.Equal(t, EntryKindMajor, r.Breaking()[1].Typ.Kind, "breaking entry stays major")
	testutils.Assert(t, r.HasMajorUpdate(), "expected a major update")
}

func TestFromCommitsBreakingScope(t *testing.T) {
	r, err := FromCommits([]Commit{
		NewCommit("s", "l", "a", "fix(api)!: drop x\n\nbody"),
		NewCommit("s2", "l2", "a", "feat(cli): new\n\nBREAKING CHANGE: flag removed"),
		NewCommit("s3", "l3", "a", "feat: plain\n\nBREAKING CHANGE: gone"),
	})
	testutils.NoError(t, err)
	b := r.Breaking()
	testutils.Equal(t, 3, len(b), "expected three breaking entries")
	testutils.Equal(t, "api", b[0].Typ.Scope, "bang header scope")
	testutils.Equal(t, "cli", b[1].Typ.Scope, "footer takes the header scope")
	testutils.Equal(t, "", b[2].Typ.Scope, "no header scope")
}

func TestParseGitLogBangWithFooterSingleBreaking(t *testing.T) {
	msg := "feat!: drop api\n\nBREAKING CHANGE: api removed"
	r, err := ParseGitLog(commitBlock("ccc3333", "ccc3333full", "Jane Doe", msg))
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "expected one regular entry")
	testutils.Equal(t, 1, len(r.Breaking()), "footer and ! must not double-count")
	testutils.Equal(t, "api removed", r.Breaking()[0].Subject, "footer description should win")
}

func TestFromCommitsBodyNotInSubject(t *testing.T) {
	r, err := FromCommits([]Commit{{shortHash: "a", longHash: "afull", author: "J", message: "fix(x): one\n\nBody para.\n\nRefs: #1\n"}})
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count")
	testutils.Equal(t, "one", r.Entries()[0].Subject, "body must not leak into subject")
}

func TestFromCommitsBreakingContinuation(t *testing.T) {
	msg := "feat!: x\n\nBREAKING CHANGE: gone\nmore detail\n\nRefs: #1"
	r, err := FromCommits([]Commit{{shortHash: "a", longHash: "afull", author: "J", message: msg}})
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Breaking()), "unexpected breaking count")
	testutils.Equal(t, "gone more detail", r.Breaking()[0].Subject, "continuation expected")
}

func TestFromCommitsBreakingStopsAtFooter(t *testing.T) {
	msg := "feat: x\n\nBREAKING CHANGE: gone\nmore\nRefs: #1"
	r, err := FromCommits([]Commit{{shortHash: "a", longHash: "afull", author: "J", message: msg}})
	testutils.NoError(t, err)
	testutils.Equal(t, "gone more", r.Breaking()[0].Subject, "footer must end breaking")
}

func TestParseGitLogMessageBodyFieldMarkers(t *testing.T) {
	log := ":COMMIT_START:\nSHORT:a\nLONG:along\nAUTHOR:Jane\nMESSAGE:fix: a\n\nSHORT: not a field\nLONG: x\nAUTHOR: y\nMESSAGE: z\n:COMMIT_END:\n"

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count")
	e := r.Entries()[0]
	testutils.Equal(t, "a", e.ShortHash, "short hash overwritten by message body")
	testutils.Equal(t, "along", e.LongHash, "long hash overwritten by message body")
	testutils.Equal(t, "Jane", e.Author, "author overwritten by message body")
}

func TestParseGitLogLongLine(t *testing.T) {
	log := ":COMMIT_START:\nMESSAGE:fix: " + strings.Repeat("x", 100000) + "\n:COMMIT_END:\n"

	r, err := ParseGitLog(log)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count")
}

func TestFromCommitsParenthesesInSubject(t *testing.T) {
	tests := []struct {
		message string
		typ     string
		subject string
	}{
		{"fix: handle foo(bar): x", "fix", "handle foo(bar): x"},
		{"fix(a): call f(x): y", "fix", "call f(x): y"},
		{"feat!: drop f(x): y", "feat", "drop f(x): y"},
		{"fix(a)!: call f(x): y", "fix", "call f(x): y"},
	}
	for _, tt := range tests {
		t.Run(tt.message, func(t *testing.T) {
			r, err := FromCommits([]Commit{{shortHash: "a", longHash: "afull", author: "Jane", message: tt.message}})
			if !testutils.NoError(t, err) {
				return
			}
			if !testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count") {
				return
			}
			testutils.Equal(t, tt.typ, r.Entries()[0].Typ.Typ, "unexpected type")
			testutils.Equal(t, tt.subject, r.Entries()[0].Subject, "unexpected subject")
		})
	}
}

func TestFromCommitsBreakingHyphenSynonym(t *testing.T) {
	msg := "feat: x\n\nBREAKING-CHANGE: gone\nmore detail\nRefs: #1"
	r, err := FromCommits([]Commit{{shortHash: "a", longHash: "afull", author: "J", message: msg}})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, 1, len(r.Breaking()), "unexpected breaking count") {
		return
	}
	testutils.Equal(t, "gone more detail", r.Breaking()[0].Subject, "continuation expected")
	testutils.Equal(t, 1, len(r.Entries()), "feat entry must remain")
}

func TestFromCommitsBuildAndCapitalisedType(t *testing.T) {
	tests := []struct {
		msg     string
		wantTyp string
	}{
		{"build: x", "build"},
		{"Fix: y", "fix"},
	}
	for _, tt := range tests {
		t.Run(tt.msg, func(t *testing.T) {
			r, err := FromCommits([]Commit{NewCommit("s", "l", "a", tt.msg)})
			if !testutils.NoError(t, err) {
				return
			}
			entries := r.Entries()
			if !testutils.Equal(t, 1, len(entries)) {
				return
			}
			testutils.Equal(t, tt.wantTyp, entries[0].Typ.Typ)
		})
	}
}

func TestFromCommitsBareBreakingUsesHeaderSubject(t *testing.T) {
	for _, msg := range []string{
		"feat: a\n\nBREAKING CHANGE:\n",
		"feat: a\n\nBREAKING CHANGE: ",
	} {
		r, err := FromCommits([]Commit{NewCommit("abc1234", "abc1234full", "Jane", msg)})
		if !testutils.NoError(t, err) {
			return
		}
		if !testutils.Equal(t, 1, len(r.Breaking()), "breaking count for %q", msg) {
			return
		}
		testutils.Equal(t, "a", r.Breaking()[0].Subject, "breaking subject for %q", msg)
	}
}

func TestFromCommitsSubjectTrimmed(t *testing.T) {
	r, err := FromCommits([]Commit{NewCommit("abc1234", "abc1234full", "Jane", "feat:  a  ")})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, 1, len(r.Entries()), "entry count") {
		return
	}
	testutils.Equal(t, "a", r.Entries()[0].Subject, "subject")
}

func TestParseGitLogUnterminatedFinalCommit(t *testing.T) {
	log := ":COMMIT_START:\nSHORT:a\nLONG:b\nAUTHOR:c\nMESSAGE:feat!: x"

	r, err := ParseGitLog(log)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, len(r.Entries()), "unterminated final commit must be kept")
	testutils.Equal(t, "x", r.Entries()[0].Subject, "unexpected subject")
	testutils.Equal(t, "a", r.Entries()[0].ShortHash, "unexpected short hash")
	testutils.Assert(t, r.HasMajorUpdate(), "breaking change in truncated commit must bump major")
}

func TestParseGitLogUnterminatedAfterTerminated(t *testing.T) {
	log := commitBlock("a1", "a1full", "A", "fix: first") + "\n" +
		":COMMIT_START:\nSHORT:b2\nLONG:b2full\nAUTHOR:B\nMESSAGE:feat: second\n"

	r, err := ParseGitLog(log)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(r.Entries()), "unexpected entry count")
	testutils.Equal(t, "second", r.Entries()[1].Subject, "unexpected second subject")
}

func TestParseGitLogMissingEndMarkerBetweenCommits(t *testing.T) {
	log := ":COMMIT_START:\nSHORT:a1\nLONG:a1full\nAUTHOR:A\nMESSAGE:feat!: first\n" +
		commitBlock("b2", "b2full", "B", "fix: second")

	r, err := ParseGitLog(log)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(r.Entries()), "commit without end marker must not be dropped")
	testutils.Equal(t, "first", r.Entries()[0].Subject, "unexpected first subject")
	testutils.Equal(t, "second", r.Entries()[1].Subject, "unexpected second subject")
	testutils.Assert(t, r.HasMajorUpdate(), "breaking change must be kept")
}

func TestParseGitLogStrayEndMarkerIgnored(t *testing.T) {
	log := ":COMMIT_END:\n" + commitBlock("a1", "a1full", "A", "fix: only")

	r, err := ParseGitLog(log)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, len(r.Entries()), "unexpected entry count")
}
