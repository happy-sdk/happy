// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package app_test

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/session"
)

// trace records what an application did, in order.
type trace struct {
	mu     sync.Mutex
	events []string
	code   int
	exited bool
}

func (tr *trace) add(s string) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.events = append(tr.events, s)
}

func (tr *trace) joined() string { return strings.Join(tr.get(), ",") }

func (tr *trace) exitCode() int {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return tr.code
}

func (tr *trace) didExit() bool {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return tr.exited
}

func (tr *trace) get() []string {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return append([]string(nil), tr.events...)
}

// newApp creates an isolated application running with the given command line
// arguments and a silent logger. The returned trace holds the exit code once
// the application has run.
func newApp(t *testing.T, s *happy.Settings, args ...string) (*app.Main, *trace) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_CACHE_HOME", home+"/cache")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("XDG_DATA_HOME", home+"/data")

	prev := os.Args
	os.Args = append([]string{"prog"}, args...)
	t.Cleanup(func() { os.Args = prev })

	if s == nil {
		s = &happy.Settings{Name: "T", Slug: "app-test"}
	}
	m := app.New(s)
	cnf := logging.DefaultConfig()
	cnf.NoTimestamp = true
	m.WithLogger(logging.New(cnf, logging.NewJSONAdapter(new(bytes.Buffer))))

	tr := &trace{}
	m.WithExitAction(func(_ *session.Context, code int) error {
		tr.mu.Lock()
		tr.code, tr.exited = code, true
		tr.mu.Unlock()
		tr.add("exit")
		return nil
	})
	return m, tr
}
