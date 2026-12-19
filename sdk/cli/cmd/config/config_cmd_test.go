// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/cli/cmd/config"
	"github.com/happy-sdk/happy/sdk/session"
)

// presets stores values in the loaded profile before the command runs, the way
// a previously saved preference file would.
func presets(kv ...string) hooks {
	return hooks{pre: func(sess *session.Context) error {
		for i := 0; i+1 < len(kv); i += 2 {
			if err := sess.Settings().Set(kv[i], kv[i+1]); err != nil {
				return err
			}
		}
		return nil
	}}
}

func assertContains(t *testing.T, s, sub string) bool {
	t.Helper()
	return testutils.Assert(t, strings.Contains(s, sub), "%q not found in:\n%s", sub, s)
}

func assertNotContains(t *testing.T, s, sub string) bool {
	t.Helper()
	return testutils.Assert(t, !strings.Contains(s, sub), "%q unexpectedly found in:\n%s", sub, s)
}

// row finds the table line of key in out.
func row(out, key string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "│ "+key+" ") {
			return line
		}
	}
	return ""
}

// failed asserts the run failed with a logged error containing msg and
// saved nothing.
func failed(t *testing.T, res result, msg string) {
	t.Helper()
	testutils.Equal(t, 1, res.code)
	assertContains(t, res.log, `"level":"error"`)
	assertContains(t, res.log, msg)
	testutils.Assert(t, !res.saved, "preferences must not be saved")
}

func saved(t *testing.T, res result) bool {
	t.Helper()
	if !testutils.Equal(t, 0, res.code, res.log) {
		return false
	}
	if !testutils.Assert(t, res.saved, "preferences were not saved:\n%s", res.log) {
		return false
	}
	return testutils.NoError(t, res.prefsErr)
}

func TestLsProfileSettings(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), presets("cfg.name", "bob"), "config", "ls")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "Configuration of T")

	name := row(res.out, "cfg.name")
	assertContains(t, name, "string")
	assertContains(t, name, "mutable")
	assertContains(t, name, "true")  // is set
	assertContains(t, name, "bob")   // value
	assertContains(t, name, "alice") // the default is shown once the value differs

	count := row(res.out, "cfg.count")
	assertContains(t, count, "int")
	assertNotContains(t, count, "true")

	assertContains(t, row(res.out, "cfg.once"), "once")

	// application options and non persistent settings only with --all
	assertNotContains(t, res.out, "app.fs.path.home")
	assertNotContains(t, res.out, "cfg.locked")
	assertNotContains(t, res.out, "Application Config")
}

func TestLsAll(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "ls", "--all")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "Application Config")
	assertContains(t, res.out, "Settings for current PROFILE")
	assertContains(t, row(res.out, "app.slug"), "cfg-test")
	assertContains(t, row(res.out, "cfg.locked"), "locked")
	assertContains(t, res.out, "cfg.name")
}

func TestLsSecretsAreMasked(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.Secrets = []string{"cfg.pass", "app.slug"}
	res := newEnv(t).run(cnf, presets("cfg.token", "tok-real", "cfg.pass", "pass-real"), "config", "ls", "--all")
	testutils.Equal(t, 0, res.code)

	// secret by schema tag, by Secrets list, and an application option
	for _, key := range []string{"cfg.token", "cfg.pass", "app.slug"} {
		line := row(res.out, key)
		if !testutils.Assert(t, line != "", "no row for %s", key) {
			continue
		}
		assertContains(t, line, "redacted")
	}
	assertNotContains(t, res.out, "tok-real")
	assertNotContains(t, res.out, "pass-real")
	assertNotContains(t, res.out, "tok-default")
	assertNotContains(t, res.out, "pass-default")
	assertNotContains(t, row(res.out, "app.slug"), "cfg-test")
}

func TestLsHiddenAndDisabledKeys(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.HideKeys = []string{"cfg.hidden"}
	cnf.DisableKeys = []string{"cfg.off"}
	env := newEnv(t)

	res := env.run(cnf, hooks{}, "config", "ls")
	testutils.Equal(t, 0, res.code)
	assertNotContains(t, res.out, "cfg.hidden")
	assertNotContains(t, res.out, "cfg.off")
	assertContains(t, res.out, "cfg.name")

	// describe lists hidden keys again, a disabled one stays out
	res = env.run(cnf, hooks{}, "config", "ls", "--describe")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "cfg.hidden")
	assertNotContains(t, res.out, "cfg.off")
}

func TestLsDescribe(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "ls", "-d")
	testutils.Equal(t, 0, res.code)
	assertContains(t, row(res.out, "cfg.name"), "a name")
	assertContains(t, row(res.out, "cfg.count"), "a count")
	// no value columns in describe mode
	assertNotContains(t, res.out, "MUTABILITY")
	assertNotContains(t, res.out, "app.fs.path.home")

	res = newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "ls", "-d", "-a")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "app.slug")
}

func TestLsPrefix(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "ls", "-a", "-p", "cfg.c")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "cfg.count")
	assertNotContains(t, res.out, "cfg.name")
	assertNotContains(t, res.out, "app.slug")
}

func TestLsSliceExpandsValues(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), presets("cfg.list", "x\x1fy"), "config", "ls")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "cfg.list[]")
	assertContains(t, res.out, "slice(string)")
	assertContains(t, res.out, " x ")
	assertContains(t, res.out, " y ")
}

func TestGet(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), hooks{}, "config", "get", "cfg.name")
	testutils.Equal(t, 0, res.code)
	testutils.Equal(t, "alice\n", res.out)

	// application options are readable too
	res = env.run(config.DefaultCommandConfig(), hooks{}, "config", "get", "app.slug")
	testutils.Equal(t, 0, res.code)
	testutils.Equal(t, "cfg-test\n", res.out)

	res = env.run(config.DefaultCommandConfig(), presets("cfg.name", "bob"), "config", "get", "cfg.name")
	testutils.Equal(t, "bob\n", res.out)
}

func TestGetUnknownAndDisabled(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.DisableKeys = []string{"cfg.off"}
	env := newEnv(t)

	res := env.run(cnf, hooks{}, "config", "get", "cfg.nope")
	failed(t, res, "setting cfg.nope does not exist")
	testutils.Equal(t, "", res.out)

	res = env.run(cnf, hooks{}, "config", "get", "cfg.off")
	failed(t, res, "setting cfg.off does not exist")
	testutils.Equal(t, "", res.out)
}

func TestGetMissingArgument(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "get")
	testutils.Equal(t, 1, res.code)
	testutils.Equal(t, "", res.out)
}

func TestGetSecret(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.Secrets = []string{"cfg.pass"}
	env := newEnv(t)
	set := presets("cfg.token", "tok-real", "cfg.pass", "pass-real")

	// redacted by default, whether the secret comes from the schema or the list
	for _, key := range []string{"cfg.token", "cfg.pass"} {
		res := env.run(cnf, set, "config", "get", key)
		testutils.Equal(t, 0, res.code)
		assertContains(t, res.out, "redacted")
		assertNotContains(t, res.out, "real")
	}

	// without a password configured --secret reveals the value
	for key, want := range map[string]string{"cfg.token": "tok-real", "cfg.pass": "pass-real"} {
		res := env.run(cnf, set, "config", "get", key, "--secret")
		testutils.Equal(t, 0, res.code)
		testutils.Equal(t, want+"\n", res.out)
	}

	// an application option can be a secret too
	cnf.Secrets = []string{"app.slug"}
	res := env.run(cnf, hooks{}, "config", "get", "app.slug")
	assertContains(t, res.out, "redacted")
	assertNotContains(t, res.out, "cfg-test")
	res = env.run(cnf, hooks{}, "config", "get", "app.slug", "--secret")
	testutils.Equal(t, "cfg-test\n", res.out)
}

func TestGetSecretWithPassword(t *testing.T) {
	// no terminal: the password prompt reads nothing, so it cannot match
	null, err := os.Open(os.DevNull)
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = null.Close() }()
	prev := os.Stdin
	os.Stdin = null
	defer func() { os.Stdin = prev }()

	cnf := config.DefaultCommandConfig()
	cnf.SecretsPassword = "hunter2"
	env := newEnv(t)
	set := presets("cfg.token", "tok-real")

	res := env.run(cnf, set, "config", "get", "cfg.token", "--secret")
	failed(t, res, "")
	assertNotContains(t, res.out, "tok-real")

	// without --secret the password is not asked and the value stays hidden
	res = env.run(cnf, set, "config", "get", "cfg.token")
	testutils.Equal(t, 0, res.code)
	assertContains(t, res.out, "redacted")
	assertNotContains(t, res.out, "tok-real")
}

func TestSet(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.name", "bob")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "bob", res.prefs["cfg.name"])
	testutils.Equal(t, 2, len(res.prefs), res.prefs) // the value and the schema version
}

func TestSetKeepsOtherPreferences(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), presets("cfg.count", "7"), "config", "set", "cfg.name", "bob")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "bob", res.prefs["cfg.name"])
	testutils.Equal(t, "7", res.prefs["cfg.count"])
}

func TestSetSecret(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.token", "s3cret")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "s3cret", res.prefs["cfg.token"])
}

func TestSetFirstValueOfOnceSetting(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.once", "second")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "second", res.prefs["cfg.once"])
}

func TestSetRejected(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.DisableKeys = []string{"cfg.off"}
	tests := []struct {
		name string
		args []string
		msg  string
	}{
		{"unknown key", []string{"cfg.nope", "x"}, "setting cfg.nope does not exist"},
		{"disabled key", []string{"cfg.off", "x"}, "setting cfg.off does not exist"},
		{"not persistent", []string{"cfg.locked", "x"}, "not persistent"},
		{"invalid int", []string{"cfg.count", "many"}, "can not parse many as int"},
		{"validator", []string{"cfg.count", "13"}, "invalid argument"},
	}
	env := newEnv(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := env.run(cnf, hooks{}, append([]string{"config", "set"}, tt.args...)...)
			failed(t, res, tt.msg)
		})
	}
}

func TestSetMissingValue(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.name")
	testutils.Equal(t, 1, res.code)
	testutils.Assert(t, !res.saved, "nothing may be saved")
}

func TestAdd(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), hooks{}, "config", "add", "cfg.list", "a")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "a", res.prefs["cfg.list"])

	res = env.run(config.DefaultCommandConfig(), presets("cfg.list", "a"), "config", "add", "cfg.list", "b")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "a\x1fb", res.prefs["cfg.list"])
}

func TestAddRejected(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.DisableKeys = []string{"cfg.off"}
	env := newEnv(t)
	set := presets("cfg.list", "a")

	failed(t, env.run(cnf, set, "config", "add", "cfg.nope", "x"), "setting cfg.nope does not exist")
	failed(t, env.run(cnf, set, "config", "add", "cfg.off", "x"), "setting cfg.off does not exist")
	failed(t, env.run(cnf, set, "config", "add", "cfg.locked", "x"), "not persistent")
	failed(t, env.run(cnf, set, "config", "add", "cfg.name", "x"), "cfg.name")
	failed(t, env.run(cnf, set, "config", "add", "cfg.list", "a"), "cfg.list value a already exists")
}

func TestAddNotSliceIsReported(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "add", "cfg.name", "x")
	failed(t, res, "cfg.name")
	assertNotContains(t, res.log, "already exists")
}

func TestRemove(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), presets("cfg.list", "a\x1fb\x1fc"), "config", "remove", "cfg.list", "b")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "a\x1fc", res.prefs["cfg.list"])

	res = env.run(config.DefaultCommandConfig(), presets("cfg.list", "a"), "config", "remove", "cfg.list", "a")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "", res.prefs["cfg.list"])
}

func TestRemoveRejected(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.DisableKeys = []string{"cfg.off"}
	env := newEnv(t)
	set := presets("cfg.list", "a")

	failed(t, env.run(cnf, set, "config", "remove", "cfg.nope", "x"), "setting cfg.nope does not exist")
	failed(t, env.run(cnf, set, "config", "remove", "cfg.off", "x"), "setting cfg.off does not exist")
	failed(t, env.run(cnf, set, "config", "remove", "cfg.name", "alice"), "cfg.name")
	failed(t, env.run(cnf, set, "config", "remove", "cfg.list", "zzz"), "cfg.list")
}

func TestReset(t *testing.T) {
	env := newEnv(t)
	set := presets("cfg.name", "bob", "cfg.count", "5")

	res := env.run(config.DefaultCommandConfig(), set, "config", "reset", "cfg.name")
	if !saved(t, res) {
		return
	}
	_, hasName := res.prefs["cfg.name"]
	testutils.Assert(t, !hasName, "cfg.name must be reset: %v", res.prefs)
	testutils.Equal(t, "5", res.prefs["cfg.count"])

	res = env.run(config.DefaultCommandConfig(), set, "config", "reset", "cfg.nope")
	failed(t, res, "setting cfg.nope does not exist")
}

func TestResetAll(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), presets("cfg.name", "bob", "cfg.count", "5"),
		"config", "reset", "-a", "ignored")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, 1, len(res.prefs), res.prefs) // only the version is left
	_, hasVersion := res.prefs["version"]
	testutils.Assert(t, hasVersion, "version must be kept: %v", res.prefs)
}

func TestSavePreferencesFailures(t *testing.T) {
	prefsOf := func(sess *session.Context) (dir, file string) {
		dir = sess.Get("app.fs.path.profile.config").String()
		return dir, filepath.Join(dir, "profile.preferences")
	}
	tests := []struct {
		name string
		pre  func(sess *session.Context) error
		msg  string
	}{
		{"directory cannot be created", func(sess *session.Context) error {
			dir, _ := prefsOf(sess)
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
			// a file where the directory must be
			return os.WriteFile(dir, nil, 0o600)
		}, "failed to create preferences directory"},
		{"temporary file cannot be written", func(sess *session.Context) error {
			_, file := prefsOf(sess)
			return os.Mkdir(file+".tmp", 0o700)
		}, "failed to write preferences file"},
		{"file cannot be replaced", func(sess *session.Context) error {
			_, file := prefsOf(sess)
			if err := os.Remove(file); err != nil {
				return err
			}
			if err := os.Mkdir(file, 0o700); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(file, "keep"), nil, 0o600)
		}, "failed to rename preferences file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newEnv(t)
			h := hooks{pre: tt.pre}
			for _, args := range [][]string{
				{"config", "set", "cfg.name", "bob"},
				{"config", "add", "cfg.list", "a"},
				{"config", "reset", "cfg.name"},
				{"config", "reset", "--all", "x"},
			} {
				res := env.run(config.DefaultCommandConfig(), h, args...)
				failed(t, res, tt.msg)
			}
		})
	}
}

// A subcommand turned off in the config is neither listed nor executed.
func TestDisabledSubcommands(t *testing.T) {
	all := []string{"add", "get", "ls", "remove", "reset", "set"}
	tests := []struct {
		sub    string
		modify func(*config.CommandConfig)
		args   []string
	}{
		{"ls", func(c *config.CommandConfig) { c.WithoutLsCommand = true }, []string{"ls"}},
		{"get", func(c *config.CommandConfig) { c.WithoutGetCommand = true }, []string{"get", "cfg.name"}},
		{"set", func(c *config.CommandConfig) { c.WithoutSetCommand = true }, []string{"set", "cfg.name", "bob"}},
		{"add", func(c *config.CommandConfig) { c.WithoutAddCommand = true }, []string{"add", "cfg.list", "a"}},
		{"remove", func(c *config.CommandConfig) { c.WithoutRemoveCommand = true }, []string{"remove", "cfg.list", "a"}},
		{"reset", func(c *config.CommandConfig) { c.WithoutResetCommand = true }, []string{"reset", "cfg.name"}},
	}
	listed := func(help, sub string) bool {
		for line := range strings.SplitSeq(help, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "\x1b[1m"+sub+"\x1b[0m") {
				return true
			}
		}
		return false
	}
	// with everything enabled, every subcommand is listed
	help := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config").out
	for _, sub := range all {
		testutils.Assert(t, listed(help, sub), "%s not listed in:\n%s", sub, help)
	}
	for _, tt := range tests {
		t.Run(tt.sub, func(t *testing.T) {
			cnf := config.DefaultCommandConfig()
			tt.modify(&cnf)
			env := newEnv(t)
			help := env.run(cnf, hooks{}, "config").out
			for _, sub := range all {
				testutils.Equal(t, sub != tt.sub, listed(help, sub), "listing of %s", sub)
			}
			res := env.run(cnf, presets("cfg.list", "a"), append([]string{"config"}, tt.args...)...)
			testutils.Assert(t, !res.saved, "a removed subcommand must not save")
			testutils.Equal(t, "", res.out)
		})
	}
}

// The usage of each subcommand shows how to address a list item and its fields.
func TestHelpShowsItemSelectors(t *testing.T) {
	tests := []struct {
		sub  string
		want []string
	}{
		{"set", []string{"<key>[<id>].<field> <value>"}},
		{"get", []string{"<key>[<id>].<field>"}},
		{"add", []string{"<key> <field>=<value>..."}},
		{"remove", []string{"<key>[<id>]"}},
		{"reset", []string{"<key>[<id>].<field>"}},
	}
	for _, tt := range tests {
		t.Run(tt.sub, func(t *testing.T) {
			res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", tt.sub, "--help")
			assertNotContains(t, res.out, "com.github.happy-sdk")
			for _, want := range tt.want {
				assertContains(t, res.out, want)
			}
		})
	}
}
