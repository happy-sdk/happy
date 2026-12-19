// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/cmd/config"
	"github.com/happy-sdk/happy/sdk/session"
)

// cfgRule is the item of the structured list setting.
type cfgRule struct {
	Name    settings.String `key:"name" id:"true" desc:"rule name"`
	Version settings.String `key:"version" default:"latest" mutation:"mutable" desc:"rule version"`
	Token   settings.String `key:"token" secret:"true" mutation:"mutable" desc:"access token"`
	Origin  settings.String `key:"origin" default:"local" mutation:"immutable" desc:"rule origin"`
	Uses    settings.Int    `key:"uses" default:"0" mutation:"mutable" desc:"use count"`
}

// cfgSettings is the application settings the config command works on.
type cfgSettings struct {
	Name   settings.String                `key:"cfg.name,save" default:"alice" mutation:"mutable" desc:"a name"`
	Count  settings.Int                   `key:"cfg.count,save" default:"1" mutation:"mutable" desc:"a count"`
	Once   settings.String                `key:"cfg.once,save" default:"first" mutation:"once"`
	Fixed  settings.String                `key:"cfg.fixed,save" default:"fix" mutation:"mutable"`
	Locked settings.String                `key:"cfg.locked" default:"locked"`
	Token  settings.String                `key:"cfg.token,save" default:"tok-default" mutation:"mutable" secret:"true"`
	Pass   settings.String                `key:"cfg.pass,save" default:"pass-default" mutation:"mutable"`
	List   settings.StringSlice           `key:"cfg.list,save" mutation:"mutable"`
	Hidden settings.String                `key:"cfg.hidden,save" default:"hid" mutation:"mutable"`
	Off    settings.String                `key:"cfg.off,save" default:"off" mutation:"mutable"`
	Rules  settings.List[cfgRule]         `key:"cfg.rules,save" mutation:"mutable" desc:"dependency rules"`
	Tags   settings.List[settings.String] `key:"cfg.tags,save" mutation:"mutable"`
}

func (s cfgSettings) Blueprint() (*settings.Blueprint, error) {
	b, err := settings.New(s)
	if err != nil {
		return nil, err
	}
	b.AddValidator("cfg.count", "count", func(s settings.Setting) error {
		if s.Value().String() == "13" {
			return os.ErrInvalid
		}
		return nil
	})
	return b, nil
}

// result is what one run of the application left behind.
type result struct {
	out    string
	log    string
	code   int
	exited bool
	saved  bool // the command reported a successful save
	// saved is the content of the profile preferences file after the run
	// ("" when it does not exist), as key=value lines.
	prefs map[string]string
	// prefsErr is set when the preferences file could not be read or decoded.
	prefsErr error
}

// saveWatcher collects the application log and snapshots the preferences file
// whenever the command reports that it saved it.
type saveWatcher struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	path     string
	prefs    map[string]string
	prefsErr error
	saved    bool
}

func (w *saveWatcher) setPath(p string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.path = p
}

func (w *saveWatcher) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	if bytes.Contains(p, []byte("saved profile")) {
		w.prefs, w.prefsErr = readPrefs(w.path)
		w.saved = true
	}
	return len(p), nil
}

// hooks run inside the application around the command.
type hooks struct {
	pre func(sess *session.Context) error
}

// readPrefs decodes a saved profile.preferences file into its entries.
func readPrefs(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var prefs settings.Preferences
	if err := prefs.GobDecode(data); err != nil {
		return nil, err
	}
	out := make(map[string]string)
	for _, k := range prefs.Keys() {
		v, _ := prefs.Value(k)
		out[k] = v.String()
		if str, ok := v.StringValue(); ok {
			out[k] = str
		} else {
			// structured values are marked, so a list differs from its text
			out["kind:"+k] = v.Kind().String()
		}
	}
	if len(data) > 0 {
		out["version"] = prefs.SchemaVersion().String()
	}
	return out, nil
}

// env is an isolated application home shared by consecutive runs.
type env struct {
	t    *testing.T
	home string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_CACHE_HOME", home+"/cache")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("XDG_DATA_HOME", home+"/data")
	return &env{t: t, home: home}
}

// run starts the application with cnf and args and returns what it printed.
func (e *env) run(cnf config.CommandConfig, h hooks, args ...string) result {
	e.t.Helper()
	prev := os.Args
	os.Args = append([]string{"prog"}, args...)
	defer func() { os.Args = prev }()

	appSettings := &happy.Settings{Name: "T", Slug: "cfg-test", Logging: happy.LoggingSettings{Level: logging.LevelHappy}}
	appSettings.CLI.WithGlobalFlags = true // --help
	app := happy.New(appSettings, cfgSettings{})
	// The command logs "saved profile" right after it wrote the preferences
	// and the application removes its temporary profile directory on exit,
	// so the file is read from the log write.
	var res result
	logbuf := &saveWatcher{}
	lc := logging.DefaultConfig()
	lc.NoTimestamp = true
	lc.Level = logging.LevelHappy
	app.WithLogger(logging.New(lc, logging.NewJSONAdapter(logbuf)))
	app.WithCommands(config.Command(cnf))

	app.BeforeAlways(func(sess *session.Context, _ action.Args) error {
		logbuf.setPath(filepath.Join(sess.Get("app.fs.path.profile.config").String(), "profile.preferences"))
		if h.pre != nil {
			return h.pre(sess)
		}
		return nil
	})
	app.WithExitAction(func(_ *session.Context, code int) error {
		res.code, res.exited = code, true
		return nil
	})

	oldOut := os.Stdout
	r, w, err := os.Pipe()
	if !testutils.NoError(e.t, err) {
		e.t.FailNow()
	}
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	func() {
		defer func() { os.Stdout = oldOut }()
		app.Run()
	}()
	_ = w.Close()
	res.out = <-done
	logbuf.mu.Lock()
	defer logbuf.mu.Unlock()
	res.log = logbuf.buf.String()
	res.prefs, res.prefsErr, res.saved = logbuf.prefs, logbuf.prefsErr, logbuf.saved
	return res
}
