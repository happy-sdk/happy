// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/devel"
	develprojects "github.com/happy-sdk/happy/addons/devel/projects"
	"github.com/happy-sdk/happy/addons/l10n"
	"github.com/happy-sdk/happy/addons/mcp"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/pkg/branding"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/cli/cmd/config"
)

func main() {
	newApp().Run()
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
		ProjectExtensions:  []wsfile.Extension{l10n.ProjectExtension()},
		LegacyProjectsKeys: develprojects.LegacyKeyPrefix,
	}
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
func newApp() *app.Main {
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

	develAddon, err := devel.New(ws, devel.Config{})
	if err != nil {
		panic(err)
	}

	a.WithAddons(
		develAddon.Addon(),
		ws.Addon(),
		l10n.Addon(),
		mcp.Addon(),
	)

	a.WithFlags(develAddon.WorkDirFlag())

	a.WithCommands(
		config.Command(configCommandConfig()),
	)

	a.BeforeAlways(develAddon.BeforeAlways)

	return a
}
