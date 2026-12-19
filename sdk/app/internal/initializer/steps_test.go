// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package initializer_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/branding"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

type badSettings struct{}

func (badSettings) Blueprint() (*settings.Blueprint, error) {
	return nil, errors.New("blueprint exploded")
}

func TestSettingsBlueprintFailureFailsBoot(t *testing.T) {
	res := runWith(t, badSettings{}, nil, nil)
	testutils.Assert(t, !res.did, "main action must not run")
	testutils.ContainsString(t, res.logs, "blueprint exploded")
}

// a settings value without the framework keys the initializer relies on
type emptySettings struct {
	X settings.String `key:"x.y" default:"z"`
}

func (s emptySettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

func TestSettingsWithoutFrameworkKeysFailsBoot(t *testing.T) {
	res := runWith(t, emptySettings{}, nil, nil)
	testutils.Assert(t, !res.did, "main action must not run")
	testutils.ContainsString(t, res.logs, "app.profiles.disabled")
}

func TestVersionFlagExitsSuccessfully(t *testing.T) {
	res := runWith(t, &happy.Settings{}, []string{"--version"}, nil)
	testutils.Assert(t, !res.did, "main action must not run for --version")
}

func TestLoggingLevelFlags(t *testing.T) {
	for _, flag := range []string{"--system-debug", "--debug", "--verbose"} {
		t.Run(flag, func(t *testing.T) {
			res := runWith(t, &happy.Settings{CLI: happy.CliSettings{WithGlobalFlags: true}},
				[]string{flag}, nil)
			testutils.Assert(t, res.did, "main action must run: %s", res.logs)
			testutils.Equal(t, 0, res.code)
		})
	}
}

func TestUnknownFlagFailsBoot(t *testing.T) {
	res := runWith(t, &happy.Settings{CLI: happy.CliSettings{WithGlobalFlags: true}},
		[]string{"--no-such-flag"}, nil)
	testutils.Assert(t, !res.did, "main action must not run on a bad command line")
	testutils.ContainsString(t, res.logs, "no-such-flag")
}

func TestInvalidTimeLocationFailsBoot(t *testing.T) {
	res := runWith(t, &happy.Settings{DateTime: happy.DateTimeSettings{Location: "Not/AZone"}}, nil, nil)
	testutils.Assert(t, !res.did, "main action must not run")
	testutils.ContainsString(t, res.logs, "Not/AZone")
}

func TestHooksSetOnlyOnceFailBoot(t *testing.T) {
	noop := func(*session.Context, action.Args) error { return nil }
	cases := map[string]func(a *app.Main){
		"Before": func(a *app.Main) { a.Before(noop).Before(noop) },
		"BeforeAlways": func(a *app.Main) {
			a.BeforeAlways(noop).BeforeAlways(noop)
		},
		"AfterSuccess": func(a *app.Main) {
			f := func(*session.Context) error { return nil }
			a.AfterSuccess(f).AfterSuccess(f)
		},
		"AfterFailure": func(a *app.Main) {
			f := func(*session.Context, error) error { return nil }
			a.AfterFailure(f).AfterFailure(f)
		},
		"AfterAlways": func(a *app.Main) {
			f := func(*session.Context, error) error { return nil }
			a.AfterAlways(f).AfterAlways(f)
		},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			res := runWith(t, &happy.Settings{}, nil, cfg)
			testutils.Assert(t, !res.did, "main action must not run")
			testutils.ContainsString(t, res.logs, "can only be set once")
		})
	}
}

func TestMainConfigurationIsApplied(t *testing.T) {
	var (
		setup, tick atomic.Bool
		gotOpt      string
		ranCmd      bool
		flagSeen    bool
	)
	sub := command.New("sub", command.Config{})
	sub.Do(func(sess *session.Context, args action.Args) error {
		ranCmd = true
		return nil
	})
	res := runWith(t, &happy.Settings{}, []string{"sub", "--myflag"}, func(a *app.Main) {
		a.AddInfo("more info").
			Setup(func(_ *session.Context) error { setup.Store(true); return nil }).
			Tick(func(_ *session.Context, _ time.Time, _ time.Duration) error { tick.Store(true); return nil }).
			WithCommands(sub).
			WithFlags(varflag.BoolFunc("myflag", false, "my flag")).
			WithOptions(options.NewOption("custom.opt", "dflt")).
			SetOptions(*options.NewArg("custom.opt", "set")).
			WithBrand(branding.New(branding.Info{Name: "Custom", Slug: "custom", Version: "v1.0.0"})).
			BeforeAlways(func(sess *session.Context, args action.Args) error {
				gotOpt = sess.Get("custom.opt").String()
				flagSeen = args.Flag("myflag").Present()
				return nil
			})
	})
	testutils.Assert(t, ranCmd, "sub command must run: %s", res.logs)
	testutils.Equal(t, true, setup.Load())
	testutils.Equal(t, "set", gotOpt)
	testutils.Equal(t, true, flagSeen)
}

func TestUnusedOptionIsReported(t *testing.T) {
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) {
		a.SetOptions(*options.NewArg("nobody.knows", "x"))
	})
	testutils.Assert(t, res.did, "main action must run: %s", res.logs)
	testutils.ContainsString(t, res.logs, "option not used")
	testutils.ContainsString(t, res.logs, "nobody.knows")
}

func TestAddonDuplicateFailsBoot(t *testing.T) {
	mk := func() *addon.Addon {
		return addon.New("dup")
	}
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) {
		a.WithAddons(mk(), mk())
	})
	testutils.Assert(t, !res.did, "main action must not run")
}

type extraSettings struct {
	Greeting settings.String `key:"greeting" default:"hello"`
}

func (s extraSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestWithSettingsExtendsApplicationSettings(t *testing.T) {
	var got string
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) {
		a.WithSettings(extraSettings{}).
			BeforeAlways(func(sess *session.Context, _ action.Args) error {
				got = sess.Settings().Get(sess.Get("app.slug").String() + ".greeting").String()
				return nil
			})
	})
	testutils.Assert(t, res.did, "main action must run: %s", res.logs)
	testutils.Equal(t, "hello", got)
}

func TestWithSettingsConflictFailsBoot(t *testing.T) {
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) {
		a.WithSettings(extraSettings{}).WithSettings(extraSettings{})
	})
	testutils.Assert(t, !res.did, "main action must not run: %s", res.logs)
}

func TestAddonContributionsAreConfigured(t *testing.T) {
	var (
		ran   bool
		opt   string
		extra string
	)
	cmd := command.New("ping", command.Config{})
	cmd.Do(func(*session.Context, action.Args) error { ran = true; return nil })

	ad := addon.New("Probe").
		WithSettings(extraSettings{}).
		WithOptions(addon.Option("answer", 42)).
		ProvideCommands(cmd)
	res := runWith(t, &happy.Settings{}, []string{"ping"}, func(a *app.Main) {
		a.WithAddon(ad).BeforeAlways(func(sess *session.Context, _ action.Args) error {
			opt = sess.Get("probe.answer").String()
			extra = sess.Settings().Get("probe.greeting").String()
			return nil
		})
	})
	testutils.Assert(t, ran, "addon command must run: %s", res.logs)
	testutils.Equal(t, "42", opt)
	testutils.Equal(t, "hello", extra)
}

func TestAddonWithBrokenSettingsFailsBoot(t *testing.T) {
	ad := addon.New("Broken").WithSettings(badSettings{})
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) { a.WithAddon(ad) })
	testutils.Assert(t, !res.did, "main action must not run")
	testutils.ContainsString(t, res.logs, "blueprint exploded")
}

func TestConfigCommandIsAddedWhenEnabled(t *testing.T) {
	res := runWith(t, &happy.Settings{CLI: happy.CliSettings{WithConfigCmd: true}}, []string{"config"}, nil)
	testutils.Assert(t, !res.did, "main action must not run for the config command")
	testutils.Assert(t, !strings.Contains(res.logs, "level=error"), "config command must be known: %s", res.logs)
}

func TestMainArgumentLimits(t *testing.T) {
	s := &happy.Settings{CLI: happy.CliSettings{MainMaxArgs: 1}}
	res := runWith(t, s, []string{"one", "two"}, nil)
	testutils.Assert(t, !res.did, "too many arguments must fail: %s", res.logs)
	res = runWith(t, s, []string{"one"}, nil)
	testutils.Assert(t, res.did, "one argument must be accepted: %s", res.logs)
}

func TestNilHooksAreReportedAsBugs(t *testing.T) {
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) {
		a.Before(nil).BeforeAlways(nil).AfterAlways(nil).AfterFailure(nil).AfterSuccess(nil)
	})
	testutils.Assert(t, !res.did, "main action must not run: %s", res.logs)
	testutils.ContainsString(t, res.logs, "attached <nil>")
}

func TestTickAndTockAreAccepted(t *testing.T) {
	res := runWith(t, &happy.Settings{}, nil, func(a *app.Main) {
		a.Tick(func(*session.Context, time.Time, time.Duration) error { return nil }).
			Tock(func(*session.Context, time.Duration, int) error { return nil })
	})
	testutils.Assert(t, res.did, "main action must run: %s", res.logs)
	testutils.Assert(t, !strings.Contains(res.logs, "level=error"), "unexpected error: %s", res.logs)
}

type ruleItem struct {
	Name    settings.String `key:"name" id:"true"`
	Version settings.String `key:"version" default:"latest" mutation:"mutable"`
}

type listSettings struct {
	Rules settings.List[ruleItem] `key:"rules,save" mutation:"mutable"`
}

func (s listSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestSavedListLoadsOnNextRun(t *testing.T) {
	home := t.TempDir()
	var data []byte
	var path string
	first := runIn(t, home, &happy.Settings{}, nil, func(a *app.Main) {
		a.WithSettings(listSettings{}).
			BeforeAlways(func(sess *session.Context, _ action.Args) error {
				key := sess.Get("app.slug").String() + ".rules"
				if err := sess.Settings().AddItem(key, map[string]any{"name": "acme/x", "version": "2.0"}); err != nil {
					return err
				}
				if err := sess.Settings().AddItem(key, "acme/y"); err != nil {
					return err
				}
				var err error
				data, err = sess.Settings().Preferences().GobEncode()
				path = filepath.Join(sess.Get("app.fs.path.profile.config").String(), "profile.preferences")
				return err
			})
	})
	if !testutils.Assert(t, first.did, "first run must succeed: %s", first.logs) {
		return
	}
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750)) ||
		!testutils.NoError(t, os.WriteFile(path, data, 0o600)) {
		return
	}

	var version, other string
	res := runIn(t, home, &happy.Settings{}, nil, func(a *app.Main) {
		a.WithSettings(listSettings{}).
			BeforeAlways(func(sess *session.Context, _ action.Args) error {
				s := sess.Settings().Get(sess.Get("app.slug").String() + ".rules")
				if it, ok := s.Item("acme/x"); ok {
					if v, ok := it.Field("version"); ok {
						version = v.String()
					}
				}
				if it, ok := s.Item("acme/y"); ok {
					if v, ok := it.Field("version"); ok {
						other = v.String()
					}
				}
				return nil
			})
	})
	testutils.Assert(t, res.did, "second run must succeed: %s", res.logs)
	testutils.Equal(t, `"2.0"`, version)
	testutils.Equal(t, `"latest"`, other)
}
