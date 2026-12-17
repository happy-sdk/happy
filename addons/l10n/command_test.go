// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"os"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/text/language"
)

func TestDefaultCommandConfig(t *testing.T) {
	cnf := DefaultCommandConfig()
	testutils.Equal(t, "l10n", cnf.Name, "Name")
	testutils.Assert(t, !cnf.WithoutReport && !cnf.WithoutList && !cnf.WithoutTranslate && !cnf.WithoutGenerate && !cnf.WithoutTUI,
		"expected all subcommands to be enabled by default")
}

func TestCommandBuildsWithoutError(t *testing.T) {
	cmd := Command(DefaultCommandConfig())
	if !testutils.NoError(t, cmd.Err(), "Command() with default config returned error") {
		return
	}
	testutils.Equal(t, "l10n", cmd.Name(), "Name()")
}

func TestCommandWithoutSubcommands(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*CommandConfig)
	}{
		{"without report", func(c *CommandConfig) { c.WithoutReport = true }},
		{"without list", func(c *CommandConfig) { c.WithoutList = true }},
		{"without translate", func(c *CommandConfig) { c.WithoutTranslate = true }},
		{"without generate", func(c *CommandConfig) { c.WithoutGenerate = true }},
		{"without tui", func(c *CommandConfig) { c.WithoutTUI = true }},
		{"without all", func(c *CommandConfig) {
			c.WithoutReport = true
			c.WithoutList = true
			c.WithoutTranslate = true
			c.WithoutGenerate = true
			c.WithoutTUI = true
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cnf := DefaultCommandConfig()
			tt.modify(&cnf)
			cmd := Command(cnf)
			if !testutils.NoError(t, cmd.Err(), "Command() returned error") {
				return
			}
		})
	}
}

func TestSubcommandConstructors(t *testing.T) {
	t.Run("l10nReport", func(t *testing.T) {
		cmd := l10nReport()
		if !testutils.NoError(t, cmd.Err(), "l10nReport() returned error") {
			return
		}
	})
	t.Run("l10nList", func(t *testing.T) {
		cmd := l10nList()
		if !testutils.NoError(t, cmd.Err(), "l10nList() returned error") {
			return
		}
	})
	t.Run("l10nTranslate", func(t *testing.T) {
		cmd := l10nTranslate()
		if !testutils.NoError(t, cmd.Err(), "l10nTranslate() returned error") {
			return
		}
	})
	t.Run("l10nGenerate", func(t *testing.T) {
		cmd := l10nGenerate()
		if !testutils.NoError(t, cmd.Err(), "l10nGenerate() returned error") {
			return
		}
	})
	t.Run("l10nTUI", func(t *testing.T) {
		cmd := l10nTUI()
		if !testutils.NoError(t, cmd.Err(), "l10nTUI() returned error") {
			return
		}
	})
}

// execTranslate drives `app l10n translate <args...>` through
// command.Compile and ExecDo, as the real CLI does.
func execTranslate(t *testing.T, sess *session.Context, args ...string) error {
	t.Helper()
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = append([]string{"app", "l10n", "translate"}, args...)

	root := command.New("app", command.Config{}).
		WithSubCommands(Command(DefaultCommandConfig()))
	cmd, _, err := command.Compile(root)
	if err != nil {
		return err
	}
	_, err = cmd.ExecDo(sess)
	return err
}

func TestTranslateCommandAcceptsPositionalArgs(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/acme/app")
	t.Cleanup(cleanup)
	i18n.Initialize(language.English)
	// The key must be registered to get past the key check.
	if err := i18n.RegisterTranslation(language.English, "k", "K"); !testutils.NoError(t, err) {
		return
	}

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"lang, key and value reach Do", []string{"--lang", "xx-bad", "k", "v"}, "invalid language"},
		{"value with valid lang reaches update", []string{"--lang", "et", "k", "v"}, "does not start with app module prefix"},
		{"lang and key reach Do", []string{"--lang", "xx-bad", "k"}, "invalid language"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := execTranslate(t, sess, tt.args...)
			if !testutils.Error(t, err, "want error containing %q", tt.wantErr) {
				return
			}
			if !testutils.ContainsString(t, err.Error(), tt.wantErr) {
				return
			}
		})
	}

	t.Run("more than two args rejected", func(t *testing.T) {
		err := execTranslate(t, sess, "--lang", "et", "a", "b", "c")
		if !testutils.Error(t, err, "want max positional arguments error") {
			return
		}
		testutils.ContainsString(t, err.Error(), "positional arguments")
	})
}
