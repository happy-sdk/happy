// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestGetLatestVersionUnknownModule(t *testing.T) {
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	ver, err := GetLatestVersion("example.invalid/nonexistent/mod", t.TempDir())
	testutils.Error(t, err, "unknown module must fail")
	testutils.Equal(t, "", ver, "no version on failure")
}

// writeFile creates dir and writes name below it.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(path, []byte(content), 0o644)) {
		t.FailNow()
	}
}

// offlineGo isolates the go command from the network and the user's caches.
func offlineGo(t *testing.T, proxy string) {
	t.Helper()
	t.Setenv("GOPROXY", proxy)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GONOSUMDB", "*")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOWORK", "off")
}

// fakeProxy lays out a file:// module proxy serving example.test/mod at version.
func fakeProxy(t *testing.T, version string) string {
	t.Helper()
	root := t.TempDir()
	const base = "example.test/mod/@v/"
	writeFile(t, root, base+"list", version+"\n")
	writeFile(t, root, base+version+".info", `{"Version":"`+version+`","Time":"2024-01-01T00:00:00Z"}`)
	writeFile(t, root, base+version+".mod", "module example.test/mod\n")
	return "file://" + filepath.ToSlash(root)
}

func TestGetLatestVersionResolvesLatest(t *testing.T) {
	offlineGo(t, fakeProxy(t, "v1.2.3"))
	work := t.TempDir()
	writeFile(t, work, "go.mod", "module example.test/work\n\ngo 1.21\n")

	ver, err := GetLatestVersion("example.test/mod", work)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "v1.2.3", ver)
}

func TestGetLatestVersionFallsBackToPlainQuery(t *testing.T) {
	// The proxy serves v1.4.0 but publishes no version list, so @latest can
	// not be resolved; the module is required by go.mod, so the plain query
	// reports that version.
	proxy := fakeProxy(t, "v1.4.0")
	offlineGo(t, proxy)
	_ = os.Remove(filepath.Join(strings.TrimPrefix(proxy, "file://"), "example.test/mod/@v/list"))
	work := t.TempDir()
	writeFile(t, work, "go.mod", "module example.test/work\n\ngo 1.21\n\nrequire example.test/mod v1.4.0\n")

	if _, err := queryVersion("example.test/mod@latest", work); !testutils.Error(t, err, "@latest must fail") {
		return
	}
	ver, err := GetLatestVersion("example.test/mod", work)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "v1.4.0", ver)
}

func TestGetLatestVersionErrorCarriesStderr(t *testing.T) {
	offlineGo(t, "off")
	work := t.TempDir()
	writeFile(t, work, "go.mod", "module example.test/work\n\ngo 1.21\n")

	ver, err := GetLatestVersion("example.test/missing", work)
	if !testutils.Error(t, err) {
		return
	}
	testutils.Equal(t, "", ver)
	msg := err.Error()
	testutils.Assert(t, strings.Contains(msg, "get latest version of example.test/missing"), msg)
	testutils.Assert(t, strings.Contains(msg, "go list -m example.test/missing@latest"), msg)
	testutils.Assert(t, strings.Contains(msg, "GOPROXY list is not the empty string, but contains no entries") ||
		strings.Contains(msg, "module lookup disabled by GOPROXY=off"), "go list stderr missing: "+msg)
}

func TestQueryVersionNoVersionReported(t *testing.T) {
	// The main module has no Version in go list -m -json output.
	offlineGo(t, "off")
	work := t.TempDir()
	writeFile(t, work, "go.mod", "module example.test/work\n\ngo 1.21\n")

	ver, err := queryVersion("example.test/work", work)
	if !testutils.Error(t, err) {
		return
	}
	testutils.Equal(t, "", ver)
	testutils.Assert(t, strings.Contains(err.Error(), "no version reported"), err.Error())
}

func TestQueryVersionInvalidWorkDir(t *testing.T) {
	offlineGo(t, "off")
	_, err := queryVersion("example.test/mod@latest", filepath.Join(t.TempDir(), "missing"))
	testutils.Error(t, err)
}

func TestGoModTidy(t *testing.T) {
	offlineGo(t, "off")
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	t.Run("valid", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "go.mod", "module example.test/ok\n\ngo 1.21\n")
		testutils.NoError(t, (&Package{Dir: dir}).GoModTidy(sess))
	})
	t.Run("broken", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "go.mod", "module example.test/bad\n\nthis is not valid\n")
		err := (&Package{Dir: dir}).GoModTidy(sess)
		if !testutils.Error(t, err) {
			return
		}
		testutils.Assert(t, strings.Contains(err.Error(), "go.mod"), err.Error())
	})
}
