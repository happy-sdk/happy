// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/text/language"
)

// newTestSessionInModule creates a test session whose app.module and
// app.fs.path.wd point at a temp directory containing a real go.mod with
// the given module path and require lines.
func newTestSessionInModule(t *testing.T, modulePath string, requireLines ...string) (*session.Context, func()) {
	t.Helper()

	dir := t.TempDir()
	gomod := "module " + modulePath + "\n\ngo 1.25\n"
	if len(requireLines) > 0 {
		gomod += "\nrequire (\n"
		for _, r := range requireLines {
			gomod += "\t" + r + "\n"
		}
		gomod += ")\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0644); !testutils.NoError(t, err, "failed to write go.mod") {
		t.FailNow()
	}

	sess, _, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.module", modulePath),
		options.NewOption("app.fs.path.wd", dir),
	)
	if !testutils.NoError(t, err, "failed to create test session") {
		t.FailNow()
	}
	return sess, cleanup
}

func TestFindModuleRoot(t *testing.T) {
	t.Run("module at working directory", func(t *testing.T) {
		sess, cleanup := newTestSessionInModule(t, "github.com/example/test")
		defer cleanup()

		root, err := findModuleRoot(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		wd := sess.Opts().Get("app.fs.path.wd").String()
		if !testutils.Assert(t, root == wd, "root = %q, want %q", root, wd) {
			return
		}
	})

	t.Run("app.module is a subdirectory of the module", func(t *testing.T) {
		sess, cleanup := newTestSessionInModule(t, "github.com/example/test")
		defer cleanup()

		// Override app.module to a subpackage of the same module; the go.mod
		// found at the working directory should still match via the
		// "subdirectory of module path" rule.
		if err := sess.Opts().Set("app.module", "github.com/example/test/cmd/sub"); !testutils.NoError(t, err, "failed to override app.module") {
			t.FailNow()
		}
		root, err := findModuleRoot(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		if !testutils.Assert(t, root != "", "expected a non-empty module root") {
			return
		}
	})

	t.Run("no app.module set", func(t *testing.T) {
		sess, _, cleanup, err := session.CreateTestSession(nil)
		if !testutils.NoError(t, err, "failed to create test session") {
			t.FailNow()
		}
		defer cleanup()

		_, err = findModuleRoot(sess)
		if !testutils.NotNil(t, err, "expected an error when app.module is not set") {
			return
		}
	})

	t.Run("no go.mod found", func(t *testing.T) {
		dir := t.TempDir()
		sess, _, cleanup, err := session.CreateTestSession(nil,
			options.NewOption("app.module", "github.com/example/test"),
			options.NewOption("app.fs.path.wd", dir),
		)
		if !testutils.NoError(t, err, "failed to create test session") {
			t.FailNow()
		}
		defer cleanup()

		_, err = findModuleRoot(sess)
		if !testutils.NotNil(t, err, "expected an error when no go.mod is found") {
			return
		}
	})
}

func TestGetAppModulePrefix(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/banctl")
	defer cleanup()

	prefix, err := getAppModulePrefix(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	want := "com.github.happy-sdk.banctl"
	if !testutils.Equal(t, want, prefix, "getAppModulePrefix() = %q, want %q", prefix, want) {
		return
	}
}

func TestGetDependencyIdentifiers(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/banctl",
		"github.com/some/dependency v1.0.0",
		"github.com/another/dep v1.0.0",
	)
	defer cleanup()

	deps, err := getDependencyIdentifiers(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Equal(t, 2, len(deps), "expected 2 dependencies, got %d: %v", len(deps), deps) {
		t.FailNow()
	}
	if !testutils.Assert(t, deps["com.github.some.dependency"], "expected dependency identifier for github.com/some/dependency, got %v", deps) {
		return
	}
}

func TestGetDependencyIdentifiersExcludesOwnModule(t *testing.T) {
	// A module that (unusually) requires itself should not list itself as
	// a dependency.
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/banctl",
		"github.com/happy-sdk/banctl v1.0.0",
		"github.com/real/dependency v1.0.0",
	)
	defer cleanup()

	deps, err := getDependencyIdentifiers(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, !deps["com.github.happy-sdk.banctl"], "expected the module's own identifier to be excluded from dependencies") {
		return
	}
	if !testutils.Assert(t, deps["com.github.real.dependency"], "expected real dependency to be present, got %v", deps) {
		return
	}
}

func TestIsDependencyKey(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/banctl",
		"github.com/some/dependency v1.0.0",
	)
	defer cleanup()

	isDep, err := isDependencyKey(sess, "com.github.some.dependency.feature.key")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, isDep, "expected key to be identified as a dependency key") {
		return
	}

	isDep, err = isDependencyKey(sess, "com.github.happy-sdk.banctl.own.key")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, !isDep, "expected own-module key to not be identified as a dependency key") {
		return
	}
}

func TestGetAppSupportedLanguages(t *testing.T) {
	t.Run("not set", func(t *testing.T) {
		sess, _, cleanup, err := session.CreateTestSession(nil)
		if !testutils.NoError(t, err, "failed to create test session") {
			t.FailNow()
		}
		defer cleanup()

		got := getAppSupportedLanguages(sess)
		if !testutils.Nil(t, got, "expected nil when not set, got %v", got) {
			return
		}
	})

	t.Run("configured via settings", func(t *testing.T) {
		sess, _, cleanup, err := session.CreateTestSession(&appI18nSettings{})
		if !testutils.NoError(t, err, "failed to create test session") {
			t.FailNow()
		}
		defer cleanup()

		got := getAppSupportedLanguages(sess)
		want := []language.Tag{language.English, language.French, language.German}
		if !testutils.Assert(t, len(got) == len(want), "got %v, want %v", got, want) {
			t.FailNow()
		}
		for i := range want {
			if !testutils.Assert(t, got[i] == want[i], "got[%d] = %v, want %v", i, got[i], want[i]) {
				return
			}
		}
	})
}

// appI18nSettings mirrors the real app.i18n.supported nesting (see the root
// happy.Settings.I18n field) with the minimum needed for
// getAppSupportedLanguages, without requiring the full happy.Settings
// schema (which has unrelated mandatory fields like app.slug).
type appI18nSettings struct {
	I18n appI18nSubSettings `key:"app.i18n"`
}

func (s appI18nSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(&s)
}

type appI18nSubSettings struct {
	Supported settings.StringSlice `key:"supported" default:"en\x1ffr\x1fde"`
}

func (s appI18nSubSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(&s)
}
