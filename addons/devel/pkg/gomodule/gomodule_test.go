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
	if err != nil {
		t.Fatalf("parse go.mod: %v", err)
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
	if i < 0 {
		t.Fatalf("%q not found in %v", v, s)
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
	if err != nil {
		t.Fatal(err)
	}
	if !(indexOf(t, queue, a.Import) < indexOf(t, queue, b.Import) &&
		indexOf(t, queue, b.Import) < indexOf(t, queue, c.Import)) {
		t.Fatalf("dependencies must precede dependents, got %v", queue)
	}
	got := []string{pkgs[0].Import, pkgs[1].Import, pkgs[2].Import}
	if !slices.Equal(got, queue) {
		t.Fatalf("pkgs slice order %v must match queue %v", got, queue)
	}
}

func TestTopologicalReleaseQueueCycle(t *testing.T) {
	a := fixturePkg(t, "example.com/a", "v1.0.0", "example.com/b", "v1.0.0")
	b := fixturePkg(t, "example.com/b", "v1.0.0", "example.com/a", "v1.0.0")

	// Capture stdout: a cycle must be reported through the error only.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	_, qerr := TopologicalReleaseQueue([]*Package{a, b})
	os.Stdout = orig
	_ = w.Close()
	out, _ := io.ReadAll(r)

	if qerr == nil {
		t.Fatal("expected an error for circular dependency")
	}
	if !strings.Contains(qerr.Error(), "circular dependency") {
		t.Fatalf("unexpected error: %v", qerr)
	}
	if len(out) != 0 {
		t.Fatalf("TopologicalReleaseQueue wrote to stdout: %q", out)
	}
}

func TestTopologicalReleaseQueueBumpsDependent(t *testing.T) {
	a := fixturePkg(t, "example.com/a", "v1.2.0")
	a.NextReleaseTag = "a/v1.3.0"
	b := fixturePkg(t, "example.com/b", "v1.0.0", "example.com/a", "v1.2.0")

	if _, err := TopologicalReleaseQueue([]*Package{b, a}); err != nil {
		t.Fatal(err)
	}
	if b.NextReleaseTag != "b/v1.0.1" {
		t.Fatalf("NextReleaseTag = %q, want b/v1.0.1", b.NextReleaseTag)
	}
	if !b.NeedsRelease || !b.UpdateDeps {
		t.Fatalf("dependent must be flagged NeedsRelease/UpdateDeps: %+v", b)
	}
	if got := b.Modfile.Require[0].Mod.Version; got != "v1.3.0" {
		t.Fatalf("required version = %q, want v1.3.0", got)
	}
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
			if err != nil {
				t.Fatal(err)
			}
			if err := p.SetDep("example.com/dep", ver); err != nil {
				t.Fatal(err)
			}
			if p.NeedsRelease != tt.wantChanged || p.UpdateDeps != tt.wantChanged {
				t.Fatalf("NeedsRelease=%v UpdateDeps=%v, want %v", p.NeedsRelease, p.UpdateDeps, tt.wantChanged)
			}
			if p.NextReleaseTag != tt.wantTag {
				t.Fatalf("NextReleaseTag=%q, want %q", p.NextReleaseTag, tt.wantTag)
			}
			if got := p.Modfile.Require[0].Mod.Version; got != tt.wantVer {
				t.Fatalf("version=%q, want %q", got, tt.wantVer)
			}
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
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range deps {
		names = append(names, d.Import)
	}
	// sorted, internal and single-use deps excluded
	want := []string{"github.com/x/pair", "github.com/x/shared"}
	if !slices.Equal(names, want) {
		t.Fatalf("deps = %v, want %v", names, want)
	}

	shared := deps[1]
	if shared.MinVersion.String() != "v1.0.0" || shared.MaxVersion.String() != "v1.5.0" {
		t.Fatalf("shared min/max = %s/%s", shared.MinVersion, shared.MaxVersion)
	}
	if len(shared.UsedBy) != 3 {
		t.Fatalf("shared UsedBy = %v", shared.UsedBy)
	}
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
		if err != nil {
			t.Fatal(err)
		}
		if !slices.IsSortedFunc(deps, func(a, b Dependency) int { return strings.Compare(a.Import, b.Import) }) {
			t.Fatalf("iteration %d: result not sorted by import: %v", i, deps)
		}
	}
}
