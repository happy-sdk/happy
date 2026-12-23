// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/text/language"
)

// execL10n drives `app l10n <sub> <args...>` through command.Compile and
// ExecDo, as the real CLI does.
func execL10n(t *testing.T, sess *session.Context, sub string, args ...string) error {
	t.Helper()
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = append([]string{"app", "l10n", sub}, args...)

	root := command.New("app", command.Config{}).
		WithSubCommands(Command(DefaultCommandConfig()))
	cmd, _, err := command.Compile(root)
	if err != nil {
		return err
	}
	_, err = cmd.ExecDo(sess)
	return err
}

// subcommandNames compiles root with the given config and returns the names
// of l10n's subcommands.
func subcommandNames(t *testing.T, cmds []*command.Command) []string {
	t.Helper()
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = []string{"app", "l10n"}

	root := command.New("app", command.Config{}).WithSubCommands(cmds...)
	cmd, _, err := command.Compile(root)
	if !testutils.NoError(t, err, "compile") {
		t.FailNow()
	}
	var names []string
	for _, sc := range cmd.SubCommands() {
		names = append(names, sc.Name)
	}
	slices.Sort(names)
	return names
}

func TestCommandRespectsWithoutFlags(t *testing.T) {
	all := []string{"generate", "list", "report", "translate", "tui"}
	tests := []struct {
		name   string
		modify func(*CommandConfig)
		want   []string
	}{
		{"defaults", func(*CommandConfig) {}, all},
		{"without report", func(c *CommandConfig) { c.WithoutReport = true }, []string{"generate", "list", "translate", "tui"}},
		{"without list", func(c *CommandConfig) { c.WithoutList = true }, []string{"generate", "report", "translate", "tui"}},
		{"without translate", func(c *CommandConfig) { c.WithoutTranslate = true }, []string{"generate", "list", "report", "tui"}},
		{"without generate", func(c *CommandConfig) { c.WithoutGenerate = true }, []string{"list", "report", "translate", "tui"}},
		{"without tui", func(c *CommandConfig) { c.WithoutTUI = true }, []string{"generate", "list", "report", "translate"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cnf := DefaultCommandConfig()
			tt.modify(&cnf)
			got := subcommandNames(t, []*command.Command{Command(cnf)})
			testutils.Assert(t, slices.Equal(got, tt.want), "subcommands = %v, want %v", got, tt.want)
		})
	}
}

func TestCommandWithoutAllSubcommandsFailsCompile(t *testing.T) {
	cnf := DefaultCommandConfig()
	cnf.WithoutReport, cnf.WithoutList, cnf.WithoutTranslate, cnf.WithoutGenerate, cnf.WithoutTUI = true, true, true, true, true
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = []string{"app", "l10n"}
	root := command.New("app", command.Config{}).WithSubCommands(Command(cnf))
	_, _, err := command.Compile(root)
	if !testutils.Error(t, err, "want a no-subcommand error") {
		return
	}
	testutils.ContainsString(t, err.Error(), "subcommand", "want a no-subcommand error, got %v", err)
}

func TestAddonRespectsConfig(t *testing.T) {
	cnf := DefaultCommandConfig()
	cnf.Name = "loc"
	cnf.WithoutTUI = true
	cnf.WithoutGenerate = true

	mgr := addon.NewManager()
	if err := mgr.Add(Addon(cnf)); !testutils.NoError(t, err, "add") {
		return
	}
	cmds := mgr.Commands()
	if !testutils.Assert(t, len(cmds) == 1 && cmds[0].Name() == "loc", "commands = %v, want exactly [loc]", cmds) {
		return
	}

	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = []string{"app", "loc"}
	root := command.New("app", command.Config{}).WithSubCommands(cmds...)
	cmd, _, err := command.Compile(root)
	if !testutils.NoError(t, err) {
		return
	}
	var got []string
	for _, sc := range cmd.SubCommands() {
		got = append(got, sc.Name)
	}
	slices.Sort(got)
	want := []string{"list", "report", "translate"}
	testutils.Assert(t, slices.Equal(got, want), "subcommands = %v, want %v", got, want)
}

func TestAddonDefaultConfig(t *testing.T) {
	mgr := addon.NewManager()
	if err := mgr.Add(Addon()); !testutils.NoError(t, err, "add") {
		return
	}
	cmds := mgr.Commands()
	testutils.Assert(t, len(cmds) == 1 && cmds[0].Name() == "l10n", "commands = %v, want exactly [l10n]", cmds)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return string(b)
}

func TestSaveTranslationLayouts(t *testing.T) {
	setup := func(t *testing.T, yaml string, req ...string) (*session.Context, string, string) {
		t.Helper()
		ensureI18nInitialized(t)
		sess, cleanup := newTestSessionInModule(t, "github.com/acme/app", req...)
		t.Cleanup(cleanup)
		root, err := findModuleRoot(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		if yaml != "" {
			if err := os.WriteFile(filepath.Join(root, ".happy.yaml"), []byte(yaml), 0o644); !testutils.NoError(t, err) {
				t.FailNow()
			}
		}
		prefix, err := getAppModulePrefix(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return sess, root, prefix
	}

	t.Run("per-lang preserves siblings and registers key", func(t *testing.T) {
		sess, root, prefix := setup(t, "")
		path := filepath.Join(root, "l10n", "et.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); !testutils.NoError(t, err) {
			return
		}
		if err := os.WriteFile(path, []byte(`{"other":{"keep":"me"}}`), 0o644); !testutils.NoError(t, err) {
			return
		}
		key := prefix + ".help.description"
		got, err := saveTranslation(sess, language.Estonian, key, "Kirjeldus")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, path, got, "path")
		m := readJSONFile(t, path)
		testutils.Equal[any](t, "me", m["other"].(map[string]any)["keep"], "sibling key lost: %s", readFile(t, path))
		testutils.Equal[any](t, "Kirjeldus", m["help"].(map[string]any)["description"], "key not written: %s", readFile(t, path))
		testutils.Assert(t, i18nHas(key, language.Estonian, "Kirjeldus"), "key %q not registered in i18n", key)
	})

	t.Run("unified layout nests under lang and preserves other langs", func(t *testing.T) {
		sess, root, prefix := setup(t, "l10n:\n  layout: unified\n")
		path := filepath.Join(root, "l10n", "translations.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); !testutils.NoError(t, err) {
			return
		}
		if err := os.WriteFile(path, []byte(`{"de":{"a":"b"}}`), 0o644); !testutils.NoError(t, err) {
			return
		}
		key := prefix + ".help.title"
		got, err := saveTranslation(sess, language.Estonian, key, "Pealkiri")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, path, got, "path")
		m := readJSONFile(t, path)
		testutils.Equal[any](t, "b", m["de"].(map[string]any)["a"], "other language lost: %s", readFile(t, path))
		testutils.Equal[any](t, "Pealkiri", m["et"].(map[string]any)["help"].(map[string]any)["title"], "key not written: %s", readFile(t, path))
		testutils.Assert(t, i18nHas(key, language.Estonian, "Pealkiri"), "key %q not registered in i18n", key)
	})

	t.Run("dependency key goes to dependencies.json", func(t *testing.T) {
		sess, root, _ := setup(t, "", "github.com/happy-sdk/happy/sdk/cli v1.0.0")
		path := filepath.Join(root, "l10n", "dependencies.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); !testutils.NoError(t, err) {
			return
		}
		if err := os.WriteFile(path, []byte(`{"keepme":"x"}`), 0o644); !testutils.NoError(t, err) {
			return
		}
		key := "com.github.happy-sdk.happy.sdk.cli.flags.version"
		got, err := saveTranslation(sess, language.Estonian, key, "Versioon")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, path, got, "path")
		m := readJSONFile(t, path)
		testutils.Equal[any](t, "x", m["keepme"], "existing key lost: %s", readFile(t, path))
		// extractRootKeyFromDeps splits the full key at the go.mod dependency, then setNestedValue nests per dot.
		cur := any(m)
		for _, p := range strings.Split("com.github.happy-sdk.happy.sdk.cli.et.flags.version", ".") {
			next, ok := cur.(map[string]any)[p]
			if !testutils.Assert(t, ok, "path segment %q missing: %s", p, readFile(t, path)) {
				return
			}
			cur = next
		}
		testutils.Equal(t, "Versioon", cur, "value")
		testutils.Assert(t, i18nHas(key, language.Estonian, "Versioon"), "key %q not registered in i18n", key)
		_, serr := os.Stat(filepath.Join(root, "l10n", "et.json"))
		testutils.Assert(t, os.IsNotExist(serr), "dependency key must not create et.json, stat err: %v", serr)
	})

	t.Run("four-segment dependency nests lang right after the module root", func(t *testing.T) {
		sess, root, _ := setup(t, "", "github.com/vendor/lib v1.0.0")
		key := "com.github.vendor.lib.flags.version"
		path, err := saveTranslation(sess, language.Estonian, key, "Versioon")
		if !testutils.NoError(t, err) {
			return
		}
		if !testutils.Equal(t, filepath.Join(root, "l10n", "dependencies.json"), path, "unexpected path") {
			return
		}
		cur := any(readJSONFile(t, path))
		for _, p := range strings.Split("com.github.vendor.lib.et.flags.version", ".") {
			next, ok := cur.(map[string]any)[p]
			if !testutils.Assert(t, ok, "path segment %q missing: %s", p, readFile(t, path)) {
				return
			}
			cur = next
		}
		testutils.Equal(t, "Versioon", cur, "value")
	})
}

func i18nHas(key string, lang language.Tag, want string) bool {
	for _, e := range i18n.GetAllTranslations() {
		if e.Key == key {
			return e.Translations[lang] == want
		}
	}
	return false
}

func TestTranslateNonInteractive(t *testing.T) {
	ensureI18nInitialized(t)
	sess, cleanup := newTestSessionInModule(t, "github.com/acme/app")
	t.Cleanup(cleanup)
	root, _ := findModuleRoot(sess)
	prefix, _ := getAppModulePrefix(sess)
	for _, k := range []string{prefix + ".cmd.hello", "other.key"} {
		if err := i18n.RegisterTranslation(language.English, k, "source"); !testutils.NoError(t, err) {
			return
		}
	}

	t.Run("writes translation", func(t *testing.T) {
		key := prefix + ".cmd.hello"
		out := captureStdout(t, func() {
			if err := execL10n(t, sess, "translate", "--lang", "et", key, "Tere"); !testutils.NoError(t, err, "unexpected error") {
				t.FailNow()
			}
		})
		path := filepath.Join(root, "l10n", "et.json")
		m := readJSONFile(t, path)
		testutils.Equal[any](t, "Tere", m["cmd"].(map[string]any)["hello"], "file = %s", readFile(t, path))
		testutils.ContainsString(t, out, path, "stdout %q should mention %s", out, path)
		testutils.Assert(t, i18nHas(key, language.Estonian, "Tere"), "key not registered in i18n")
	})

	t.Run("invalid language", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "xx-bad", prefix+".a", "v")
		if !testutils.Error(t, err, "want invalid language") {
			return
		}
		testutils.ContainsString(t, err.Error(), "invalid language", "want invalid language, got %v", err)
	})

	t.Run("too many args", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "et", "a", "b", "c")
		if !testutils.Error(t, err, "want positional arguments error") {
			return
		}
		testutils.ContainsString(t, err.Error(), "positional arguments", "want positional arguments error, got %v", err)
	})

	t.Run("two args without lang", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "a", "b")
		if !testutils.Error(t, err, "want --lang error") {
			return
		}
		testutils.ContainsString(t, err.Error(), "--lang", "got %v", err)
	})

	t.Run("key outside app prefix is rejected", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "et", "other.key", "v")
		if !testutils.Error(t, err) {
			return
		}
		testutils.ContainsString(t, err.Error(), "does not start with app module prefix", "got %v", err)
	})
}

func registerGenBundle(t *testing.T, bundle string) {
	t.Helper()
	i18n.Initialize(language.English)
	err := i18n.RegisterTranslations(language.Und, map[string]any{
		"version": float64(2),
		"bundle":  bundle,
		"source":  "en",
		"locales": map[string]any{
			"en": map[string]any{"keys": map[string]any{
				"hello": map[string]any{"$message": map[string]any{"msg": "hi {name:s}"}},
			}},
		},
	})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
}

func TestGenerateCommand(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/acme/app")
	t.Cleanup(cleanup)
	bundle := "com.github.example.gencmd"
	registerGenBundle(t, bundle)

	t.Run("--out writes file and creates parent dirs", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "a", "b", "msgs.go")
		stdout := captureStdout(t, func() {
			if err := execL10n(t, sess, "generate", "--bundle", bundle, "--out", out, "--package", "msgs"); !testutils.NoError(t, err, "unexpected error") {
				t.FailNow()
			}
		})
		src := readFile(t, out)
		for _, w := range []string{"package msgs", "func Hello(name string) string {"} {
			testutils.ContainsString(t, src, w, "generated file missing %q:\n%s", w, src)
		}
		testutils.ContainsString(t, stdout, out, "stdout %q should mention %s", stdout, out)
	})

	t.Run("unknown bundle", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "x", "msgs.go")
		err := execL10n(t, sess, "generate", "--bundle", "com.example.nope", "--out", out)
		if !testutils.Error(t, err, "want no translation keys found") {
			return
		}
		if !testutils.ContainsString(t, err.Error(), "no translation keys found", "want no translation keys found, got %v", err) {
			return
		}
		_, serr := os.Stat(out)
		testutils.Assert(t, os.IsNotExist(serr), "no file should be written, stat err: %v", serr)
	})

	t.Run("without --out prints source", func(t *testing.T) {
		stdout := captureStdout(t, func() {
			if err := execL10n(t, sess, "generate", "--bundle", bundle); !testutils.NoError(t, err, "unexpected error") {
				t.FailNow()
			}
		})
		testutils.Assert(t, strings.Contains(stdout, "package messages") && strings.Contains(stdout, "func Hello("), "stdout = %s", stdout)
	})
}

type etDeSettings struct {
	I18n etDeSub `key:"app.i18n"`
}

func (s etDeSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(&s) }

type etDeSub struct {
	Supported settings.StringSlice `key:"supported" default:"et\x1fde"`
}

func (s etDeSub) Blueprint() (*settings.Blueprint, error) { return settings.New(&s) }

func TestTranslateUnsupportedLanguage(t *testing.T) {
	ensureI18nInitialized(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/acme/langapp\n\ngo 1.25\n"), 0644); !testutils.NoError(t, err) {
		t.FailNow()
	}
	sess, _, cleanup, err := session.CreateTestSession(&etDeSettings{},
		options.NewOption("app.module", "github.com/acme/langapp"),
		options.NewOption("app.fs.path.wd", dir),
	)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)
	prefix, err := getAppModulePrefix(sess)
	if !testutils.NoError(t, err) {
		return
	}
	key := prefix + ".cmd.hello"
	if err := i18n.RegisterTranslation(language.English, key, "source"); !testutils.NoError(t, err) {
		return
	}

	t.Run("two args", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "fr", key, "Salut")
		if !testutils.Error(t, err, "want unsupported error") {
			return
		}
		testutils.ContainsString(t, err.Error(), "not supported", "got %v", err)
		_, serr := os.Stat(filepath.Join(dir, "l10n", "fr.json"))
		testutils.Assert(t, os.IsNotExist(serr), "fr.json must not be written")
		testutils.Assert(t, !i18nHas(key, language.French, "Salut"), "key must not be registered")
	})

	t.Run("one key", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "fr", key)
		if !testutils.Error(t, err, "want unsupported error") {
			return
		}
		testutils.ContainsString(t, err.Error(), "not supported", "got %v", err)
	})

	t.Run("supported language works", func(t *testing.T) {
		captureStdout(t, func() {
			if err := execL10n(t, sess, "translate", "--lang", "et", key, "Tere"); !testutils.NoError(t, err) {
				t.FailNow()
			}
		})
		testutils.Assert(t, i18nHas(key, language.Estonian, "Tere"), "key not registered")
		_, serr := os.Stat(filepath.Join(dir, "l10n", "et.json"))
		testutils.NoError(t, serr, "et.json should exist")
	})
}
