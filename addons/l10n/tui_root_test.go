// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/text/language"
)

func newTUITestModel(t *testing.T) tuiRootModel {
	t.Helper()
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/tuiroottest")
	t.Cleanup(cleanup)
	return newTUIRootModel(sess, language.Und, false)
}

func TestTuiRootModelStartsOnDashboard(t *testing.T) {
	m := newTUITestModel(t)
	if !testutils.Equal(t, tabDashboard, m.active, "active = %v, want tabDashboard", m.active) {
		return
	}
}

func TestTuiRootModelTabCyclesForwardAndBackward(t *testing.T) {
	m := newTUITestModel(t)

	newM, cmd := m.Update(tea.KeyPressMsg{Text: "tab", Code: tea.KeyTab})
	if !testutils.Nil(t, cmd, "expected no command from switching tabs") {
		return
	}
	rm := newM.(tuiRootModel)
	if !testutils.Equal(t, tabTranslate, rm.active, "active = %v, want tabTranslate after one tab press", rm.active) {
		return
	}

	newM, _ = rm.Update(tea.KeyPressMsg{Text: "tab", Code: tea.KeyTab})
	rm = newM.(tuiRootModel)
	if !testutils.Equal(t, tabBrowse, rm.active, "active = %v, want tabBrowse after two tab presses", rm.active) {
		return
	}

	newM, _ = rm.Update(tea.KeyPressMsg{Text: "shift+tab", Mod: tea.ModShift, Code: tea.KeyTab})
	rm = newM.(tuiRootModel)
	if !testutils.Equal(t, tabTranslate, rm.active, "active = %v, want tabTranslate after shift+tab", rm.active) {
		return
	}
}

func TestTuiRootModelCtrlCAlwaysQuits(t *testing.T) {
	m := newTUITestModel(t)
	_, cmd := m.Update(tea.KeyPressMsg{Text: "ctrl+c", Mod: tea.ModCtrl, Code: 'c'})
	if !testutils.NotNil(t, cmd, "expected ctrl+c to produce a command") {
		t.FailNow()
	}
	if _, ok := cmd().(tea.QuitMsg); !testutils.Assert(t, ok, "expected ctrl+c to produce tea.Quit") {
		return
	}
}

// TestTuiRootModelQAlwaysQuits is a regression test for the "Translate" tab
// no longer being an editable text field: q used to need special-casing
// there (typing the letter q into a translation value must not quit the
// program), but since that tab is read-only now (see translateModel's doc
// comment), q quits from every tab exactly like ctrl+c.
func TestTuiRootModelQAlwaysQuits(t *testing.T) {
	m := newTUITestModel(t)

	for _, tab := range []tuiTab{tabDashboard, tabTranslate, tabBrowse} {
		m.active = tab
		_, cmd := m.Update(tea.KeyPressMsg{Text: "q", Code: 'q'})
		if !testutils.NotNil(t, cmd, "expected q to quit on the %s tab", tab) {
			t.FailNow()
		}
		if _, ok := cmd().(tea.QuitMsg); !testutils.Assert(t, ok, "expected q to produce tea.Quit on the %s tab", tab) {
			return
		}
	}
}

func TestTuiRootModelBrowseSelectSwitchesToTranslate(t *testing.T) {
	m := newTUITestModel(t)
	m.active = tabBrowse

	newM, cmd := m.Update(browseSelectKeyMsg{Key: "com.github.happy-sdk.tuiroottest.some.key"})
	if !testutils.Nil(t, cmd, "expected no command from a browse selection") {
		return
	}
	rm := newM.(tuiRootModel)
	if !testutils.Equal(t, tabTranslate, rm.active, "active = %v, want tabTranslate after a browse selection", rm.active) {
		return
	}
}

func TestTuiRootModelWindowSizeForwardsToAllTabs(t *testing.T) {
	m := newTUITestModel(t)
	newM, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	rm := newM.(tuiRootModel)
	if !testutils.Equal(t, 100, rm.browse.list.Width(), "expected browse tab to receive the resize, width = %d", rm.browse.list.Width()) {
		return
	}
}

func TestTuiRootModelViewRendersTabsAndActiveBody(t *testing.T) {
	m := newTUITestModel(t)
	view := m.View()
	if !testutils.Assert(t, view.AltScreen, "expected the root view to request the alt screen") {
		return
	}
	plain := ansi.Strip(view.Content)
	for _, want := range []string{"Dashboard", "Translate", "Browse"} {
		if !testutils.Assert(t, strings.Contains(plain, want), "expected view to mention tab %q, got:\n%s", want, plain) {
			return
		}
	}
}

func TestNextTuiTabWraps(t *testing.T) {
	if got := nextTuiTab(tabBrowse, 1); !testutils.Equal(t, tabDashboard, got, "nextTuiTab(tabBrowse, 1) = %v, want tabDashboard", got) {
		return
	}
	if got := nextTuiTab(tabDashboard, -1); !testutils.Equal(t, tabBrowse, got, "nextTuiTab(tabDashboard, -1) = %v, want tabBrowse", got) {
		return
	}
}
