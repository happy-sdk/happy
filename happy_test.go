// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/session"
)

type greeterAPI struct {
	api.Provider
}

func (*greeterAPI) Greet() string { return "hello" }

type otherAPI struct {
	api.Provider
}

func TestAPI(t *testing.T) {
	isolate(t)
	var (
		got    *greeterAPI
		gotErr error
		miss   error
	)
	app := happy.New(&happy.Settings{Name: "T", Slug: "api-test"})
	quiet(app)
	app.WithAddon(addon.New("greeter").
		WithConfig(addon.Config{Slug: "greeter"}).
		ProvideAPI(&greeterAPI{}))
	app.Do(func(sess *session.Context, args action.Args) error {
		got, gotErr = happy.API[*greeterAPI](sess)
		_, miss = happy.API[*otherAPI](sess)
		return nil
	})
	app.Run()
	if !testutils.NoError(t, gotErr) {
		return
	}
	testutils.Equal(t, "hello", got.Greet())
	testutils.ErrorIs(t, miss, session.Error)
}

// A nil Settings means all defaults.
func TestNewNilSettings(t *testing.T) {
	isolate(t)
	var name string
	app := happy.New(nil)
	quiet(app)
	app.Do(func(sess *session.Context, args action.Args) error {
		name = sess.Get("app.name").String()
		return nil
	})
	app.Run()
	testutils.Equal(t, "Happy Prototype", name)
}
