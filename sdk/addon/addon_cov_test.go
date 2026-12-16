// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package addon

import (
	"errors"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/session"
)

type covSettings struct {
	Name settings.String `key:"name" default:"x"`
}

func (s *covSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type badSettings struct{}

func (s *badSettings) Blueprint() (*settings.Blueprint, error) {
	return nil, errors.New("broken blueprint")
}

type rootSettings struct {
	Root settings.String `key:"root" default:"r"`
}

func (s *rootSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestOptionBuildsSpec(t *testing.T) {
	spec := Option("flavor", "sweet")
	if !testutils.Assert(t, spec != nil, "Option returned nil") {
		return
	}
	o, err := options.New("test", spec)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "sweet", o.Get("flavor").Value().String())
}

func TestWithOptionsAreNamespacedBySlug(t *testing.T) {
	m := NewManager()
	a := helloAddon("Opts").WithConfig(Config{Slug: "opts"}).WithOptions(Option("flavor", "sweet"))
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	root, err := options.New("app")
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, m.ExtendOptions(root)) {
		return
	}
	testutils.Equal(t, "sweet", root.Get("opts.flavor").Value().String())
	testutils.Equal(t, "", root.Get("flavor").Value().String(), "key must not leak un-namespaced")
}

func TestExtendOptionsErrors(t *testing.T) {
	m := NewManager()
	a := helloAddon("Opts").WithConfig(Config{Slug: "opts"}).WithOptions(Option("flavor", "sweet"))
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	root, err := options.New("app")
	if !testutils.NoError(t, err) {
		return
	}
	// Extending twice defines the same key twice.
	if !testutils.NoError(t, m.ExtendOptions(root)) {
		return
	}
	err = m.ExtendOptions(root)
	testutils.ErrorIs(t, err, Error)
}

func TestInvalidOptionsSurfaceOnRegister(t *testing.T) {
	m := NewManager()
	a := helloAddon("Dupopts").WithConfig(Config{Slug: "dupopts"}).
		WithOptions(Option("k", "a"), Option("k", "b"))
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	testutils.Equal(t, 0, len(m.addons["dupopts"].pendingOpts), "pending options must be cleared")

	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()
	err = m.Register(sess)
	testutils.ErrorIs(t, err, Error)
}

func TestExtendSettings(t *testing.T) {
	m := NewManager()
	a := helloAddon("Sets").WithConfig(Config{Slug: "sets"}).WithSettings(&covSettings{})
	b := helloAddon("None").WithConfig(Config{Slug: "none"})
	if !testutils.NoError(t, m.Add(a)) || !testutils.NoError(t, m.Add(b)) {
		return
	}
	bp, err := settings.New(&rootSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, m.ExtendSettings(bp)) {
		return
	}
	// The group exists now; extending again conflicts.
	testutils.ErrorIs(t, m.ExtendSettings(bp), Error)
}

func TestExtendSettingsBrokenBlueprint(t *testing.T) {
	m := NewManager()
	a := helloAddon("Bad").WithConfig(Config{Slug: "bad"}).WithSettings(&badSettings{})
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	bp, err := settings.New(&rootSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ErrorIs(t, m.ExtendSettings(bp), Error)
}

func TestProvidedCommandsServicesEventsInOrder(t *testing.T) {
	m := NewManager()
	a := helloAddon("A").WithConfig(Config{Slug: "a"}).
		ProvideCommands(newTestCommand(t, "a1"), newTestCommand(t, "a2")).
		ProvideServices(newTestService("a1")).
		WithEvents(events.New("a", "one"), events.New("a", "two"))
	b := helloAddon("B").WithConfig(Config{Slug: "b"}).
		ProvideCommands(newTestCommand(t, "b1")).
		ProvideServices(newTestService("b1"), newTestService("b2")).
		WithEvents(events.New("b", "one"))
	c := helloAddon("C").WithConfig(Config{Slug: "c", WithoutCommands: true}).
		ProvideCommands(newTestCommand(t, "c1")).
		ProvideServices(newTestService("c1")).
		WithEvents(events.New("c", "one"))
	for _, x := range []*Addon{a, b, c} {
		if !testutils.NoError(t, m.Add(x)) {
			return
		}
	}

	var cmds []string
	for _, cmd := range m.Commands() {
		cmds = append(cmds, cmd.Name())
	}
	testutils.Equal(t, "a1,a2,b1", strings.Join(cmds, ","))

	testutils.Equal(t, 4, len(m.Services()), "services of a, b and c (c keeps services)")

	var evs []string
	for _, ev := range m.Events() {
		evs = append(evs, ev.Scope()+"."+ev.Key())
	}
	testutils.Equal(t, "a.one,a.two,b.one,c.one", strings.Join(evs, ","))
}

func TestWithEventsNilKeepsValidOnes(t *testing.T) {
	a := helloAddon("Ev").WithEvents(events.New("ev", "ok"), nil)
	testutils.Equal(t, 1, len(a.events))
	testutils.Equal(t, 1, len(a.errs))
}

func TestWithSettingsAndOptionsRejectedAfterAttach(t *testing.T) {
	m := NewManager()
	a := helloAddon("Late")
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	a.WithSettings(&covSettings{}).WithOptions(Option("k", "v")).WithEvents(events.New("l", "e")).
		ProvideAPI(&testAPI{}).OnRegister(func(session.Register) error { return nil }).Deprecated("late")
	testutils.Equal(t, 6, len(a.errs))
	testutils.Equal(t, 0, len(a.deprecations))
	testutils.Assert(t, a.settings == nil, "settings changed after attach")
	testutils.Assert(t, a.api == nil, "api changed after attach")
	testutils.Assert(t, a.registerAction == nil, "register action changed after attach")
	testutils.Equal(t, 0, len(a.events))
}

func TestRegisterOnRegisterError(t *testing.T) {
	m := NewManager()
	boom := errors.New("boom")
	ran := 0
	first := helloAddon("First").WithConfig(Config{Slug: "first"}).
		OnRegister(func(session.Register) error { ran++; return nil })
	bad := helloAddon("Bad").WithConfig(Config{Slug: "bad"}).
		OnRegister(func(session.Register) error { ran++; return boom })
	last := helloAddon("Last").WithConfig(Config{Slug: "last"}).
		OnRegister(func(session.Register) error { ran++; return nil })
	for _, x := range []*Addon{first, bad, last} {
		if !testutils.NoError(t, m.Add(x)) {
			return
		}
	}
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()
	err = m.Register(sess)
	testutils.ErrorIs(t, err, Error)
	testutils.Assert(t, err != nil && errors.Is(err, Error), "wrong error: %v", err)
	testutils.Equal(t, 2, ran, "registration stops at the first failing addon")
}

func TestRegisterPendingErrorNamesAddon(t *testing.T) {
	m := NewManager()
	a := helloAddon("Pending").WithConfig(Config{Slug: "pending"}).ProvideCommands(nil)
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()
	err = m.Register(sess)
	if !testutils.ErrorIs(t, err, Error) {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), "pending"), "error should name the addon: %v", err)
}

func TestGetAPIsSkipsAddonsWithoutAPI(t *testing.T) {
	m := NewManager()
	with := helloAddon("With").WithConfig(Config{Slug: "with"}).ProvideAPI(&testAPI{})
	without := helloAddon("Without").WithConfig(Config{Slug: "without"})
	for _, x := range []*Addon{with, without} {
		if !testutils.NoError(t, m.Add(x)) {
			return
		}
	}
	apis := m.GetAPIs()
	testutils.Equal(t, 1, len(apis))
	_, ok := apis["with"]
	testutils.Assert(t, ok, "missing api for with")
}

func TestCallerOutsidePackage(t *testing.T) {
	name, ok := callerOutsidePackage(addonPkgPath)
	testutils.Assert(t, ok, "expected a caller")
	testutils.Assert(t, strings.Contains(name, "TestCallerOutsidePackage") || strings.Contains(name, "testing."), "got %q", name)

	// Every frame matches an empty-package prefix ("."), so nothing is outside.
	_, ok = callerOutsidePackage("")
	testutils.Assert(t, ok, "frames without a dot-prefixed name are outside")
}

func TestConcurrentBuilders(t *testing.T) {
	a := helloAddon("Conc")
	done := make(chan struct{})
	const n = 8
	for i := 0; i < n; i++ {
		go func() {
			a.WithEvents(events.New("c", "e")).Deprecated("d").ProvideCommands(newTestCommand(t, "x"))
			done <- struct{}{}
		}()
	}
	for i := 0; i < n; i++ {
		<-done
	}
	testutils.Equal(t, n, len(a.events))
	testutils.Equal(t, n, len(a.deprecations))
}
