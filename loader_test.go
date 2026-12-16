// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

// Loading no services at all is not an error.
func TestServiceLoaderNoServices(t *testing.T) {
	isolate(t)
	var (
		ran       bool
		loaderErr error
	)
	app := happy.New(&happy.Settings{Name: "T", Slug: "loader-none"})
	quiet(app)
	app.Do(func(sess *session.Context, args action.Args) error {
		l := happy.ServiceLoader(sess)
		<-l.Load()
		loaderErr = l.Err()
		ran = true
		return nil
	})
	app.Run()
	testutils.Assert(t, ran, "action did not run")
	testutils.NoError(t, loaderErr)
}

func TestServiceLoaderUnknownService(t *testing.T) {
	isolate(t)
	var loaderErr error
	app := happy.New(&happy.Settings{Name: "T", Slug: "loader-bad"})
	quiet(app)
	app.Do(func(sess *session.Context, args action.Args) error {
		l := happy.ServiceLoader(sess, "no-such-service")
		<-l.Load()
		loaderErr = l.Err()
		return nil
	})
	app.Run()
	testutils.Error(t, loaderErr)
}
