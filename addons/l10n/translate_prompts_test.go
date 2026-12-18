// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/text/language"
)

type etOnlySettings struct {
	I18n etOnlySub `key:"app.i18n"`
}

func (s etOnlySettings) Blueprint() (*settings.Blueprint, error) { return settings.New(&s) }

type etOnlySub struct {
	Supported settings.StringSlice `key:"supported" default:"et"`
}

func (s etOnlySub) Blueprint() (*settings.Blueprint, error) { return settings.New(&s) }

// promptEnv is a throwaway module with one application key and one key of a
// dependency, both missing a translation in every language but English.
type promptEnv struct {
	sess   *session.Context
	root   string
	appKey string
	depKey string
}

func newPromptEnv(t *testing.T, limitToEt bool) promptEnv {
	t.Helper()
	ensureI18nInitialized(t)
	mod := uniqueTestModule()
	dep := uniqueTestModule()
	dir := t.TempDir()
	gomod := "module " + mod + "\n\ngo 1.25\n\nrequire " + dep + " v1.0.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0644); !testutils.NoError(t, err) {
		t.FailNow()
	}
	var blueprint settings.Settings
	if limitToEt {
		blueprint = &etOnlySettings{}
	}
	sess, _, cleanup, err := session.CreateTestSession(blueprint,
		options.NewOption("app.module", mod),
		options.NewOption("app.fs.path.wd", dir),
	)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)

	prefix, err := getAppModulePrefix(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	deps, err := getDependencyIdentifiers(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var depID string
	for id, isDep := range deps {
		if isDep {
			depID = id
		}
	}
	if !testutils.Assert(t, depID != "", "no dependency identifier") {
		t.FailNow()
	}
	env := promptEnv{sess: sess, root: dir, appKey: prefix + ".greeting", depKey: depID + ".pkg.greeting"}
	for _, k := range []string{env.appKey, env.depKey} {
		if err := i18n.RegisterTranslation(language.English, k, "Hello"); !testutils.NoError(t, err) {
			t.FailNow()
		}
	}
	return env
}

// hasTranslation reports whether i18n holds any translation of key for lang.
func hasTranslation(key string, lang language.Tag) bool {
	for _, e := range i18n.GetAllTranslations() {
		if e.Key == key {
			_, ok := e.Translations[lang]
			return ok
		}
	}
	return false
}

// runInteractive runs interactiveMode with stdin and stdout wired to pipes and
// answers every prompt as it appears: values[key] for a key it names, an empty
// line (skip) for any other. Other tests register keys in the same process
// and the order of the missing entries is not fixed, so the answers cannot be
// piped in up front. Stdin is closed once interactiveMode returns.
func runInteractive(t *testing.T, sess *session.Context, includeDeps bool, values map[string]string) (string, error) {
	t.Helper()
	inR, inW, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	oldIn := os.Stdin
	os.Stdin = inR
	t.Cleanup(func() { os.Stdin = oldIn; _ = inR.Close() })

	outR, outW, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	oldOut := os.Stdout
	os.Stdout = outW
	defer func() { os.Stdout = oldOut }()

	const promptEnd = "(leave empty to skip): "
	const marker = "Enter translation for \""
	done := make(chan string)
	go func() {
		var all strings.Builder
		pending := ""
		buf := make([]byte, 4096)
		for {
			n, rerr := outR.Read(buf)
			all.Write(buf[:n])
			pending += string(buf[:n])
			for strings.Contains(pending, promptEnd) {
				i := strings.Index(pending, promptEnd)
				head := pending[:i]
				pending = pending[i+len(promptEnd):]
				var key string
				if m := strings.LastIndex(head, marker); m >= 0 {
					rest := head[m+len(marker):]
					key = rest[:strings.Index(rest, "\"")]
				}
				_, _ = io.WriteString(inW, values[key]+"\n")
			}
			if rerr != nil {
				done <- all.String()
				return
			}
		}
	}()

	runErr := interactiveMode(sess, includeDeps)
	_ = inW.Close()
	_ = outW.Close()
	return <-done, runErr
}

func (e promptEnv) etFile() string { return filepath.Join(e.root, "l10n", "et.json") }

func TestInteractiveMode(t *testing.T) {
	run := func(t *testing.T, env promptEnv, includeDeps bool, values map[string]string) (string, error) {
		t.Helper()
		return runInteractive(t, env.sess, includeDeps, values)
	}

	t.Run("empty line skips and writes nothing", func(t *testing.T) {
		env := newPromptEnv(t, true)
		out, err := run(t, env, false, nil)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Key: "+`"`+env.appKey+`"`)
		testutils.ContainsString(t, out, "Interactive translation session completed.")
		testutils.Assert(t, !strings.Contains(out, "Translation saved"), "nothing should be saved:\n%s", out)
		_, serr := os.Stat(filepath.Join(env.root, "l10n"))
		testutils.Assert(t, os.IsNotExist(serr), "l10n dir must not exist, stat err: %v", serr)
		testutils.Assert(t, !hasTranslation(env.appKey, language.Estonian), "skipped key must stay untranslated")
	})

	t.Run("value is saved to the language file and registered", func(t *testing.T) {
		env := newPromptEnv(t, true)
		out, err := run(t, env, false, map[string]string{env.appKey: "Tere"})
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Translation saved to "+env.etFile())
		got := readJSONFile(t, env.etFile())
		testutils.Equal(t, "Tere", got["greeting"], "et.json greeting")
		testutils.Assert(t, i18nHas(env.appKey, language.Estonian, "Tere"), "translation not registered with i18n")
		_, serr := os.Stat(filepath.Join(env.root, "l10n", "dependencies.json"))
		testutils.Assert(t, os.IsNotExist(serr), "dependencies.json must not be written")
	})

	t.Run("dependency keys are excluded by default", func(t *testing.T) {
		env := newPromptEnv(t, true)
		out, err := run(t, env, false, map[string]string{env.appKey: "Tere"})
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, !strings.Contains(out, env.depKey), "dependency key prompted without --with-deps:\n%s", out)
		testutils.Assert(t, !hasTranslation(env.depKey, language.Estonian), "dependency key must stay untranslated")
	})

	t.Run("with deps includes dependency keys", func(t *testing.T) {
		env := newPromptEnv(t, true)
		out, err := run(t, env, true, map[string]string{env.appKey: "Tere", env.depKey: "Tere dep"})
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, env.depKey)
		depFile := filepath.Join(env.root, "l10n", "dependencies.json")
		testutils.ContainsString(t, out, "Translation saved to "+depFile)
		testutils.Equal(t, "Tere", readJSONFile(t, env.etFile())["greeting"], "et.json greeting")
		testutils.Assert(t, strings.Contains(readFile(t, depFile), "Tere dep"), "dependencies.json lacks the value")
		testutils.Assert(t, i18nHas(env.depKey, language.Estonian, "Tere dep"), "dependency translation not registered")
	})

	t.Run("app.i18n.supported limits the languages", func(t *testing.T) {
		env := newPromptEnv(t, true)
		out, err := run(t, env, false, nil)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Missing translations for et ")
		testutils.Assert(t, !strings.Contains(out, "Missing translations for de "), "unsupported language prompted:\n%s", out)
	})

	t.Run("without app.i18n.supported every language but the fallback is prompted", func(t *testing.T) {
		env := newPromptEnv(t, false)
		out, err := run(t, env, false, nil)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Missing translations for et ")
		testutils.ContainsString(t, out, "Missing translations for de ")
		testutils.Assert(t, !strings.Contains(out, "Missing translations for en "), "fallback language prompted:\n%s", out)
	})

	t.Run("stdin at EOF ends without error", func(t *testing.T) {
		env := newPromptEnv(t, true)
		setStdin(t, "")
		var err error
		out := captureStdout(t, func() { err = interactiveMode(env.sess, false) })
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, env.appKey)
		testutils.Equal(t, 1, strings.Count(out, "Interactive translation session completed."), "completion message count")
		testutils.Assert(t, !strings.Contains(out, "Translation saved"), "nothing should be saved:\n%s", out)
	})

	t.Run("updateTranslation error is returned", func(t *testing.T) {
		env := newPromptEnv(t, true)
		// "greeting" is already a group in et.json, so it cannot become a leaf.
		if err := os.MkdirAll(filepath.Dir(env.etFile()), 0755); !testutils.NoError(t, err) {
			return
		}
		if err := os.WriteFile(env.etFile(), []byte(`{"greeting":{"inner":"x"}}`), 0644); !testutils.NoError(t, err) {
			return
		}
		_, err := run(t, env, false, map[string]string{env.appKey: "Tere"})
		if !testutils.Error(t, err, "conflict must be returned") {
			return
		}
		testutils.ContainsString(t, err.Error(), "already holds nested keys")
		testutils.Equal(t, `{"greeting":{"inner":"x"}}`, readFile(t, env.etFile()), "et.json must be untouched")
	})
}

func TestTranslateSpecificKeyForLang(t *testing.T) {
	run := func(env promptEnv, key string) (string, error) {
		var err error
		out := captureStdout(t, func() { err = translateSpecificKeyForLang(env.sess, language.Estonian, key) })
		return out, err
	}

	t.Run("unknown key errors", func(t *testing.T) {
		env := newPromptEnv(t, true)
		setStdin(t, "x\n")
		_, err := run(env, env.appKey+".nope")
		if testutils.Error(t, err) {
			testutils.ContainsString(t, err.Error(), "not found")
		}
	})

	t.Run("already translated does not prompt", func(t *testing.T) {
		env := newPromptEnv(t, true)
		if err := i18n.RegisterTranslation(language.Estonian, env.appKey, "Tere"); !testutils.NoError(t, err) {
			return
		}
		setStdin(t, "other\n")
		out, err := run(env, env.appKey)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "already has translation for et")
		testutils.Assert(t, !strings.Contains(out, "Enter translation"), "must not prompt:\n%s", out)
		_, serr := os.Stat(filepath.Join(env.root, "l10n"))
		testutils.Assert(t, os.IsNotExist(serr), "nothing may be written, stat err: %v", serr)
	})

	t.Run("empty line skips", func(t *testing.T) {
		env := newPromptEnv(t, true)
		setStdin(t, "\n")
		out, err := run(env, env.appKey)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Enter translation for")
		testutils.Assert(t, !strings.Contains(out, "Translation saved"), "nothing should be saved:\n%s", out)
		_, serr := os.Stat(filepath.Join(env.root, "l10n"))
		testutils.Assert(t, os.IsNotExist(serr), "nothing may be written, stat err: %v", serr)
	})

	t.Run("value is saved and registered", func(t *testing.T) {
		env := newPromptEnv(t, true)
		setStdin(t, "Tere\n")
		out, err := run(env, env.appKey)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Translation saved to "+env.etFile())
		testutils.Equal(t, "Tere", readJSONFile(t, env.etFile())["greeting"], "et.json greeting")
		testutils.Assert(t, i18nHas(env.appKey, language.Estonian, "Tere"), "translation not registered")
	})

	t.Run("EOF behaves as skip", func(t *testing.T) {
		env := newPromptEnv(t, true)
		setStdin(t, "")
		_, err := run(env, env.appKey)
		if !testutils.NoError(t, err) {
			return
		}
		_, serr := os.Stat(filepath.Join(env.root, "l10n"))
		testutils.Assert(t, os.IsNotExist(serr), "nothing may be written, stat err: %v", serr)
	})

	t.Run("updateTranslation error is returned", func(t *testing.T) {
		env := newPromptEnv(t, true)
		if err := os.MkdirAll(filepath.Dir(env.etFile()), 0755); !testutils.NoError(t, err) {
			return
		}
		if err := os.WriteFile(env.etFile(), []byte(`{"greeting":{"inner":"x"}}`), 0644); !testutils.NoError(t, err) {
			return
		}
		setStdin(t, "Tere\n")
		_, err := run(env, env.appKey)
		if testutils.Error(t, err) {
			testutils.ContainsString(t, err.Error(), "already holds nested keys")
		}
		testutils.Assert(t, !hasTranslation(env.appKey, language.Estonian), "failed save must not register")
	})
}

func TestTranslateLangFlagWithoutKey(t *testing.T) {
	t.Run("only the requested language is prompted", func(t *testing.T) {
		env := newPromptEnv(t, false)
		setStdin(t, "")
		var err error
		out := captureStdout(t, func() { err = execL10n(t, env.sess, "translate", "--lang", "et") })
		if !testutils.NoError(t, err) {
			return
		}
		testutils.ContainsString(t, out, "Missing translations for et ")
		testutils.Assert(t, !strings.Contains(out, "Missing translations for de "), "other language prompted:\n%s", out)
	})

	t.Run("invalid language", func(t *testing.T) {
		env := newPromptEnv(t, false)
		setStdin(t, "")
		var err error
		out := captureStdout(t, func() { err = execL10n(t, env.sess, "translate", "--lang", "zz-notalang!") })
		if !testutils.Error(t, err, "want invalid language") {
			return
		}
		testutils.ContainsString(t, err.Error(), "invalid language")
		testutils.Assert(t, !strings.Contains(out, "Missing translations"), "prompted despite invalid language:\n%s", out)
	})

	t.Run("language outside app.i18n.supported", func(t *testing.T) {
		env := newPromptEnv(t, true)
		setStdin(t, "")
		var err error
		out := captureStdout(t, func() { err = execL10n(t, env.sess, "translate", "--lang", "de") })
		if !testutils.Error(t, err, "want unsupported language") {
			return
		}
		testutils.ContainsString(t, err.Error(), "is not supported by this application")
		testutils.Assert(t, !strings.Contains(out, "Missing translations"), "prompted despite unsupported language:\n%s", out)
	})
}
