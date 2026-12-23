// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"errors"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

type extGreeting struct {
	Greeting settings.String `key:"greeting" default:"hi"`
}

func (s extGreeting) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type extOther struct {
	Other settings.String `key:"other" default:"x"`
}

func (s extOther) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

// New merges every extend settings group into the application settings.
func TestNewExtendSettings(t *testing.T) {
	isolate(t)
	var (
		ran             bool
		greeting, other string
	)
	app := happy.New(&happy.Settings{Name: "T", Slug: "ext-test"}, extGreeting{}, extOther{})
	quiet(app)
	app.Do(func(sess *session.Context, args action.Args) error {
		ran = true
		greeting = sess.Settings().Get("greeting").String()
		other = sess.Settings().Get("other").String()
		return nil
	})
	app.Run()
	if !testutils.Assert(t, ran, "action did not run with two extend settings") {
		return
	}
	testutils.Equal(t, "hi", greeting)
	testutils.Equal(t, "x", other)
}

type extBroken struct{}

func (extBroken) Blueprint() (*settings.Blueprint, error) { return nil, errors.New("broken blueprint") }

// An extend settings group that cannot build stops the application before
// any action runs.
func TestNewExtendSettingsError(t *testing.T) {
	isolate(t)
	ran := false
	app := happy.New(&happy.Settings{Name: "T", Slug: "ext-broken"}, extBroken{})
	quiet(app)
	app.Do(func(sess *session.Context, args action.Args) error {
		ran = true
		return nil
	})
	app.Run()
	testutils.Assert(t, !ran, "action must not run when extend settings fail")
}

// An extend key that clashes with an existing application key is rejected.
func TestNewExtendSettingsDuplicateKey(t *testing.T) {
	isolate(t)
	ran := false
	app := happy.New(&happy.Settings{Name: "T", Slug: "ext-dup"}, extGreeting{}, extGreeting{})
	quiet(app)
	app.Do(func(sess *session.Context, args action.Args) error {
		ran = true
		return nil
	})
	app.Run()
	testutils.Assert(t, !ran, "action must not run when extend settings clash")
}

type extRepeat struct {
	A settings.String `key:"ext.a" default:"x"`
}

func (s extRepeat) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

// New leaves the caller's Settings unchanged, so the same Settings and
// extension can be passed to New more than once.
func TestNewTwiceSameSettings(t *testing.T) {
	s := &happy.Settings{Name: "T", Slug: "ext-twice"}
	happy.New(s, extRepeat{})
	happy.New(s, extRepeat{})
	_, err := s.Blueprint()
	testutils.NoError(t, err)
}
