// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package application_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/app/internal/application"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestStartExitCodes(t *testing.T) {
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		configure func(m *app.Main, r *run)
		code      int
		steps     string
	}{
		"success": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
		}, 0, "do,exit"},
		"do fails": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return boom })
			m.AfterFailure(func(_ *session.Context, err error) error {
				if errors.Is(err, boom) {
					r.add("failure")
				}
				return nil
			})
			m.AfterAlways(func(_ *session.Context, err error) error {
				if errors.Is(err, boom) {
					r.add("always")
				}
				return nil
			})
		}, 1, "do,failure,always,exit"},
		"not implemented": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { return command.NotImplemented("soon") })
		}, 1, "exit"},
		"after success fails": {func(m *app.Main, r *run) {
			m.Do(ok)
			m.AfterSuccess(func(*session.Context) error { return boom })
		}, 1, "exit"},
		"after failure fails": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { return boom })
			m.AfterFailure(func(*session.Context, error) error { return boom })
		}, 1, "exit"},
		"after always fails": {func(m *app.Main, r *run) {
			m.Do(ok)
			m.AfterAlways(func(*session.Context, error) error { return boom })
		}, 1, "exit"},
		"before fails": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			m.Before(func(*session.Context, action.Args) error { return boom })
		}, 1, "exit"},
		"before always fails": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			m.BeforeAlways(func(*session.Context, action.Args) error { return boom })
		}, 1, "exit"},
		"setup fails": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			m.Setup(func(*session.Context) error { return boom })
		}, 1, "exit"},
		"exit action fails": {func(m *app.Main, r *run) {
			m.Do(ok)
			m.WithExitAction(func(*session.Context, int) error { return boom })
			// the code the failed action leaves is what later ones see
			m.WithExitAction(func(_ *session.Context, code int) error {
				r.mu.Lock()
				r.code = code
				r.mu.Unlock()
				return nil
			})
		}, 1, "exit"},
		"duplicate service": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			svc := services.New(service.Config{Slug: "dup"})
			m.WithServices(svc, svc)
		}, 1, "exit"},
		"addon register fails": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			m.WithAddon(addon.New("a").WithConfig(addon.Config{Slug: "a"}).
				OnRegister(func(session.Register) error { return boom }))
		}, 1, "exit"},
		"duplicate addon event": {func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			ev := events.New("a", "ev")
			m.WithAddons(
				addon.New("a").WithConfig(addon.Config{Slug: "a"}).WithEvents(ev),
				addon.New("b").WithConfig(addon.Config{Slug: "b"}).WithEvents(ev),
			)
		}, 1, "exit"},
	} {
		t.Run(name, func(t *testing.T) {
			m, r := start(t, nil)
			tc.configure(m, r)
			m.Run()
			code, exited := r.exitCode()
			testutils.Assert(t, exited, "exit actions did not run")
			testutils.Equal(t, tc.code, code)
			testutils.Equal(t, tc.steps, r.trace())
		})
	}
}

func TestStartStatsAndTickActions(t *testing.T) {
	s := &happy.Settings{Name: "T", Slug: "rt-test"}
	s.Stats.Enabled = true
	m, r := start(t, s)
	m.Do(ok)
	m.Run()
	code, exited := r.exitCode()
	testutils.Assert(t, exited, "exit actions did not run")
	testutils.Equal(t, 0, code)
}

func TestStartHelp(t *testing.T) {
	s := &happy.Settings{Name: "T", Slug: "rt-test"}
	s.CLI.WithGlobalFlags = true
	for name, args := range map[string][]string{
		"flag":       {"--help"},
		"subcommand": {"sub", "--help"},
	} {
		t.Run(name, func(t *testing.T) {
			m, r := start(t, s, args...)
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			m.WithCommands(command.New("sub", command.Config{Description: "sub description"}).
				Do(func(*session.Context, action.Args) error { r.add("sub"); return nil }))
			out := stdout(t, m.Run)
			code, _ := r.exitCode()
			testutils.Equal(t, 0, code)
			testutils.Equal(t, "exit", r.trace())
			testutils.Assert(t, strings.Contains(out, "sub"), "help output: %q", out)
		})
	}
}

// Disabled commands are shown struck out in help, or hidden, depending on the
// settings, and a disabled command asked for by name is not run.
func TestStartHelpDisabledCommands(t *testing.T) {
	disabled := func() *command.Command {
		return command.New("off", command.Config{Description: "turned off"}).
			Disable(func(*session.Context) error { return errors.New("not today") }).
			Do(ok)
	}
	for name, hide := range map[string]bool{"shown": false, "hidden": true} {
		t.Run(name, func(t *testing.T) {
			s := &happy.Settings{Name: "T", Slug: "rt-test"}
			s.CLI.WithGlobalFlags = true
			s.CLI.HideDisabledCommands = settings.Bool(hide)
			m, r := start(t, s, "--help")
			m.Do(ok)
			m.WithCommands(disabled())
			out := stdout(t, m.Run)
			testutils.Equal(t, "exit", r.trace())
			testutils.Equal(t, !hide, strings.Contains(out, "off"))
		})
	}
	for name, hide := range map[string]bool{"shown": false, "hidden": true} {
		t.Run("help of "+name, func(t *testing.T) {
			s := &happy.Settings{Name: "T", Slug: "rt-test"}
			s.CLI.WithGlobalFlags = true
			s.CLI.HideDisabledCommands = settings.Bool(hide)
			m, r := start(t, s, "off", "--help")
			m.Do(ok)
			m.WithCommands(disabled())
			out := stdout(t, m.Run)
			for _, step := range strings.Split(r.trace(), ",") {
				testutils.Assert(t, step != "off", "disabled command must not run")
			}
			if !hide {
				testutils.Assert(t, strings.Contains(out, "not today"), "help gives the reason: %q", out)
			}
		})
	}
}

// An immediate command runs only its Before actions, without booting.
func TestStartImmediateCommand(t *testing.T) {
	m, r := start(t, nil, "now")
	m.Do(ok)
	m.WithCommands(command.New("now", command.Config{Immediate: true}).
		Before(func(*session.Context, action.Args) error { r.add("before"); return nil }).
		Do(func(*session.Context, action.Args) error { r.add("do"); return nil }))
	m.Run()
	testutils.Equal(t, "before,do,exit", r.trace())
	code, _ := r.exitCode()
	testutils.Equal(t, 0, code)
}

func TestStartImmediateCommandBeforeFails(t *testing.T) {
	m, r := start(t, nil, "now")
	m.Do(ok)
	m.WithCommands(command.New("now", command.Config{Immediate: true}).
		Before(func(*session.Context, action.Args) error { return errors.New("no") }).
		Do(func(*session.Context, action.Args) error { r.add("do"); return nil }))
	m.Run()
	testutils.Equal(t, "exit", r.trace())
	code, _ := r.exitCode()
	testutils.Equal(t, 1, code)
}

// The root command's tick and tock actions run while the command does.
func TestStartTickTock(t *testing.T) {
	s := &happy.Settings{Name: "T", Slug: "rt-test"}
	s.Engine.ThrottleTicks = settings.Duration(time.Millisecond)
	m, r := start(t, s)
	ticked, tocked := make(chan struct{}), make(chan struct{})
	var tickOnce, tockOnce sync.Once
	m.Tick(func(*session.Context, time.Time, time.Duration) error {
		tickOnce.Do(func() { close(ticked) })
		return nil
	})
	m.Tock(func(*session.Context, time.Duration, int) error {
		tockOnce.Do(func() { close(tocked) })
		return nil
	})
	m.Do(func(*session.Context, action.Args) error {
		<-ticked
		<-tocked
		r.add("do")
		return nil
	})
	m.Run()
	testutils.Equal(t, "do,exit", r.trace())
}

func TestStartLogLevelFlags(t *testing.T) {
	for _, flag := range []string{"--verbose", "--debug", "--system-debug", "-x"} {
		t.Run(flag, func(t *testing.T) {
			s := &happy.Settings{Name: "T", Slug: "rt-test"}
			s.CLI.WithGlobalFlags = true
			m, r := start(t, s, flag)
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			stdout(t, m.Run)
			testutils.Equal(t, "do,exit", r.trace())
		})
	}
}

// A command that only groups subcommands prints its help.
func TestStartWrapperCommand(t *testing.T) {
	m, r := start(t, nil)
	m.WithCommands(command.New("a", command.Config{}).Do(ok))
	out := stdout(t, m.Run)
	testutils.Equal(t, "exit", r.trace())
	testutils.Assert(t, strings.Contains(out, "a"), "help output: %q", out)
}

func TestStartRejectedConfiguration(t *testing.T) {
	m, r := start(t, nil)
	m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
	m.WithFlags(nil)
	m.Run()
	testutils.Equal(t, "", r.trace())
}

func TestRuntimeBeforeAlwaysOnlyOnce(t *testing.T) {
	var rt application.Runtime
	testutils.NoError(t, rt.WidthBeforeAlways(ok))
	testutils.Error(t, rt.WidthBeforeAlways(ok))
}

// Under test the exit channel exists without being asked for, and is the same
// channel on every call.
func TestRuntimeExitCh(t *testing.T) {
	var rt application.Runtime
	ch := rt.ExitCh()
	testutils.NotNil(t, ch)
	testutils.Equal(t, ch, rt.ExitCh())
}

// Without a session or a temporary logger the runtime logs through slog and
// consuming logs is a no-op.
func TestRuntimeLogWithoutSession(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	var rt application.Runtime
	q := logging.NewQueueLogger(8)
	rt.ConsumeLogs(q)
	rt.Log(0, logging.LevelInfo, "through slog", slog.String("k", "v"))
	testutils.Assert(t, strings.Contains(buf.String(), "through slog"), "slog output: %q", buf.String())
}

func TestRuntimeLogWithTemporaryLogger(t *testing.T) {
	var buf bytes.Buffer
	cnf := logging.DefaultConfig()
	cnf.NoTimestamp = true
	var rt application.Runtime
	rt.SetLogger(logging.New(cnf, logging.NewTextAdapter(&buf)))

	q := logging.NewQueueLogger(8)
	q.Info("queued message")
	rt.ConsumeLogs(q)
	rt.Log(0, logging.LevelInfo, "direct message")
	testutils.Assert(t, strings.Contains(buf.String(), "queued message"), "queued record consumed: %q", buf.String())
	testutils.Assert(t, strings.Contains(buf.String(), "direct message"), "direct record logged: %q", buf.String())
}

// Exit without a session still reports shutdown and signals the exit channel.
func TestRuntimeExitWithoutSession(t *testing.T) {
	var buf bytes.Buffer
	cnf := logging.DefaultConfig()
	cnf.NoTimestamp = true
	cnf.Level = logging.LevelDebug
	var rt application.Runtime
	rt.SetLogger(logging.New(cnf, logging.NewTextAdapter(&buf)))
	ch := rt.ExitCh()
	rt.Exit(3)
	select {
	case <-ch:
	default:
		t.Fatal("exit channel was not signalled")
	}
	testutils.Assert(t, strings.Contains(buf.String(), "shutdown complete"), "log: %q", buf.String())
}
