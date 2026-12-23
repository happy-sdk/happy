// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package happy

import (
	"errors"
	"fmt"
	"sync"

	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/strings/slug"
	"golang.org/x/text/language"
)

// Settings is the configuration of a Happy application. It is the main
// configuration surface: the application passes it to New, and every field
// becomes a setting under the "app." key prefix. Fields are grouped by the
// area they configure (Engine, CLI, Profiles, DateTime, Instance, Logging,
// Services, Stats, Devel, I18n); the plain fields describe the application
// itself: name, slug, identifier, description, copyright and license.
//
// Slug is required and must be a valid slug of at most 128 characters; it is
// checked by Blueprint. Use Migrate to read values saved under a deprecated key.
// Settings is safe for concurrent use by its own methods.
type Settings struct {
	mu sync.Mutex

	// Application info
	Name           settings.String `key:"app.name" default:"Happy Prototype" desc:"Application name"`
	Slug           settings.String `key:"app.slug" default:"" desc:"Application slug"`
	Identifier     settings.String `key:"app.identifier" desc:"Application identifier"`
	Description    settings.String `key:"app.description" desc:"Application description" i18n:"true"`
	CopyrightBy    settings.String `key:"app.copyright_by" default:"Anonymous" desc:"Application author"`
	CopyrightSince settings.Uint   `key:"app.copyright_since" default:"0" desc:"Application copyright since"`
	License        settings.String `key:"app.license" default:"NOASSERTION" desc:"Application license"`

	// Application settings
	Engine   EngineSettings   `key:"app.engine"`
	CLI      CliSettings      `key:"app.cli"`
	Profiles ProfileSettings  `key:"app.profiles"`
	DateTime DateTimeSettings `key:"app.datetime"`
	Instance InstanceSettings `key:"app.instance"`
	Logging  LoggingSettings  `key:"app.logging"`
	Services ServicesSettings `key:"app.services"`
	Stats    StatsSettings    `key:"app.stats"`
	Devel    DevelSettings    `key:"app.devel"`
	I18n     I18nSettings     `key:"app.i18n"`

	migrations map[string]string
	errs       []error
}

// legacyTimestampFormatKey is the misspelled key used before v1.300.0.
const legacyTimestampFormatKey = "app.logging.timeestamp_format"

// Blueprint returns the settings blueprint of the application. It validates
// that Slug is set, is a valid slug and is at most 128 characters long, and
// applies the migrations added with Migrate, plus the built-in migration of
// the misspelled app.logging.timeestamp_format key to
// app.logging.timestamp_format (unless the caller migrates that key itself).
// Errors recorded by Migrate are returned together with the blueprint.
func (s *Settings) Blueprint() (*settings.Blueprint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := settings.New(s)
	if err != nil {
		return nil, err
	}
	const appSlug = "app.slug"
	b.AddValidator(appSlug, "", func(s settings.Setting) error {
		if s.Value().Empty() {
			return fmt.Errorf("%w: empty application slug", settings.ErrSetting)
		}
		if s.Value().Len() > 128 {
			return fmt.Errorf("%w: application slug is too long %d/128", settings.ErrSetting, s.Value().Len())
		}
		if !slug.IsValid(s.Value().String()) {
			return fmt.Errorf("%w: invalid application slug", settings.ErrSetting)
		}
		return nil
	})

	for keyfrom, keyto := range s.migrations {
		if err := b.Migrate(keyfrom, keyto); err != nil {
			s.errs = append(s.errs, err)
		}
	}
	// Saved profiles written before the key typo was fixed.
	if _, ok := s.migrations[legacyTimestampFormatKey]; !ok {
		if err := b.Migrate(legacyTimestampFormatKey, "app.logging.timestamp_format"); err != nil {
			s.errs = append(s.errs, err)
		}
	}
	return b, errors.Join(s.errs...)
}

// Migrate allows auto migrate old settings from keyfrom to keyto
// when applying preferences from deprecated keyfrom.
//
// Each keyfrom can have one target. When Migrate is called again for the same
// keyfrom, the later keyto replaces the earlier one and an error is recorded
// that Blueprint reports. It returns s for chaining.
func (s *Settings) Migrate(keyfrom, keyto string) *Settings {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.migrations == nil {
		s.migrations = make(map[string]string)
	}
	if to, ok := s.migrations[keyfrom]; ok {
		s.errs = append(s.errs, fmt.Errorf("%w: adding migration from %s to %s. from %s to %s already exists", settings.ErrSetting, keyfrom, keyto, keyfrom, to))
	}
	s.migrations[keyfrom] = keyto
	return s
}

// extended is the settings New hands to the application: the caller's
// Settings plus the extension groups, which are kept here and not in Settings.
type extended struct {
	base *Settings
	ext  []settings.Settings
}

func (e extended) Blueprint() (*settings.Blueprint, error) {
	b, err := e.base.Blueprint()
	if err != nil {
		return nil, err
	}
	for _, ext := range e.ext {
		if err := b.Extend("", ext); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// GetFallbackLanguage returns the language tag configured in I18n.Language,
// which the application uses when no other language is selected.
func (s *Settings) GetFallbackLanguage() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.I18n.Language.String()
}

// LoggingSettings configures the application logger: level, source location,
// timestamp format and whether the default slog logger is replaced.
type LoggingSettings struct {
	Level           logging.Level   `key:"level,config" default:"info" mutation:"mutable" desc:"logging level"`
	WithSource      settings.Bool   `key:"with_source,config" default:"false" mutation:"once" desc:"Show source location in log messages"`
	TimestampFormat settings.String `key:"timestamp_format,config" default:"15:04:05.000" mutation:"once" desc:"Timestamp format for log messages"`
	NoTimestamp     settings.Bool   `key:"no_timestamp,config" default:"false" mutation:"once" desc:"Do not show timestamps"`
	NoSlogDefault   settings.Bool   `key:"no_slog_default" default:"false" mutation:"once" desc:"Do not set the default slog logger"`
}

// Blueprint returns the settings blueprint of s.
func (s LoggingSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// ProfileSettings configures the user profiles of the application, that is
// the persistent per-user configuration: whether it is used at all, which
// profiles exist, the default one and the development variants.
type ProfileSettings struct {
	// Disabled is used to disable the configuration system. When set to true, the configuration
	// system is disabled and single runtime profile is used. This is useful when the application does not
	// require user configuration and only uses the default settings.
	// All settings below are ignored and set to default values when Disabled is set to true.
	Disabled    settings.Bool        `default:"false" desc:"Disabled persistent user configuration"`
	Additional  settings.StringSlice `desc:"Additional profiles provided by default."`
	Default     settings.String      `default:"default" mutation:"once" desc:"Default profile to use when no profile is specified."`
	AllowCustom settings.Bool        `default:"false" desc:"Are creation of custom profiles allowed."`

	// EnableProfileDevel enables profile development mode. This mode allows different settings
	// for development and release versions for a named profile. When this flag is set to true,
	// a profile named "default" will also have a corresponding "default-devel" profile.
	//
	// In development mode (e.g., when using `go run` or a locally compiled binary), the "-devel"
	// profile is used. In release mode, the standard profile is used.
	//
	// If application Devel.AllowProd is set to true, this behavior can be overridden by using
	// the -x-prod flag, which is added by the devel package when the AllowProd option is enabled.
	// This allows to load the standard profile even when running in development mode e.g. go run.
	EnableDevel settings.Bool `default:"false" desc:"Enable profile development mode."`
}

// Blueprint returns the settings blueprint of s.
func (s ProfileSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// Settings represents the configuration settings for internationalization.
// It provides a blueprint for configuring the default language and supported languages
// for Happy SDK Applications.
type I18nSettings struct {
	Language  settings.String      `key:"language,save" default:"en" mutation:"mutable"`
	Supported settings.StringSlice `key:"supported"`
}

// Blueprint returns the settings blueprint of s. It validates that Language
// is a parseable language tag and sets it as the current language of the
// i18n package.
func (s I18nSettings) Blueprint() (*settings.Blueprint, error) {

	b, err := settings.New(s)
	if err != nil {
		return nil, err
	}

	b.Describe("language", language.English, "Global language")
	b.Describe("supported", language.English, "Available languages")
	b.AddValidator("language", "Validate language tag", func(s settings.Setting) error {
		lang, err := language.Parse(s.String())
		if err != nil {
			return err
		}
		if err := i18n.SetLanguage(lang); err != nil && !errors.Is(err, i18n.ErrDisabled) {
			return err
		}
		return nil
	})
	return b, nil
}

// CliSettings configures the command line interface: the number of arguments
// accepted by the application main command, the config command, the default
// global flags and whether disabled commands are hidden.
type CliSettings struct {
	settings.Settings
	MainMinArgs          settings.Uint `default:"0" desc:"Minimum number of arguments for a application main"`
	MainMaxArgs          settings.Uint `default:"0" desc:"Maximum number of arguments for a application main"`
	WithConfigCmd        settings.Bool `default:"false" desc:"Add the config command in the CLI"`
	WithGlobalFlags      settings.Bool `default:"false" desc:"Add the default global flags automatically in the CLI"`
	HideDisabledCommands settings.Bool `default:"false" desc:"Hide disabled commands"`
}

// Blueprint returns the settings blueprint of s.
func (s CliSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// EngineSettings configures the engine that runs the application services
// and ticks; ThrottleTicks sets the throttle of engine ticks.
type EngineSettings struct {
	ThrottleTicks settings.Duration `key:"throttle_ticks,save" default:"1s" mutation:"once" desc:"Throttle engine ticks duration"`
}

// Blueprint returns the settings blueprint of s.
func (s *EngineSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// DateTimeSettings configures time handling of the application; Location is
// the time location used for time operations.
type DateTimeSettings struct {
	Location settings.String `key:"location,save" default:"Local" mutation:"once" desc:"The location to use for time operations."`
}

// Blueprint returns the settings blueprint of s.
func (s DateTimeSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// InstanceSettings configures how many instances of the application may run
// at the same time.
type InstanceSettings struct {
	// How many instances of the applications can be booted at the same time.
	//
	// The limit is app-wide: every process of the application that tracks
	// itself in the pids directory counts, including short CLI and hook
	// commands run beside a long-running service. Set it only when the
	// application is meant to be the sole running process; leave it 0
	// otherwise. Commands marked command.Config.Immediate skip boot, are not
	// tracked and are never refused, so status, control and hook commands
	// can run beside the service; see command.Config.Immediate for what
	// they do not get (services, engine, tick/tock). When the limit is 0 and the pids directory is missing or not
	// writable the instance runs untracked instead of failing; with a limit
	// the start is refused because it can not be enforced.
	Max settings.Uint `key:"max" default:"0" desc:"Maximum number of instances of the application that can be executed at the same time acquiring lockfile"`
}

// Blueprint returns the settings blueprint of s.
func (s InstanceSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// ServicesSettings configures the application services: the timeout of the
// service loader and whether cron jobs run when a service starts.
type ServicesSettings struct {
	LoaderTimeout  settings.Duration `key:"loader_timeout,save" default:"30s" mutation:"once" desc:"Service loader timeout"`
	RunCronOnStart settings.Bool     `key:"cron_on_service_start,save" default:"false" mutation:"once" desc:"Run cron jobs on service start"`
}

// Blueprint returns the settings blueprint of s.
func (s ServicesSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// StatsSettings configures runtime statistics; when Enabled the engine
// collects them and exposes them through the stats API.
type StatsSettings struct {
	Enabled settings.Bool `key:"enabled,save" default:"false" mutation:"once"  desc:"Enable runtime statistics"`
}

// Blueprint returns the settings blueprint of s.
func (s StatsSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// Settings for the devel module.
// These settings are used to configure the behavior of the application when user
// compiles your application from source or uses go run .
type DevelSettings struct {
	AllowProd settings.Bool `default:"false" desc:"Allow set app into production mode when running from source."`
}

// Blueprint returns the settings blueprint of s.
func (s DevelSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}
