// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package initializer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/goutils"
	"github.com/happy-sdk/happy/pkg/fsutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/cli/cmd/config"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/instance"
	"github.com/happy-sdk/happy/sdk/session"
)

// defaults holds the default values for the application.
// until settings profile is loaded.
type defaults struct {
	configDisabled            bool
	slug                      string
	identifier                string
	configDefaultProfile      string
	configAdditionalProfiles  []string
	configAllowCustomProfiles bool
	configEnableProfileDevel  bool
	cliMainMinArgs            uint
	cliMainMaxArgs            uint
	cliWithConfigCmd          bool
	cliWithGlobalFlags        bool
	develAllowProd            bool
}

// initialize sets up the application logger, options, settings, and root command.
// and other minimal configurations required for the application configuration.
func (init *Initializer) initialize() {
	// Setup options and settings
	if err := init.initSettingsAndOpts(); err != nil {
		init.error(err)
		return
	}

	init.log.Debug(init.defaults.slug,
		slog.String("version", init.opts.Get("app.version").String()))

	// Set the application paths
	if err := init.initBasePaths(); err != nil {
		init.error(err)
		return
	}

	// Setup root command
	if err := init.initRootCommand(); err != nil {
		init.error(err)
		return
	}
}

func (init *Initializer) initSettingsAndOpts() (err error) {

	_ = init.log.LogDepth(1, logging.LevelHappy, "initializing application options and settings")

	if init.settings == nil {
		err = fmt.Errorf("%w: settings is <nil>", Error)
		return
	}

	// Load settings blueprint
	if init.settingsb, err = init.settings.Blueprint(); err != nil {
		return
	}

	// Load defaults before profile is loaded
	configDisabledSpec, err := init.settingsb.GetSpec("app.profiles.disabled")
	if err != nil {
		return err
	}
	slugSpec, err := init.settingsb.GetSpec("app.slug")
	if err != nil {
		return err
	}
	identifierSpec, err := init.settingsb.GetSpec("app.identifier")
	if err != nil {
		return err
	}
	configDefaultProfileSpec, err := init.settingsb.GetSpec("app.profiles.default")
	if err != nil {
		return err
	}
	configAdditionalProfilesSpec, err := init.settingsb.GetSpec("app.profiles.additional")
	if err != nil {
		return err
	}
	configAllowCustomProfilesSpec, err := init.settingsb.GetSpec("app.profiles.allow_custom")
	if err != nil {
		return err
	}
	configEnableProfileDevelSpec, err := init.settingsb.GetSpec("app.profiles.enable_devel")
	if err != nil {
		return err
	}
	cliMainMinArgsSpec, err := init.settingsb.GetSpec("app.cli.main_min_args")
	if err != nil {
		return err
	}
	cliMainMinArgs, err := strconv.ParseUint(cliMainMinArgsSpec.Value, 10, 64)
	if err != nil {
		return err
	}
	cliMainMaxArgsSpec, err := init.settingsb.GetSpec("app.cli.main_max_args")
	if err != nil {
		return err
	}
	cliMainMaxArgs, err := strconv.ParseUint(cliMainMaxArgsSpec.Value, 10, 64)
	if err != nil {
		return err
	}
	cliWithConfigCmdSpec, err := init.settingsb.GetSpec("app.cli.with_config_cmd")
	if err != nil {
		return err
	}
	cliWithGlobalFlagsSpec, err := init.settingsb.GetSpec("app.cli.with_global_flags")
	if err != nil {
		return err
	}
	develAllowProdSpec, err := init.settingsb.GetSpec("app.devel.allow_prod")
	if err != nil {
		return err
	}

	init.defaults.configDisabled = configDisabledSpec.Value == "true"
	init.defaults.slug = slugSpec.Value
	init.defaults.identifier = identifierSpec.Value
	init.defaults.cliMainMinArgs = uint(cliMainMinArgs)
	init.defaults.cliMainMaxArgs = uint(cliMainMaxArgs)
	init.defaults.cliWithConfigCmd = cliWithConfigCmdSpec.Value == "true"
	init.defaults.cliWithGlobalFlags = cliWithGlobalFlagsSpec.Value == "true"
	init.defaults.develAllowProd = develAllowProdSpec.Value == "true"

	if init.defaults.configDisabled {
		init.defaults.configDefaultProfile = configDefaultProfileSpec.Default
		if len(configAdditionalProfilesSpec.Default) > 0 {
			init.defaults.configAdditionalProfiles = strings.Split(configAdditionalProfilesSpec.Default, "|")
		}
	} else {
		init.defaults.configDefaultProfile = configDefaultProfileSpec.Value
		if len(configAdditionalProfilesSpec.Value) > 0 {
			init.defaults.configAdditionalProfiles = strings.Split(configAdditionalProfilesSpec.Value, "|")
		}
		init.defaults.configAllowCustomProfiles = configAllowCustomProfilesSpec.Value == "true"
		init.defaults.configEnableProfileDevel = configEnableProfileDevelSpec.Value == "true"
	}

	var (
		module string
		addr   *address.Address
		ver    = version.Current()
	)

	addr, err = address.Current()
	if err != nil {
		return err
	}

	module = addr.Module()

	if len(init.defaults.slug) == 0 {
		if testing.Testing() {
			addr, err = address.CurrentForDepth(2)
			if err != nil {
				return err
			}

			init.defaults.slug = addr.Instance()

			module = addr.Module()
			init.defaults.identifier = addr.ReverseDNS()
		} else {
			init.defaults.slug = path.Base(module)
		}
		if err := init.settingsb.SetDefaultFromString("app.slug", init.defaults.slug); err != nil {
			return err
		}
	} else {
		// The slug only needs to be a valid address element; the module
		// and reverse DNS of the application address are kept.
		if _, err = addr.Parse(init.defaults.slug); err != nil {
			return err
		}
	}

	if len(init.defaults.identifier) == 0 {
		init.defaults.identifier = addr.ReverseDNS()
		if len(init.defaults.identifier) == 0 {
			return fmt.Errorf("could not find app.identifier")
		}
	}

	if err := init.settingsb.SetDefaultFromString("app.identifier", init.defaults.identifier); err != nil {
		return err
	}

	if err := slugSpec.ValidateValue(init.defaults.slug); err != nil {
		return err
	}

	if err := init.settingsb.SetDefaultFromString("app.copyright_since", fmt.Sprint(time.Now().Year())); err != nil {
		return err
	}

	binaryName := filepath.Base(os.Args[0]) + filepath.Ext(os.Args[0])
	if testing.Testing() {
		binaryName = "testing"
	}

	optSpecs := []*options.OptionSpec{
		options.NewOption("app.is_devel", goutils.IsGoRun()).
			Description("Is application in development mode").
			Flags(options.Once),
		options.NewOption("app.cli.binary_name", binaryName).
			Description("Application binary name").
			Flags(options.ReadOnly),
		options.NewOption("app.version", ver.String()).
			Description("Application version").
			Flags(options.ReadOnly),
		options.NewOption("app.module", module).
			Description("Application module").
			Flags(options.ReadOnly),
		options.NewOption("app.address", addr.String()).
			Description("Application address").
			Flags(options.ReadOnly),
		options.NewOption("app.pid", init.pid).
			Description("Application process id").
			Flags(options.ReadOnly),
		options.NewOption("app.instance.id", instance.NewID()).
			Description("Application instance id").
			Flags(options.ReadOnly),
		options.NewOption("app.fs.path.wd", "").
			Description("Current working directory").
			Flags(options.Mutable),
		options.NewOption("app.fs.path.home", "").
			Description("Current user home directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.tmp", "").
			Description("Runtime tmp directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.run", "").
			Description("Runtime directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.run", "").
			Description("Profile runtime directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.cache", "").
			Description("Application shared cache directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.cache", "").
			Description("Application profile cache directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.data", "").
			Description("Applciation shared persistent data directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.data", "").
			Description("Profile-specific persistent data").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.backups", "").
			Description("Profile-specific persistent data backups").
			Flags(options.Once),
		options.NewOption("app.fs.path.state", "").
			Description("Applciation shared state data").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.state", "").
			Description("Profile-specific state, e.g., logs").
			Flags(options.Once),
		options.NewOption("app.fs.path.logs", "").
			Description("Shared logs").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.logs", "").
			Description("Profile-specific logs").
			Flags(options.Once),
		options.NewOption("app.fs.path.config", "").
			Description("Application configuration directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.pids", "").
			Description("Application pids directory").
			Flags(options.Once),
		options.NewOption("app.fs.path.profile.config", "").
			Description("Base directory of loaded profile").
			Flags(options.Once),
		options.NewOption("app.main.exec.x", "").
			Description("-x flag is set to print all commands as executed").
			Flags(options.Once),
		options.NewOption("app.profile.name", init.defaults.configDefaultProfile).
			Description("Name of current settings profile").
			Flags(options.Once),
		options.NewOption("app.firstrun", false).
			Description("Application first run detected").
			Flags(options.Once),
		options.NewOption("app.os.user.uid", os.Geteuid()).
			Description("Geteuid returns the numeric effective user id of the caller running the app").
			Flags(options.ReadOnly),
		options.NewOption("app.os.user.gid", os.Getegid()).
			Description("Getegid returns the numeric effective group id of the caller running the app").
			Flags(options.ReadOnly),
	}

	init.opts, err = options.New("app", optSpecs...)
	return err
}

// isolatedPaths reports whether config and cache are kept under the temporary
// directory instead of the user's real directories. It is true while testing
// so that tests never touch the developer's profiles.
var isolatedPaths = testing.Testing

// degradable reports whether err only means that a location can not be used
// (missing, read-only or inaccessible, for example under systemd
// ProtectSystem=strict). Such errors must not stop applications that do not
// need to write there. An unsafe directory is never degradable.
func degradable(err error) bool {
	if err == nil || errors.Is(err, fsutils.ErrUnsafeDir) {
		return false
	}
	return errors.Is(err, fs.ErrPermission) ||
		errors.Is(err, fs.ErrNotExist) ||
		errors.Is(err, syscall.EROFS) ||
		errors.Is(err, syscall.ENOTDIR)
}

// mkdirTolerant creates path. When the location can not be used it logs the
// reason and carries on, the failure then surfaces only if something
// really writes there.
func (init *Initializer) mkdirTolerant(msg, path string, perm fs.FileMode) error {
	err := init.utilMkdir(msg, path, perm)
	if err == nil || !degradable(err) {
		return err
	}
	init.log.Log(context.Background(), logging.LevelNotice.Level(),
		"directory not available, continuing without it",
		slog.String("dir", path), slog.String("err", err.Error()))
	return nil
}

// initTempDir creates the instance temp directory. A directory under the
// shared system temp dir is private to the user; when that is not writable
// the runtime directory is used.
func (init *Initializer) initTempDir(runDir, instanceID string) (string, error) {
	slug := init.defaults.slug
	instance := fmt.Sprintf("instance-%s", instanceID)

	primary := filepath.Join(fsutils.UserTempDir(slug), instance)
	var err error
	if err = fsutils.EnsurePrivateDir(filepath.Dir(primary)); err == nil {
		err = init.utilMkdir("create tmp directory", primary, 0700)
	}
	if err == nil {
		return primary, nil
	}
	if !degradable(err) {
		return "", err
	}

	fallback := filepath.Join(runDir, "tmp", instance)
	if ferr := init.utilMkdir("create tmp directory", fallback, 0700); ferr == nil {
		return fallback, nil
	} else if !degradable(ferr) {
		return "", ferr
	}
	init.log.Log(context.Background(), logging.LevelNotice.Level(),
		"no writable temporary directory, continuing without it",
		slog.String("dir", primary), slog.String("err", err.Error()))
	return primary, nil
}

func (init *Initializer) initBasePaths() error {
	_ = init.log.LogDepth(1, logging.LevelHappy, "initializing base paths")
	if len(init.defaults.slug) == 0 {
		return fmt.Errorf("%w: can not configure paths slug is empty", Error)
	}
	slug := init.defaults.slug

	// User home, may be unknown or read-only for service accounts.
	userHomeDir, _ := os.UserHomeDir()
	if err := init.opts.Set("app.fs.path.home", userHomeDir); err != nil {
		return err
	}

	// Working directory
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := init.opts.Set("app.fs.path.wd", wd); err != nil {
		return err
	}

	instanceID := init.opts.Get("app.instance.id").String()

	// Runtime directory. In the shared temp dir fallback it is created
	// with ownership checks so another user can not pre-create or symlink it.
	runDir := fsutils.UserRuntimeDir(slug)
	if runDir == fsutils.UserTempDir(slug) {
		if err := fsutils.EnsurePrivateDir(runDir); err != nil {
			if !degradable(err) {
				return fmt.Errorf("%w: runtime directory: %w", Error, err)
			}
			init.log.Log(context.Background(), logging.LevelNotice.Level(),
				"runtime directory not available, continuing without it",
				slog.String("dir", runDir), slog.String("err", err.Error()))
		}
	} else if err := init.mkdirTolerant("create runtime directory", runDir, 0700); err != nil {
		return err
	}
	if err := init.opts.Set("app.fs.path.run", runDir); err != nil {
		return err
	}

	// Temp directory
	tempDir, err := init.initTempDir(runDir, instanceID)
	if err != nil {
		return fmt.Errorf("%w: temp directory: %w", Error, err)
	}
	if err := init.utilWriteFile("create tmp deletion control file", filepath.Join(tempDir, ".control"), []byte(instanceID), 0600); err != nil {
		if !degradable(err) {
			return err
		}
		init.log.Log(context.Background(), logging.LevelNotice.Level(),
			"temp directory not writable", slog.String("dir", tempDir), slog.String("err", err.Error()))
	}
	if err := init.opts.Set("app.fs.path.tmp", tempDir); err != nil {
		return err
	}

	// Data and state directories. Without any usable location (no home,
	// no service manager directory) fall back to the runtime directory so
	// paths are never relative to the working directory.
	dataDir := fsutils.UserDataDir(slug)
	if dataDir == "" {
		dataDir = filepath.Join(runDir, "data")
	}
	if err := init.opts.Set("app.fs.path.data", dataDir); err != nil {
		return err
	}

	stateDir := fsutils.UserStateDir(slug)
	if stateDir == "" {
		stateDir = filepath.Join(runDir, "state")
	}
	if err := init.opts.Set("app.fs.path.state", stateDir); err != nil {
		return err
	}

	logsDir := fsutils.UserLogsDir()
	if logsDir == "" {
		logsDir = filepath.Join(stateDir, "logs")
	}
	if err := init.opts.Set("app.fs.path.logs", logsDir); err != nil {
		return err
	}

	// config dir
	var appConfigDir string
	if isolatedPaths() {
		appConfigDir = filepath.Join(init.opts.Get("app.fs.path.tmp").String(), "config")
	} else {
		appConfigDir = fsutils.UserConfigDir(slug)
		if appConfigDir == "" {
			// No home: keep config next to the state of the service.
			appConfigDir = filepath.Join(stateDir, "config")
		}
	}

	_, err = os.Stat(appConfigDir)
	if errors.Is(err, fs.ErrNotExist) && !init.defaults.configDisabled {
		if err := init.mkdirTolerant("create config dir", appConfigDir, 0700); err != nil {
			return err
		}
	}

	if init.defaults.configDisabled {
		pidsDir := filepath.Join(runDir, "pids")
		_, err = os.Stat(pidsDir)
		if errors.Is(err, fs.ErrNotExist) {
			if err := init.mkdirTolerant("create tmp pids dir", pidsDir, 0750); err != nil {
				return err
			}
		}
		if err := init.opts.Set("app.fs.path.pids", pidsDir); err != nil {
			return err
		}
	}

	// User cache directory
	var userCacheDir string
	if isolatedPaths() {
		userCacheDir = filepath.Join(init.opts.Get("app.fs.path.tmp").String(), "cache")
	} else {
		userCacheDir = fsutils.UserCacheDir(slug)
		if userCacheDir == "" {
			userCacheDir = filepath.Join(runDir, "cache")
		}
	}
	if err := init.opts.Set("app.fs.path.cache", userCacheDir); err != nil {
		return err
	}

	// The config location is also needed when persistent configuration is
	// disabled: the single runtime profile is resolved relative to it, but
	// nothing is created there.
	if err := init.opts.Set("app.fs.path.config", appConfigDir); err != nil {
		return err
	}
	if !init.defaults.configDisabled {
		pidsDir := filepath.Join(stateDir, "pids")
		_, err = os.Stat(pidsDir)
		if errors.Is(err, fs.ErrNotExist) {
			if err := init.mkdirTolerant("create pids dir", pidsDir, 0700); err != nil {
				return err
			}
		}

		if err := init.opts.Set("app.fs.path.pids", pidsDir); err != nil {
			return err
		}

		// Define default profile to load
		deafaultProfileFile := filepath.Join(appConfigDir, ".default.profile")
		if _, err = os.Stat(deafaultProfileFile); err == nil {
			deafaultProfileData, err := os.ReadFile(deafaultProfileFile)
			if err != nil {
				return fmt.Errorf("failed to read default profile file: %w", err)
			}
			profileName := strings.TrimSpace(string(deafaultProfileData))
			if len(profileName) == 0 {
				return fmt.Errorf("default profile file is empty")
			}
			if err := init.settingsb.SetDefaultFromString("app.profiles.default", profileName); err != nil {
				return err
			}
			// app.profile.name is Once; it is set when the profile is
			// resolved, after the --profile flag is known.
			init.defaultProfileFile = profileName
		}
	}

	// Add an exit function to delete tmp dir
	init.rt.WithExitAction(func(sess *session.Context, code int) error {
		if tempDir == "" {
			return fmt.Errorf("%w: missing temp dir path", Error)
		}
		if stat, err := os.Stat(tempDir); err == nil {
			if stat.IsDir() {
				ctrlfile := filepath.Join(tempDir, ".control")
				if _, err := os.Stat(ctrlfile); err == nil {
					if err := os.RemoveAll(tempDir); err != nil {
						return fmt.Errorf("failed to delete temp dir %s: %w", tempDir, err)
					} else {
						if sess != nil {
							sess.Log().Log(sess.Context(), logging.LevelHappy.Level(), "successfully deleted temp dir", slog.String("dir", tempDir))
						}
					}
				}
			}
		}

		return nil
	})

	return nil
}

func (init *Initializer) initRootCommand() error {
	_ = init.log.LogDepth(1, logging.LevelHappy, "initializing root command", slog.String("bin", init.opts.Get("app.cli.binary_name").String()))

	// Normalize os.Args
	var osargs []string
	for _, arg := range os.Args {
		if strings.HasPrefix(arg, "-test.") {
			continue
		}
		osargs = append(osargs, arg)
	}

	binName := init.opts.Get("app.cli.binary_name").String()
	if binName == "" {
		return fmt.Errorf("%w: unable to determine bin name", Error)
	}

	osargs[0] = binName
	init.cliArgs = osargs

	// Create root command
	root := command.New(binName,
		command.Config{
			MinArgs: settings.Uint(init.defaults.cliMainMinArgs),
			MaxArgs: settings.Uint(init.defaults.cliMainMaxArgs),
		})

	if init.defaults.cliWithGlobalFlags {
		root.WithFlags(
			cli.FlagVersion,
			cli.FlagHelp,
			cli.FlagX,
			cli.FlagSystemDebug,
			cli.FlagDebug,
			cli.FlagVerbose,
		)
	}

	if !init.defaults.configDisabled &&
		(init.defaults.configAllowCustomProfiles || len(init.defaults.configAdditionalProfiles) > 0) {
		root.WithFlags(varflag.StringFunc("profile", init.defaults.configDefaultProfile, "session profile to be used"))
	}

	if !init.defaults.cliWithGlobalFlags && init.defaults.develAllowProd {
		if isDevel, err := init.opts.Get("app.is_devel").Value().Bool(); err != nil {
		} else if isDevel {
			root.WithFlags(cli.FlagXProd)
		}
	}

	if init.defaults.cliWithConfigCmd {
		root.WithSubCommands(config.Command(config.DefaultCommandConfig()))
	}

	init.main = root
	return nil
}
