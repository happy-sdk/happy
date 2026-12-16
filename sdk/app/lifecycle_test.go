// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package app_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/branding"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/tui/ansicolor"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/migration"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestRunSuccessOrder(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Setup(func(*session.Context) error { tr.add("setup"); return nil })
	m.BeforeAlways(func(*session.Context, action.Args) error { tr.add("before-always"); return nil })
	m.Before(func(*session.Context, action.Args) error { tr.add("before"); return nil })
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.AfterSuccess(func(*session.Context) error { tr.add("after-success"); return nil })
	m.AfterFailure(func(*session.Context, error) error { tr.add("after-failure"); return nil })
	m.AfterAlways(func(_ *session.Context, err error) error {
		if err != nil {
			tr.add("after-always-err")
		}
		tr.add("after-always")
		return nil
	})
	m.Run()

	testutils.Equal(t, "setup,before-always,before,do,after-success,after-always,exit", tr.joined())
	testutils.Equal(t, 0, tr.exitCode())
}

func TestRunDoFailure(t *testing.T) {
	boom := errors.New("boom")
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return boom })
	m.AfterSuccess(func(*session.Context) error { tr.add("after-success"); return nil })
	m.AfterFailure(func(_ *session.Context, err error) error {
		if errors.Is(err, boom) {
			tr.add("after-failure")
		}
		return nil
	})
	m.AfterAlways(func(_ *session.Context, err error) error {
		if errors.Is(err, boom) {
			tr.add("after-always")
		}
		return nil
	})
	m.Run()

	testutils.Equal(t, "do,after-failure,after-always,exit", tr.joined())
	testutils.Equal(t, 1, tr.exitCode())
}

func TestRunBeforeFailureSkipsDo(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Before(func(*session.Context, action.Args) error { return errors.New("no") })
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()

	for _, e := range tr.get() {
		testutils.Assert(t, e != "do", "Do must not run after a failed Before")
	}
	testutils.Equal(t, 1, tr.exitCode())
}

func TestRunBeforeAlwaysFailureSkipsDo(t *testing.T) {
	m, tr := newApp(t, nil)
	m.BeforeAlways(func(*session.Context, action.Args) error { return errors.New("no") })
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()

	testutils.Equal(t, "exit", tr.joined())
	testutils.Equal(t, 1, tr.exitCode())
}

func TestRunSetupFailure(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Setup(func(*session.Context) error { return errors.New("setup failed") })
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()

	testutils.Equal(t, "exit", tr.joined())
	testutils.Equal(t, 1, tr.exitCode())
}

func TestRunAfterHookFailuresExit1(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, tr := newApp(t, nil)
		m.Do(func(*session.Context, action.Args) error { return nil })
		m.AfterSuccess(func(*session.Context) error { return errors.New("x") })
		m.Run()
		testutils.Equal(t, 1, tr.exitCode())
	})
	t.Run("failure", func(t *testing.T) {
		m, tr := newApp(t, nil)
		m.Do(func(*session.Context, action.Args) error { return errors.New("do") })
		m.AfterFailure(func(*session.Context, error) error { return errors.New("x") })
		m.Run()
		testutils.Equal(t, 1, tr.exitCode())
	})
	t.Run("always", func(t *testing.T) {
		m, tr := newApp(t, nil)
		m.Do(func(*session.Context, action.Args) error { return nil })
		m.AfterAlways(func(*session.Context, error) error { return errors.New("x") })
		m.Run()
		testutils.Equal(t, 1, tr.exitCode())
	})
}

func TestRunExitActionErrorSetsExitCode(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { return nil })
	var got int
	m.WithExitAction(func(_ *session.Context, code int) error {
		got = code
		return errors.New("cleanup failed")
	})
	m.WithExitAction(func(_ *session.Context, code int) error {
		tr.add("second")
		got = code
		return nil
	})
	m.Run()
	// the failed action turns the exit code of the following one into 1
	testutils.Equal(t, 1, got)
}

func TestRunCommandDispatch(t *testing.T) {
	var gotArgs []string
	var gotFlag bool
	m, tr := newApp(t, nil, "sub", "--flag", "a1")
	m.WithCommands(command.New("sub", command.Config{MaxArgs: 2}).
		WithFlags(varflag.BoolFunc("flag", false, "a flag")).
		Do(func(_ *session.Context, args action.Args) error {
			tr.add("sub")
			gotFlag = args.Flag("flag").Var().Bool()
			for _, a := range args.Args() {
				gotArgs = append(gotArgs, a.String())
			}
			return nil
		}))
	m.Do(func(*session.Context, action.Args) error { tr.add("root"); return nil })
	m.Run()

	testutils.Equal(t, "sub,exit", tr.joined())
	testutils.Equal(t, true, gotFlag)
	testutils.Equal(t, "a1", strings.Join(gotArgs, ","))
	testutils.Equal(t, 0, tr.exitCode())
}

func TestRunNotImplementedCommand(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { return command.NotImplemented("later") })
	m.Run()
	testutils.Equal(t, 1, tr.exitCode())
}

// captureStdout returns what fn wrote to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		return ""
	}
	prev := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	defer func() { os.Stdout = prev }()
	fn()
	os.Stdout = prev
	_ = w.Close()
	return <-done
}

func withGlobalFlags() *happy.Settings {
	s := &happy.Settings{Name: "T", Slug: "app-test"}
	s.CLI.WithGlobalFlags = true
	return s
}

func TestRunHelpFlag(t *testing.T) {
	m, tr := newApp(t, withGlobalFlags(), "--help")
	m.AddInfo("extra paragraph")
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.WithCommands(command.New("sub", command.Config{Description: "the sub command"}).
		Do(func(*session.Context, action.Args) error { return nil }))
	out := captureStdout(t, m.Run)

	testutils.Equal(t, "exit", tr.joined())
	testutils.Equal(t, 0, tr.exitCode())
	testutils.Assert(t, strings.Contains(out, "sub"), "help lists the subcommand: %q", out)
	testutils.Assert(t, strings.Contains(out, "the sub command"), "help shows the description: %q", out)
}

func TestRunHelpForSubcommand(t *testing.T) {
	m, tr := newApp(t, withGlobalFlags(), "sub", "--help")
	m.WithCommands(command.New("sub", command.Config{}).
		Do(func(*session.Context, action.Args) error { tr.add("sub"); return nil }))
	out := captureStdout(t, m.Run)
	testutils.Equal(t, "exit", tr.joined())
	testutils.Equal(t, 0, tr.exitCode())
	testutils.Assert(t, strings.Contains(out, "sub"), "help names the subcommand: %q", out)
}

// A command that only groups subcommands prints help instead of running.
func TestRunWrapperCommandShowsHelp(t *testing.T) {
	m, tr := newApp(t, nil)
	m.WithCommands(command.New("a", command.Config{}).Do(func(*session.Context, action.Args) error {
		tr.add("a")
		return nil
	}))
	out := captureStdout(t, m.Run)
	testutils.Equal(t, "exit", tr.joined())
	testutils.Assert(t, strings.Contains(out, "a"), "help lists the subcommand: %q", out)
}

func TestRunVersionFlag(t *testing.T) {
	m, tr := newApp(t, withGlobalFlags(), "--version")
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	out := captureStdout(t, m.Run)
	// the version is printed while the app is configured, before any session
	testutils.Equal(t, "", tr.joined())
	testutils.Assert(t, strings.TrimSpace(out) != "", "version output expected")
}

func TestRunUnknownCommand(t *testing.T) {
	m, tr := newApp(t, nil, "nonexistent", "--nope")
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()
	// rejected while configuring, before a session exists to run exit actions
	testutils.Equal(t, "", tr.joined())
}

func TestRunPanicInDoIsRecovered(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { panic("kaboom") })
	m.Run()
	testutils.Equal(t, true, tr.didExit())
}

func TestRunPanicInBeforeIsRecovered(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Before(func(*session.Context, action.Args) error { panic(errors.New("kaboom")) })
	m.Run()
	testutils.Equal(t, true, tr.didExit())
}

func TestRunInvalidSettings(t *testing.T) {
	m, tr := newApp(t, &happy.Settings{Name: "T", Slug: "Not A Slug!"})
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()
	testutils.Equal(t, "", tr.joined())
}

// An empty slug is derived from the name.
func TestRunEmptySlug(t *testing.T) {
	m, tr := newApp(t, &happy.Settings{Name: "T"})
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()
	testutils.Equal(t, "do,exit", tr.joined())
}

type extraSettings struct {
	Greeting settings.String `key:"greeting" default:"hello" desc:"greeting"`
}

func (s extraSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestWithSettingsExtends(t *testing.T) {
	var got string
	m, _ := newApp(t, nil)
	m.WithSettings(extraSettings{})
	m.Do(func(sess *session.Context, _ action.Args) error {
		got = sess.Settings().Get("app-test.greeting").String()
		return nil
	})
	m.Run()
	testutils.Equal(t, "hello", got)
}

func TestSetOptionsAndWithOptions(t *testing.T) {
	var got string
	m, _ := newApp(t, nil)
	m.WithOptions(options.NewOption("custom.opt", "dflt"))
	m.SetOptions(*options.NewArg("custom.opt", "set"))
	m.Do(func(sess *session.Context, _ action.Args) error {
		got = sess.Opts().Get("custom.opt").String()
		return nil
	})
	m.Run()
	testutils.Equal(t, "set", got)
}

func TestAddInfoAndTickTock(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { return nil })
	m.AddInfo("extra paragraph")
	m.Tick(func(*session.Context, time.Time, time.Duration) error { return nil })
	m.Tock(func(*session.Context, time.Duration, int) error { return nil })
	m.Run()
	testutils.Equal(t, true, tr.didExit())
}

func TestWithServicesAndAddons(t *testing.T) {
	var (
		mu      sync.Mutex
		started bool
		loadErr error
	)
	svc := services.New(service.Config{Slug: "svc"}).
		OnStart(func(*session.Context) error {
			mu.Lock()
			started = true
			mu.Unlock()
			return nil
		})
	m, tr := newApp(t, nil)
	m.WithServices(svc)
	m.WithAddons(addon.New("a").WithConfig(addon.Config{Slug: "a"}), nil)
	m.Do(func(sess *session.Context, _ action.Args) error {
		l := happy.ServiceLoader(sess, "svc")
		<-l.Load()
		loadErr = l.Err()
		return nil
	})
	m.Run()
	testutils.NoError(t, loadErr)
	mu.Lock()
	defer mu.Unlock()
	testutils.Equal(t, true, started)
	testutils.Equal(t, 0, tr.exitCode())
}

func TestConfigureAfterRunIsIgnored(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("first"); return nil })
	m.Run()

	m.Do(func(*session.Context, action.Args) error { tr.add("late"); return nil })
	m.WithLogger(nil)
	m.WithMigrations(migration.NewManager())
	m.Run() // second run only warns
	testutils.Equal(t, "first,exit", tr.joined())
}

func TestConcurrentConfiguration(t *testing.T) {
	m, tr := newApp(t, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.AddInfo("x")
			m.Before(func(*session.Context, action.Args) error { return nil })
			m.AfterAlways(func(*session.Context, error) error { return nil })
		}()
	}
	wg.Wait()
	m.Run()
	testutils.Equal(t, 0, tr.exitCode())
}

// The session stops the application on SIGTERM. The signal is sent to the test
// process itself; the session has registered for it before the command runs.
func TestSignalStopsApplication(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(sess *session.Context, _ action.Args) error {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			return err
		}
		<-sess.Done()
		tr.add("stopped")
		return nil
	})
	m.AfterAlways(func(*session.Context, error) error { tr.add("after-always"); return nil })
	m.Run()
	testutils.Equal(t, "stopped,after-always,exit", tr.joined())
}

func TestWithFlags(t *testing.T) {
	var got string
	m, _ := newApp(t, nil, "--name", "bob")
	m.WithFlags(varflag.StringFunc("name", "nobody", "who"))
	m.Do(func(_ *session.Context, args action.Args) error {
		got = args.Flag("name").String()
		return nil
	})
	m.Run()
	testutils.Equal(t, "bob", got)
}

func TestWithBrand(t *testing.T) {
	m, tr := newApp(t, nil)
	m.WithBrand((&branding.Builder{}).WithANSI(ansicolor.New()))
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()
	testutils.Equal(t, "do,exit", tr.joined())
}

// Configuring an application that failed to be configured is ignored: the
// first mistake is the one reported.
func TestConfigureAfterConfigurationFailure(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Before(func(*session.Context, action.Args) error { return nil })
	m.Before(func(*session.Context, action.Args) error { return nil }) // only once
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.AddInfo("x")
	m.Run()
	testutils.Equal(t, "", tr.joined())
}

// Every configuration method is a no-op once the application has run.
func TestAllConfigurationIgnoredAfterRun(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()

	noop := func() {
		m.AddInfo("x").
			AfterAlways(func(*session.Context, error) error { tr.add("late"); return nil }).
			AfterFailure(func(*session.Context, error) error { tr.add("late"); return nil }).
			AfterSuccess(func(*session.Context) error { tr.add("late"); return nil }).
			Before(func(*session.Context, action.Args) error { tr.add("late"); return nil }).
			BeforeAlways(func(*session.Context, action.Args) error { tr.add("late"); return nil }).
			Setup(func(*session.Context) error { tr.add("late"); return nil }).
			Tick(nil).Tock(nil).
			SetOptions(*options.NewArg("a", "b")).
			WithOptions(options.NewOption("a", "b")).
			WithFlags(varflag.BoolFunc("late", false, "")).
			WithCommands(command.New("late", command.Config{})).
			WithServices(services.New(service.Config{Slug: "late"})).
			WithSettings(extraSettings{}).
			WithAddon(addon.New("late")).
			WithBrand(&branding.Builder{}).
			WithExitAction(func(*session.Context, int) error { tr.add("late"); return nil })
	}
	noop()
	testutils.Equal(t, "do,exit", tr.joined())
}

func TestRunNilCommand(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.WithCommands(nil)
	m.Run()
	testutils.Equal(t, "do,exit", tr.joined())
}

// Nil actions are configuration errors; the application does not run.
func TestRunNilActions(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(nil)
	m.Before(nil).BeforeAlways(nil).AfterAlways(nil).AfterFailure(nil).AfterSuccess(nil).Setup(nil).WithExitAction(nil)
	m.Run()
	testutils.Equal(t, "", tr.joined())
}

// A panic raised while the application is configured (here by a nil option)
// is recovered by Run: the command does not run and the process survives.
func TestRunNilOptionPanicIsRecovered(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.WithOptions(nil)
	captureStdout(t, m.Run) // the recovered stack trace is printed
	testutils.Equal(t, "", tr.joined())
}

func TestRunNilService(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.WithServices(nil)
	m.Run()
	testutils.Equal(t, "exit", tr.joined())
	testutils.Equal(t, 1, tr.exitCode())
}
