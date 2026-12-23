// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/devel"
	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	develprojects "github.com/happy-sdk/happy/addons/devel/projects"
	"github.com/happy-sdk/happy/addons/l10n"
	"github.com/happy-sdk/happy/addons/mcp"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/pkg/branding"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/cli/cmd/config"
	"github.com/happy-sdk/happy/sdk/session"
)

func main() {
	newApp(&state{}).Run()
}

// workspaceConfig returns the configuration of the workspace addon used by
// happyctl: a Go module that depends on happy is a project, and the discovery
// settings saved under the devel addon keep applying.
func workspaceConfig() workspace.Config {
	return workspace.Config{
		Settings: workspace.Settings{
			Projects: projects.Settings{
				SearchPathIgnore: []string{
					"**/.Trash*",
					"**/vendor/*",
					"**/node_modules/*",
					"**/tmp/*",
					"**/.git/*",
				},
			},
		},
		// Turning a directory of existing checkouts into a workspace stays possible.
		AllowNonEmptyInit:  true,
		ProjectDetector:    devel.ProjectDetector,
		ProjectExtensions:  projectExtensions(),
		LegacyProjectsKeys: develprojects.LegacyKeyPrefix,
	}
}

// projectExtensions returns the sections of the project file besides the
// core ones: those of devel and the one of l10n.
func projectExtensions() []wsfile.Extension {
	return append(pipeline.ProjectExtensions(workspace.DefaultMetaDir), l10n.ProjectExtension())
}

// appSettings returns the application settings of happyctl.
func appSettings() *happy.Settings {
	return &happy.Settings{
		Name:           "Happy SDK",
		Slug:           "happyctl",
		Description:    "Happy Prototyping Framework and SDK",
		License:        "Apache-2.0",
		CopyrightBy:    "The Happy Authors",
		CopyrightSince: 2025,
		Profiles: happy.ProfileSettings{
			AllowCustom: true,
		},
		I18n: happy.I18nSettings{
			Language: "en",
		},
		CLI: happy.CliSettings{
			WithGlobalFlags:      true,
			HideDisabledCommands: false,
		},
		Logging: happy.LoggingSettings{
			WithSource: true,
		},
		Instance: happy.InstanceSettings{},
	}
}

// configCommandConfig returns the configuration of the config command,
// hiding keys that must not be changed through happyctl.
func configCommandConfig() config.CommandConfig {
	cnf := config.DefaultCommandConfig()
	cnf.DisableKeys = []string{
		"app.cli.hide_disabled_commands",
		"app.cli.main_max_args",
		"app.cli.main_min_args",
		"app.cli.with_config_cmd",
		"app.cli.with_global_flags",
		"app.devel.allow_prod",
		"app.i18n.supported",
		"app.instance.max",
		"app.logging.no_slog_default",
		"app.profiles.additional",
		"app.profiles.disabled",
		"app.profiles.enable_devel",
		"app.engine.throttle_ticks",
		"app.services.cron_on_service_start",
		// Options
		"app.firstrun",
		"app.is_devel",
		"app.main.exec.x",
	}
	return cnf
}

// newApp builds the happyctl application without running it.
func newApp(s *state) *app.Main {
	brand := branding.New(branding.Info{
		Name:    "Happy Theme",
		Slug:    "happy-theme",
		Version: "v1.0.0",
	})
	a := happy.New(appSettings())

	a.AddInfo("The Happy CLI is an command-line tool designed to streamline management of Happy SDK-based projects. It simplifies project initialization, configuration, addon management, and release processes for single projects and monorepos. Additionally, it supports defining and running project-wide tasks to enhance development efficiency.")

	a.WithBrand(brand)

	ws, err := workspace.New(workspaceConfig())
	if err != nil {
		panic(err)
	}

	s.options = project.Options{
		Finder:     ws.Finder(),
		MetaDir:    ws.MetaDir(),
		Extensions: ws.ProjectRegistry().Extensions(),
	}

	a.WithAddons(
		devel.Addon(devel.Settings{}),
		ws.Addon(),
		l10n.Addon(),
		mcp.Addon(),
	)

	a.WithFlags(
		cli.NewStringFlag("wd", ".", "Working directory"),
	)

	a.WithCommands(
		config.Command(configCommandConfig()),
		s.cmdProjectInfo(),
		s.cmdProjectLint(),
		s.cmdProjectRelease(),
		s.cmdProjectTest(),
	)

	a.BeforeAlways(s.beforeAlways)

	return a
}

// beforeAlways applies the --wd flag and discovers the project to work on.
func (s *state) beforeAlways(sess *session.Context, args action.Args) error {
	if args.Flag("wd").Present() {
		wd, err := absWorkDir(args.Flag("wd").String())
		if err != nil {
			return err
		}

		if err := sess.Opts().Set("app.fs.path.wd", wd); err != nil {
			return err
		}
	}

	return s.discover(sess, sess.Get("app.fs.path.wd").String())
}

type state struct {
	mu  sync.RWMutex
	prj *pipeline.Project

	dir     string
	found   bool
	openErr error // why the project found at dir could not be opened

	// options names the project file and the meta directory, as the
	// workspace addon is configured. The zero value is the defaults of devel.
	options project.Options
	// openProject opens the project at dir. nil means pipeline.Open with
	// options.
	openProject func(sess *session.Context, dir string) (*pipeline.Project, error)
	// release runs the release. nil means prj.Release.
	release func(sess *session.Context, prj *pipeline.Project, allowDirty, skipRemoteChecks bool) error
}

// finder returns the finder of the options, or the one of devel when the
// options name none.
func (s *state) finder() project.Finder {
	if s.options.Finder.File == "" && s.options.Finder.Detector == nil {
		return pipeline.DefaultFinder()
	}
	return s.options.Finder
}

func (s *state) Project() (*pipeline.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.prj == nil {
		if s.openErr != nil {
			return nil, fmt.Errorf("%w: %w", pipeline.ErrOpeningProject, s.openErr)
		}
		return nil, pipeline.ErrOpeningProject
	}
	return s.prj, nil
}

func (s *state) Found() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.found
}

func (s *state) markFound(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.dir = dir
	s.found = true
}

func (s *state) open(sess *session.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.found {
		openFn := s.openProject
		if openFn == nil {
			opts := s.options
			openFn = func(sess *session.Context, dir string) (*pipeline.Project, error) {
				return pipeline.Open(sess, dir, opts)
			}
		}
		prj, err := openFn(sess, s.dir)
		if err != nil {
			s.openErr = err
			return err
		}
		s.prj = prj
		s.openErr = nil
		return nil
	}
	return pipeline.ErrOpeningProject
}

// discover looks for a project from wd and, when one is found, opens it.
// Neither not finding a project nor failing to open one is an error here:
// commands that need a project gate themselves via Disable and report the
// cause, so project-independent commands keep working.
func (s *state) discover(sess *session.Context, wd string) error {
	dir, found, err := s.finder().FindProjectDir(wd)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	s.markFound(dir)
	_ = s.open(sess) // the error is kept in s.openErr
	return nil
}

// absWorkDir resolves the --wd value to an absolute path of an existing directory.
func absWorkDir(raw string) (string, error) {
	wd, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if err := checkWorkDir(wd); err != nil {
		return "", err
	}
	return wd, nil
}

// checkWorkDir returns an error unless dir is an existing directory.
func checkWorkDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("invalid --wd: %w", err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("invalid --wd: %s is not a directory", dir)
	}
	return nil
}

// disableUnlessProject is the shared first check of project command Disable
// funcs. It must run before any call to Project().
func (s *state) disableUnlessProject() error {
	s.mu.RLock()
	openErr := s.openErr
	s.mu.RUnlock()
	if openErr != nil {
		return fmt.Errorf("%w: cannot open project: %w", pipeline.Error, openErr)
	}
	if !s.Found() {
		return fmt.Errorf("%w: not inside a happy project (no project found from the working directory)", pipeline.Error)
	}
	return nil
}

// requireGo returns an error naming the missing go toolchain.
func requireGo() error {
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("go toolchain not found in PATH: %w", err)
	}
	return nil
}
