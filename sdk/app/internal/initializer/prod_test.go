// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package initializer_test

import (
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestProdFlagDisablesDevel(t *testing.T) {
	devel := true
	res := runWith(t, &happy.Settings{CLI: happy.CliSettings{WithGlobalFlags: true}},
		[]string{"--x-prod"}, func(a *app.Main) {
			a.WithFlags(cli.FlagXProd)
			a.BeforeAlways(func(sess *session.Context, _ action.Args) error {
				devel = sess.Get("app.is_devel").Bool()
				return nil
			})
		})
	testutils.Assert(t, res.did, "main action must run: %s", res.logs)
	testutils.Equal(t, false, devel)
}
