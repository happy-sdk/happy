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
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// TestCommandDisable runs the compiled l10n subcommand's disable check, as
// the CLI does before it lists or runs the command.
func TestCommandDisable(t *testing.T) {
	tests := []struct {
		name    string
		module  string // app.module option
		gomod   string // content of go.mod at the module root; "" for none
		subdir  string // working directory relative to the module root
		wantErr string // "" means the command stays enabled
	}{
		{"matching module", "github.com/acme/app", "module github.com/acme/app\n\ngo 1.25\n", "", ""},
		{"nested module match", "github.com/acme/app/cmd/tool", "module github.com/acme/app\n\ngo 1.25\n", "cmd/tool", ""},
		{"module mismatch", "github.com/acme/other", "module github.com/acme/app\n\ngo 1.25\n", "", "no go.mod file found"},
		{"prefix without path boundary", "github.com/acme/application", "module github.com/acme/app\n\ngo 1.25\n", "", "no go.mod file found"},
		{"missing go.mod", "github.com/acme/app", "", "", "no go.mod file found"},
		{"go.mod without module line", "github.com/acme/app", "go 1.25\n", "", "does not contain module declaration"},
		{"unparsable go.mod", "github.com/acme/app", "module\n", "", "failed to parse go.mod"},
		{"app.module not set", "", "module github.com/acme/app\n\ngo 1.25\n", "", "app.module is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.gomod != "" {
				if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(tt.gomod), 0644); !testutils.NoError(t, err) {
					return
				}
			}
			wd := filepath.Join(dir, filepath.FromSlash(tt.subdir))
			if err := os.MkdirAll(wd, 0755); !testutils.NoError(t, err) {
				return
			}
			sess, _, cleanup, err := session.CreateTestSession(nil,
				options.NewOption("app.module", tt.module),
				options.NewOption("app.fs.path.wd", wd),
			)
			if !testutils.NoError(t, err) {
				return
			}
			t.Cleanup(cleanup)

			oldArgs := os.Args
			t.Cleanup(func() { os.Args = oldArgs })
			os.Args = []string{"app", "l10n"}
			root := command.New("app", command.Config{}).
				WithSubCommands(Command(DefaultCommandConfig()))
			cmd, _, err := command.Compile(root)
			if !testutils.NoError(t, err) {
				return
			}

			disabled := cmd.CheckDisabled(sess)
			if tt.wantErr == "" {
				testutils.Assert(t, !disabled, "command must stay enabled, err: %v", cmd.Err())
				testutils.NoError(t, cmd.Err())
				return
			}
			testutils.Assert(t, disabled, "command must be disabled")
			if testutils.Error(t, cmd.Err()) {
				testutils.ContainsString(t, cmd.Err().Error(), tt.wantErr)
			}
		})
	}
}
