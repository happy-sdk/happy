// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
	"golang.org/x/mod/modfile"
)

// fixturePkg builds a Package from a constructed go.mod. requires maps
// import path to version.
func fixturePkg(t *testing.T, imp, lastTag string, requires ...string) *Package {
	t.Helper()
	var sb strings.Builder
	sb.WriteString("module " + imp + "\n\ngo 1.24\n")
	for i := 0; i+1 < len(requires); i += 2 {
		sb.WriteString("\nrequire " + requires[i] + " " + requires[i+1] + "\n")
	}
	mf, err := modfile.Parse("go.mod", []byte(sb.String()), nil)
	if !testutils.NoError(t, err, "parse go.mod") {
		t.FailNow()
	}
	return &Package{
		Import:         imp,
		TagPrefix:      strings.TrimPrefix(imp, "example.com/") + "/",
		Modfile:        mf,
		LastReleaseTag: strings.TrimPrefix(imp, "example.com/") + "/" + lastTag,
	}
}

func indexOf(t *testing.T, s []string, v string) int {
	t.Helper()
	i := slices.Index(s, v)
	if !testutils.Assert(t, i >= 0, "%q not found in %v", v, s) {
		t.FailNow()
	}
	return i
}

func TestTopologicalReleaseQueueOrder(t *testing.T) {
	// c depends on b, b depends on a; given in reverse order.
	a := fixturePkg(t, "example.com/a", "v1.0.0")
	b := fixturePkg(t, "example.com/b", "v1.0.0", "example.com/a", "v1.0.0")
	c := fixturePkg(t, "example.com/c", "v1.0.0", "example.com/b", "v1.0.0")
	pkgs := []*Package{c, b, a}

	queue, err := TopologicalReleaseQueue(pkgs)
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Assert(t, indexOf(t, queue, a.Import) < indexOf(t, queue, b.Import) &&
		indexOf(t, queue, b.Import) < indexOf(t, queue, c.Import),
		"dependencies must precede dependents, got %v", queue) {
		return
	}
	got := []string{pkgs[0].Import, pkgs[1].Import, pkgs[2].Import}
	testutils.Assert(t, slices.Equal(got, queue), "pkgs slice order %v must match queue %v", got, queue)
}

func TestTopologicalReleaseQueueCycle(t *testing.T) {
	a := fixturePkg(t, "example.com/a", "v1.0.0", "example.com/b", "v1.0.0")
	b := fixturePkg(t, "example.com/b", "v1.0.0", "example.com/a", "v1.0.0")

	// Capture stdout: a cycle must be reported through the error only.
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	orig := os.Stdout
	os.Stdout = w
	_, qerr := TopologicalReleaseQueue([]*Package{a, b})
	os.Stdout = orig
	_ = w.Close()
	out, _ := io.ReadAll(r)

	if !testutils.Error(t, qerr, "expected an error for circular dependency") {
		return
	}
	if !testutils.ContainsString(t, qerr.Error(), "circular dependency", "unexpected error") {
		return
	}
	testutils.Equal(t, 0, len(out), "TopologicalReleaseQueue wrote to stdout: %q", out)
}

func TestTopologicalReleaseQueueBumpsDependent(t *testing.T) {
	a := fixturePkg(t, "example.com/a", "v1.2.0")
	a.NextReleaseTag = "a/v1.3.0"
	b := fixturePkg(t, "example.com/b", "v1.0.0", "example.com/a", "v1.2.0")

	_, err := TopologicalReleaseQueue([]*Package{b, a})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, "b/v1.0.1", b.NextReleaseTag, "NextReleaseTag") {
		return
	}
	if !testutils.Assert(t, b.NeedsRelease && b.UpdateDeps, "dependent must be flagged NeedsRelease/UpdateDeps: %+v", b) {
		return
	}
	testutils.Equal(t, "v1.3.0", b.Modfile.Require[0].Mod.Version, "required version")
}

func TestSetDep(t *testing.T) {
	tests := []struct {
		name        string
		internal    bool
		have        string
		next        string
		set         string
		wantChanged bool
		wantTag     string
		wantVer     string
	}{
		{"newer bumps patch", false, "v1.0.0", "", "v1.1.0", true, "p/v1.0.1", "v1.1.0"},
		{"same version is a no-op", false, "v1.1.0", "", "v1.1.0", false, "", "v1.1.0"},
		{"older version is a no-op", false, "v1.2.0", "", "v1.1.0", false, "", "v1.2.0"},
		{"internal is untouched", true, "v1.0.0", "", "v1.1.0", false, "", "v1.0.0"},
		{"existing next tag preserved", false, "v1.0.0", "p/v1.5.0", "v1.1.0", true, "p/v1.5.0", "v1.1.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := fixturePkg(t, "example.com/p", "v1.0.0", "example.com/dep", tt.have)
			p.IsInternal = tt.internal
			p.NextReleaseTag = tt.next
			ver, err := version.Parse(tt.set)
			if !testutils.NoError(t, err) {
				return
			}
			if !testutils.NoError(t, p.SetDep("example.com/dep", ver)) {
				return
			}
			if !testutils.Assert(t, p.NeedsRelease == tt.wantChanged && p.UpdateDeps == tt.wantChanged,
				"NeedsRelease=%v UpdateDeps=%v, want %v", p.NeedsRelease, p.UpdateDeps, tt.wantChanged) {
				return
			}
			if !testutils.Equal(t, tt.wantTag, p.NextReleaseTag, "NextReleaseTag") {
				return
			}
			testutils.Equal(t, tt.wantVer, p.Modfile.Require[0].Mod.Version, "version")
		})
	}
}

func TestGetCommonDeps(t *testing.T) {
	a := fixturePkg(t, "example.com/a", "v1.0.0",
		"github.com/x/shared", "v1.2.0", "github.com/x/only-a", "v1.0.0", "example.com/b", "v1.0.0")
	b := fixturePkg(t, "example.com/b", "v1.0.0",
		"github.com/x/shared", "v1.5.0", "github.com/x/pair", "v0.1.0")
	c := fixturePkg(t, "example.com/c", "v1.0.0",
		"github.com/x/shared", "v1.0.0", "github.com/x/pair", "v0.2.0")

	deps, err := GetCommonDeps([]*Package{a, b, c})
	if !testutils.NoError(t, err) {
		return
	}
	var names []string
	for _, d := range deps {
		names = append(names, d.Import)
	}
	// sorted, internal and single-use deps excluded
	want := []string{"github.com/x/pair", "github.com/x/shared"}
	if !testutils.Assert(t, slices.Equal(names, want), "deps = %v, want %v", names, want) {
		return
	}

	shared := deps[1]
	if !testutils.Assert(t, shared.MinVersion.String() == "v1.0.0" && shared.MaxVersion.String() == "v1.5.0",
		"shared min/max = %s/%s", shared.MinVersion, shared.MaxVersion) {
		return
	}
	testutils.Len(t, shared.UsedBy, 3, "shared UsedBy = %v", shared.UsedBy)
}

func TestGetCommonDepsDeterministic(t *testing.T) {
	var reqs1, reqs2 []string
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		reqs1 = append(reqs1, "github.com/x/"+n, "v1.0.0")
		reqs2 = append(reqs2, "github.com/x/"+n, "v1.1.0")
	}
	p1 := fixturePkg(t, "example.com/p1", "v1.0.0", reqs1...)
	p2 := fixturePkg(t, "example.com/p2", "v1.0.0", reqs2...)

	for i := 0; i < 20; i++ {
		deps, err := GetCommonDeps([]*Package{p1, p2})
		if !testutils.NoError(t, err) {
			return
		}
		sorted := slices.IsSortedFunc(deps, func(a, b Dependency) int { return strings.Compare(a.Import, b.Import) })
		if !testutils.Assert(t, sorted, "iteration %d: result not sorted by import: %v", i, deps) {
			return
		}
	}
}
