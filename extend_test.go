// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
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
