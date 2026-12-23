// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/text/language"
)

func TestL10nTUIConstructor(t *testing.T) {
	cmd := l10nTUI()
	if err := cmd.Err(); !testutils.NoError(t, err, "l10nTUI() returned error") {
		t.FailNow()
	}
	if !testutils.Equal(t, "tui", cmd.Name(), "Name() = %q, want %q", cmd.Name(), "tui") {
		return
	}
}

// runTUIHeadless runs a real (but headless - no real terminal/input
// needed) Bubble Tea program against m, exactly the pattern
// lib/taskrunner/executor_test.go's runHeadless uses, via this package's
// own newProgram indirection (see tui.go) rather than tea.NewProgram
// directly - proving that indirection point actually composes with a
// substituted headless program the way l10nTUI's Do action relies on it
// to for real use.
func runTUIHeadless(t *testing.T, m tea.Model) tea.Model {
	t.Helper()
	restore := newProgram
	defer func() { newProgram = restore }()

	var p *tea.Program
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		opts = append(opts, tea.WithInput(nil), tea.WithoutRenderer())
		p = tea.NewProgram(m, opts...)
		return p
	}

	prog := newProgram(m)
	done := make(chan tea.Model, 1)
	go func() {
		fm, err := prog.Run()
		testutils.NoError(t, err)
		done <- fm
	}()
	prog.Send(tea.KeyPressMsg{Text: "ctrl+c", Mod: tea.ModCtrl, Code: 'c'})

	select {
	case fm := <-done:
		return fm
	case <-time.After(5 * time.Second):
		testutils.Assert(t, false, "timed out waiting for the headless TUI program to exit")
		t.FailNow()
		return nil
	}
}

func TestTUIRootModelRunsHeadlessAndQuitsCleanly(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/tuiheadlesstest")
	defer cleanup()

	m := newTUIRootModel(sess, language.Und, false)
	fm := runTUIHeadless(t, m)
	if _, ok := fm.(tuiRootModel); !testutils.Assert(t, ok, "expected the final model to be a tuiRootModel, got %T", fm) {
		t.FailNow()
	}
}

func TestTUIRejectsUnsupportedLanguage(t *testing.T) {
	env := newPromptEnv(t, true) // app.i18n.supported=et
	restore := newProgram
	defer func() { newProgram = restore }()
	started := false
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		started = true
		return tea.NewProgram(quitModel{}, tea.WithInput(nil), tea.WithoutRenderer())
	}

	err := execL10n(t, env.sess, "tui", "--lang", "de")
	if !testutils.Error(t, err, "want unsupported language") {
		return
	}
	testutils.Equal(t, "language de is not supported by this application", err.Error())
	testutils.Assert(t, !started, "TUI program started despite unsupported language")
}

// quitModel exits immediately, so a TUI that wrongly starts fails the test
// instead of blocking it.
type quitModel struct{}

func (quitModel) Init() tea.Cmd                         { return tea.Quit }
func (m quitModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return m, nil }
func (quitModel) View() tea.View                        { return tea.NewView("") }
