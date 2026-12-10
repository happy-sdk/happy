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

	"github.com/happy-sdk/happy/pkg/i18n"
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
	if err != nil {
		t.Fatalf("compile: %v", err)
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
			if !slices.Equal(got, tt.want) {
				t.Errorf("subcommands = %v, want %v", got, tt.want)
			}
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
	if err == nil || !strings.Contains(err.Error(), "subcommand") {
		t.Fatalf("err = %v, want a no-subcommand error", err)
	}
}

func TestAddonRespectsConfig(t *testing.T) {
	cnf := DefaultCommandConfig()
	cnf.Name = "loc"
	cnf.WithoutTUI = true
	cnf.WithoutGenerate = true

	mgr := addon.NewManager()
	if err := mgr.Add(Addon(cnf)); err != nil {
		t.Fatalf("add: %v", err)
	}
	cmds := mgr.Commands()
	if len(cmds) != 1 || cmds[0].Name() != "loc" {
		t.Fatalf("commands = %v, want exactly [loc]", cmds)
	}

	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = []string{"app", "loc"}
	root := command.New("app", command.Config{}).WithSubCommands(cmds...)
	cmd, _, err := command.Compile(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, sc := range cmd.SubCommands() {
		got = append(got, sc.Name)
	}
	slices.Sort(got)
	if want := []string{"list", "report", "translate"}; !slices.Equal(got, want) {
		t.Errorf("subcommands = %v, want %v", got, want)
	}
}

func TestAddonDefaultConfig(t *testing.T) {
	mgr := addon.NewManager()
	if err := mgr.Add(Addon()); err != nil {
		t.Fatalf("add: %v", err)
	}
	cmds := mgr.Commands()
	if len(cmds) != 1 || cmds[0].Name() != "l10n" {
		t.Fatalf("commands = %v, want exactly [l10n]", cmds)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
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
		if err != nil {
			t.Fatal(err)
		}
		if yaml != "" {
			if err := os.WriteFile(filepath.Join(root, ".happy.yaml"), []byte(yaml), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		prefix, err := getAppModulePrefix(sess)
		if err != nil {
			t.Fatal(err)
		}
		return sess, root, prefix
	}

	t.Run("per-lang preserves siblings and registers key", func(t *testing.T) {
		sess, root, prefix := setup(t, "")
		path := filepath.Join(root, "l10n", "et.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"other":{"keep":"me"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		key := prefix + ".help.description"
		got, err := saveTranslation(sess, language.Estonian, key, "Kirjeldus")
		if err != nil {
			t.Fatal(err)
		}
		if got != path {
			t.Errorf("path = %q, want %q", got, path)
		}
		m := readJSONFile(t, path)
		if m["other"].(map[string]any)["keep"] != "me" {
			t.Errorf("sibling key lost: %s", readFile(t, path))
		}
		if m["help"].(map[string]any)["description"] != "Kirjeldus" {
			t.Errorf("key not written: %s", readFile(t, path))
		}
		if !i18nHas(key, language.Estonian, "Kirjeldus") {
			t.Errorf("key %q not registered in i18n", key)
		}
	})

	t.Run("unified layout nests under lang and preserves other langs", func(t *testing.T) {
		sess, root, prefix := setup(t, "l10n:\n  layout: unified\n")
		path := filepath.Join(root, "l10n", "translations.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"de":{"a":"b"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		key := prefix + ".help.title"
		got, err := saveTranslation(sess, language.Estonian, key, "Pealkiri")
		if err != nil {
			t.Fatal(err)
		}
		if got != path {
			t.Errorf("path = %q, want %q", got, path)
		}
		m := readJSONFile(t, path)
		if m["de"].(map[string]any)["a"] != "b" {
			t.Errorf("other language lost: %s", readFile(t, path))
		}
		if m["et"].(map[string]any)["help"].(map[string]any)["title"] != "Pealkiri" {
			t.Errorf("key not written: %s", readFile(t, path))
		}
		if !i18nHas(key, language.Estonian, "Pealkiri") {
			t.Errorf("key %q not registered in i18n", key)
		}
	})

	t.Run("dependency key goes to dependencies.json", func(t *testing.T) {
		sess, root, _ := setup(t, "", "github.com/happy-sdk/happy/sdk/cli v1.0.0")
		path := filepath.Join(root, "l10n", "dependencies.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"keepme":"x"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		key := "com.github.happy-sdk.happy.sdk.cli.flags.version"
		got, err := saveTranslation(sess, language.Estonian, key, "Versioon")
		if err != nil {
			t.Fatal(err)
		}
		if got != path {
			t.Errorf("path = %q, want %q", got, path)
		}
		m := readJSONFile(t, path)
		if m["keepme"] != "x" {
			t.Errorf("existing key lost: %s", readFile(t, path))
		}
		// extractRootKeyFromDeps splits the full key at the go.mod dependency, then setNestedValue nests per dot.
		cur := any(m)
		for _, p := range strings.Split("com.github.happy-sdk.happy.sdk.cli.et.flags.version", ".") {
			next, ok := cur.(map[string]any)[p]
			if !ok {
				t.Fatalf("path segment %q missing: %s", p, readFile(t, path))
			}
			cur = next
		}
		if cur != "Versioon" {
			t.Errorf("value = %v, want Versioon", cur)
		}
		if !i18nHas(key, language.Estonian, "Versioon") {
			t.Errorf("key %q not registered in i18n", key)
		}
		if _, err := os.Stat(filepath.Join(root, "l10n", "et.json")); !os.IsNotExist(err) {
			t.Errorf("dependency key must not create et.json, stat err: %v", err)
		}
	})

	t.Run("four-segment dependency nests lang right after the module root", func(t *testing.T) {
		sess, root, _ := setup(t, "", "github.com/vendor/lib v1.0.0")
		key := "com.github.vendor.lib.flags.version"
		path, err := saveTranslation(sess, language.Estonian, key, "Versioon")
		if err != nil {
			t.Fatal(err)
		}
		if path != filepath.Join(root, "l10n", "dependencies.json") {
			t.Fatalf("unexpected path %q", path)
		}
		cur := any(readJSONFile(t, path))
		for _, p := range strings.Split("com.github.vendor.lib.et.flags.version", ".") {
			next, ok := cur.(map[string]any)[p]
			if !ok {
				t.Fatalf("path segment %q missing: %s", p, readFile(t, path))
			}
			cur = next
		}
		if cur != "Versioon" {
			t.Errorf("value = %v, want Versioon", cur)
		}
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

	t.Run("writes translation", func(t *testing.T) {
		key := prefix + ".cmd.hello"
		out := captureStdout(t, func() {
			if err := execL10n(t, sess, "translate", "--lang", "et", key, "Tere"); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
		path := filepath.Join(root, "l10n", "et.json")
		m := readJSONFile(t, path)
		if m["cmd"].(map[string]any)["hello"] != "Tere" {
			t.Errorf("file = %s", readFile(t, path))
		}
		if !strings.Contains(out, path) {
			t.Errorf("stdout %q should mention %s", out, path)
		}
		if !i18nHas(key, language.Estonian, "Tere") {
			t.Error("key not registered in i18n")
		}
	})

	t.Run("invalid language", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "xx-bad", prefix+".a", "v")
		if err == nil || !strings.Contains(err.Error(), "invalid language") {
			t.Fatalf("err = %v, want invalid language", err)
		}
	})

	t.Run("too many args", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "et", "a", "b", "c")
		if err == nil || !strings.Contains(err.Error(), "positional arguments") {
			t.Fatalf("err = %v, want positional arguments error", err)
		}
	})

	t.Run("key outside app prefix is rejected", func(t *testing.T) {
		err := execL10n(t, sess, "translate", "--lang", "et", "other.key", "v")
		if err == nil || !strings.Contains(err.Error(), "does not start with app module prefix") {
			t.Fatalf("err = %v", err)
		}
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
	if err != nil {
		t.Fatal(err)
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
			if err := execL10n(t, sess, "generate", "--bundle", bundle, "--out", out, "--package", "msgs"); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
		src := readFile(t, out)
		for _, w := range []string{"package msgs", "func Hello(name string) string {"} {
			if !strings.Contains(src, w) {
				t.Errorf("generated file missing %q:\n%s", w, src)
			}
		}
		if !strings.Contains(stdout, out) {
			t.Errorf("stdout %q should mention %s", stdout, out)
		}
	})

	t.Run("unknown bundle", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "x", "msgs.go")
		err := execL10n(t, sess, "generate", "--bundle", "com.example.nope", "--out", out)
		if err == nil || !strings.Contains(err.Error(), "no translation keys found") {
			t.Fatalf("err = %v, want no translation keys found", err)
		}
		if _, serr := os.Stat(out); !os.IsNotExist(serr) {
			t.Errorf("no file should be written, stat err: %v", serr)
		}
	})

	t.Run("without --out prints source", func(t *testing.T) {
		stdout := captureStdout(t, func() {
			if err := execL10n(t, sess, "generate", "--bundle", bundle); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
		if !strings.Contains(stdout, "package messages") || !strings.Contains(stdout, "func Hello(") {
			t.Errorf("stdout = %s", stdout)
		}
	})
}
