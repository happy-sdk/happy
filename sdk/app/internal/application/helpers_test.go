// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package application_test

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/session"
)

// run is what a finished application left behind.
type run struct {
	mu     sync.Mutex
	steps  []string
	code   int
	exited bool
	logs   *bytes.Buffer
}

func (r *run) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps = append(r.steps, s)
}

func (r *run) trace() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.steps, ",")
}

func (r *run) exitCode() (int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.code, r.exited
}

// start builds an isolated application that runs with args.
func start(t *testing.T, s *happy.Settings, args ...string) (*app.Main, *run) {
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
		s = &happy.Settings{Name: "T", Slug: "rt-test"}
	}
	r := &run{logs: new(bytes.Buffer)}
	m := app.New(s)
	cnf := logging.DefaultConfig()
	cnf.NoTimestamp = true
	cnf.Level = logging.LevelDebug
	m.WithLogger(logging.New(cnf, logging.NewTextAdapter(r.logs)))
	m.WithExitAction(func(_ *session.Context, code int) error {
		r.mu.Lock()
		r.code, r.exited = code, true
		r.mu.Unlock()
		r.add("exit")
		return nil
	})
	return m, r
}

// stdout returns what fn printed.
func stdout(t *testing.T, fn func()) string {
	t.Helper()
	rd, wr, err := os.Pipe()
	if !testutils.NoError(t, err) {
		return ""
	}
	prev := os.Stdout
	os.Stdout = wr
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(rd)
		done <- string(b)
	}()
	defer func() { os.Stdout = prev }()
	fn()
	os.Stdout = prev
	_ = wr.Close()
	return <-done
}

func ok(*session.Context, action.Args) error { return nil }
