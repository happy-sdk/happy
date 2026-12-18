// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

// Package addon provides the Addon and Manager types used to bundle
// commands, services, settings, options, events, and a custom API into a
// single, shareable unit that an application registers via
// app.WithAddon(s).
package addon

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/strings/slug"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
)

var (
	Error = errors.New("addon")
)

// Config controls how the application treats an addon once registered.
type Config struct {
	// Slug is the unique identifier for this addon.
	Slug string
	// DiscardEvents tells application to discard all events this addon emits.
	DiscardEvents bool
	// WithoutCommands tells application to discard all commands this addon registers.
	WithoutCommands bool
	// WithoutServices tells application to discard all services this addon registers.
	WithoutServices bool
}

// Info identifies an addon: its name, slug, description, version, and the
// Go module/package it was constructed from (auto-detected by New).
type Info struct {
	Name        string
	Slug        string
	Description string
	Version     version.Version
	Module      string
}

// Option declares an option this addon accepts, with the given default
// value. Pass the result to Addon.WithOptions.
func Option(key string, dval any) *options.OptionSpec {
	return options.NewOption(key, dval)
}

// Addon bundles commands, services, settings, options, events, and an
// optional custom API into a single unit. Construct one with New, then
// configure it with the With*/Provide* builder methods before passing it
// to app.WithAddon(s); once attached to a Manager (which app.WithAddon(s)
// does internally), further configuration calls are rejected.
type Addon struct {
	mu             sync.Mutex
	info           Info
	config         Config
	settings       settings.Settings
	api            api.Provider
	registerAction action.Register

	events      []events.Event
	cmds        []*command.Command
	svcs        []*services.Service
	pendingOpts []*options.OptionSpec
	opts        *options.Spec

	errs         []error
	deprecations []string
	attached     bool
}

// addonPkgPath is this package's own import path, derived via reflect
// rather than hardcoded so it can't drift if the package is ever moved.
var addonPkgPath = reflect.TypeOf(Addon{}).PkgPath()

// New creates a new Addon. It must be called from the addon's own
// constructor function (the function an application calls to obtain the
// *Addon, e.g. a package-level Addon() func): the addon's module/package
// is auto-detected from the call stack as the first frame outside this
// package, so wrapping New in a helper defined in a different package
// (rather than calling it directly from the addon's own package) will
// misattribute the addon's module to that helper's package instead.
func New(name string) *Addon {
	addon := &Addon{
		info: Info{
			Name: name,
		},
	}
	addon.loadPackageInfo()
	return addon
}

// WithConfig sets the addon's Config, controlling how the application
// treats it once registered. A non-empty cfg.Slug overrides the
// auto-derived slug.
func (addon *Addon) WithConfig(cfg Config) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}
	addon.config = cfg
	if cfg.Slug != "" {
		addon.info.Slug = cfg.Slug
	}
	return addon
}

// WithSettings extends the application's settings with s, namespaced under
// this addon's slug.
func (addon *Addon) WithSettings(s settings.Settings) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}

	addon.settings = s
	return addon
}

// WithOptions declares the runtime options this addon accepts, namespaced
// under its slug. Use Option to build each *options.OptionSpec.
func (addon *Addon) WithOptions(opts ...*options.OptionSpec) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}
	addon.pendingOpts = opts
	return addon
}

// WithEvents registers every event this addon may emit. A nil event
// records a pending error rather than panicking; that error surfaces when
// the addon is registered.
func (addon *Addon) WithEvents(evs ...events.Event) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}

	for _, ev := range evs {
		if ev == nil {
			addon.perr(fmt.Errorf("%w: %s provided <nil> event", Error, addon.info.Name))
			continue
		}
		addon.events = append(addon.events, ev)
	}
	return addon
}

// ProvideAPI makes a custom API accessible from elsewhere in the
// application via happy.API. api must implement api.Provider, which
// (since its method is unexported) means embedding api.Provider as a
// zero-value field in your own API type -- see the api package's doc
// comment. At most one API may be provided per addon; a nil api or a
// second call both record a pending error rather than panicking.
func (addon *Addon) ProvideAPI(api api.Provider) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}

	if api == nil {
		addon.perr(fmt.Errorf("%w: %s provided <nil> API", Error, addon.info.Name))
		return addon
	}

	if addon.api != nil {
		addon.perr(fmt.Errorf("%w: %s already has an API", Error, addon.info.Name))
		return addon
	}
	addon.api = api
	return addon
}

// ProvideCommands registers the commands this addon makes available on the
// application's CLI. A nil command records a pending error rather than
// panicking.
func (addon *Addon) ProvideCommands(cmds ...*command.Command) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}
	for _, cmd := range cmds {
		if cmd == nil {
			addon.perr(fmt.Errorf("%w: %s provided <nil> command", Error, addon.info.Name))
			return addon
		}
		addon.cmds = append(addon.cmds, cmd)
	}
	return addon
}

// ProvideServices registers the background services this addon provides.
// A nil service records a pending error rather than panicking.
func (addon *Addon) ProvideServices(svcs ...*services.Service) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}
	for _, svc := range svcs {
		if svc == nil {
			addon.perr(fmt.Errorf("%w: %s provided <nil> service", Error, addon.info.Name))
			return addon
		}
		addon.svcs = append(addon.svcs, svc)
	}
	return addon
}

// OnRegister sets a callback invoked once when the addon is registered
// with the application (see Manager.Register).
func (addon *Addon) OnRegister(action action.Register) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}
	addon.registerAction = action
	return addon
}

// Deprecated allows developers to mark an addon or some of its as deprecated.
func (addon *Addon) Deprecated(msg string) *Addon {
	addon.mu.Lock()
	defer addon.mu.Unlock()

	if addon.tryConfigureAttached() {
		return addon
	}
	addon.deprecations = append(addon.deprecations, msg)
	return addon
}

func (addon *Addon) tryConfigureAttached() bool {
	if addon.attached {
		addon.perr(fmt.Errorf("%w: %s already attached", Error, addon.info.Name))
		return addon.attached
	}
	return addon.attached
}

// readBuildInfo is replaced in tests to simulate dependency build info.
var readBuildInfo = debug.ReadBuildInfo

func (addon *Addon) loadPackageInfo() {
	fnName, ok := callerOutsidePackage(addonPkgPath)
	if !ok {
		addon.perr(fmt.Errorf("%w: failed to get addon caller info", Error))
		return
	}

	lastDotIndex := strings.LastIndex(fnName, ".")
	if lastDotIndex == -1 {
		addon.info.Module = fnName
	} else {
		addon.info.Module = fnName[:lastDotIndex]
	}

	// In test mode, the path may include "_test" suffix, which we should strip.
	// if b.mode == settings.ModeTesting {
	// 	pkgPath, _, _ = strings.Cut(pkgPath, "_test")
	// }

	addon.deriveNames()

	buildInfo, ok := readBuildInfo()
	if !ok {
		addon.perr(fmt.Errorf("%w: failed to get addon build info", Error))
		return
	}
	addon.applyBuildInfo(buildInfo)
}

// deriveNames fills in Name and Slug from the addon's module path unless
// they are already set.
func (addon *Addon) deriveNames() {
	pkgName := path.Base(addon.info.Module)
	if strings.HasPrefix(pkgName, "v") {
		if _, err := strconv.Atoi(pkgName[1:]); err == nil {
			pkgName = path.Base(path.Dir(addon.info.Module))
		}
	}

	if addon.info.Name == "" {
		addon.info.Name = cases.Title(language.English).String(pkgName)
	}
	if addon.info.Slug == "" {
		addon.info.Slug = slug.Create(addon.info.Name)
	}
}

// applyBuildInfo sets info.Version from the addon's module entry in
// buildInfo.Deps. When the module is not listed (workspace or sub module of
// the main module), or its version is "devel" or unparsable, the current
// framework version is used.
func (addon *Addon) applyBuildInfo(buildInfo *debug.BuildInfo) {
	for _, dep := range buildInfo.Deps {
		if dep.Path != addon.info.Module {
			continue
		}
		v, err := version.Parse(dep.Version)
		if err != nil {
			if strings.Contains(dep.Version, "devel") {
				break
			}
			addon.perr(fmt.Errorf("%w: failed to parse addon version %q", Error, dep.Version))
			continue
		}
		addon.info.Version = v
		return
	}
	addon.info.Version = version.Current()
}

// callerOutsidePackage returns the fully-qualified function name of the
// first stack frame outside pkgPath, walking up from this function's own
// caller. This is robust to indirection within pkgPath itself (e.g. New
// calling loadPackageInfo calling this), unlike a fixed-depth
// runtime.Caller(n) call, which breaks if such an extra layer is ever
// added. It cannot see through a wrapper defined in a different package,
// since from this function's perspective that wrapper's package is
// already "outside" pkgPath -- callers must invoke New directly from the
// addon's own constructor, per New's doc comment.
func callerOutsidePackage(pkgPath string) (string, bool) {
	const maxDepth = 32
	pcs := make([]uintptr, maxDepth)
	// skip=2: skip runtime.Callers itself and this function's own frame.
	n := runtime.Callers(2, pcs)
	if n == 0 {
		return "", false
	}
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if frame.Function != "" && !strings.HasPrefix(frame.Function, pkgPath+".") {
			return frame.Function, true
		}
		if !more {
			return "", false
		}
	}
}

// add pending error
func (addon *Addon) perr(err error) {
	addon.errs = append(addon.errs, err)
}
