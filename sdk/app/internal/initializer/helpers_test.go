// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package initializer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/app/internal/initializer"
	"github.com/happy-sdk/happy/sdk/session"
)

// result is what an application left behind after Run.
type result struct {
	logs string
	did  bool
	code int
	// vals holds the options the main action saw
	vals map[string]string
}

var probeKeys = []string{"app.profile.name", "app.fs.path.profile.config", "app.fs.path.config", "app.is_devel"}

// runWith runs an application in an isolated home with the given command
// line. configure may attach hooks; the Do action is attached only when
// configure did not set its own marker, so did reports whether the
// application got to run its main action.
func runWith(t *testing.T, s settings.Settings, args []string, configure func(a *app.Main)) *result {
	t.Helper()
	return runIn(t, t.TempDir(), s, args, configure)
}

// runIn is runWith with an explicit home directory, so that consecutive runs
// see what the previous one saved.
func runIn(t *testing.T, home string, s settings.Settings, args []string, configure func(a *app.Main)) *result {
	t.Helper()
	t.Setenv("HOME", home)
	for _, k := range []string{"CONFIG", "CACHE", "STATE", "DATA"} {
		t.Setenv("XDG_"+k+"_HOME", filepath.Join(home, strings.ToLower(k)))
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	restore := initializer.UseRealPaths()
	t.Cleanup(restore)

	prev := os.Args
	os.Args = append([]string{"prog"}, args...)
	t.Cleanup(func() { os.Args = prev })

	buf := logging.NewBuffer()
	cnf := logging.DefaultConfig()
	cnf.Level = logging.LevelDebug
	cnf.NoTimestamp = true

	res := &result{code: -1}
	a := app.New(s)
	a.WithLogger(logging.New(cnf, logging.NewTextAdapter(buf)))
	a.WithExitAction(func(_ *session.Context, code int) error {
		res.code = code
		return nil
	})
	res.vals = map[string]string{}
	a.Do(func(sess *session.Context, _ action.Args) error {
		for _, k := range probeKeys {
			res.vals[k] = sess.Get(k).String()
		}
		res.did = true
		return nil
	})
	if configure != nil {
		configure(a)
	}
	a.Run()
	res.logs = buf.String()
	return res
}
