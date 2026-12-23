# AGENTS.md

Agent instructions for the `happy` monorepo. Org-wide rules live in the workspace
root `AGENTS.md`; this file covers what is specific to this repository and
overrides the org file where they disagree.

## Shape of the repository

A Go multi-module monorepo: 33 modules (32 in `go.work`, plus `pkg/logging/internal/bench`, which is outside it and listed in `.happy.yaml` `ignore:`), each module versioned and
released independently.

```
pkg/       generic, reusable, ZERO third-party dependencies
           (vars, settings, options, logging, i18n, tui, version, fsutils, …)
sdk/       framework internals, also zero third-party deps
           (app, session, cli, services, addon, api, events, engine, migration, stats)
happy      root package: thin facade — New(), API[T](), ServiceLoader()
lib/       reusable libraries that MAY pull third-party deps
           (taskrunner→bubbletea, scm/gitutils→go-git, changelog, tail; lib/workspace is a deprecated
           forwarder to addons/workspace/lib/wsfile)
addons/    feature bundles of commands+services (devel, l10n, mcp, workspace; devel needs workspace)
cmd/       happyctl — the org's dev tool, built from this repo
tools/     happyvet — go vet-style analyzer
```

**The zero-dependency rule in `pkg/` and `sdk/` is load-bearing.** It is why an
application built on Happy adds no transitive dependencies, and it decides which
`i18n.Embed` variant a package uses. Never add a third-party import to `pkg/**` or
`sdk/**`; if a feature needs one, it belongs in `lib/**` or `addons/**`.

**Exemption: `golang.org/x/...` modules** (`x/mod`, `x/text`, `x/sys`, `x/term`, …) count as Go
core dependencies, not third-party ones (owner decision, HAPPY-0194). `pkg/**` and `sdk/**`
may require them; do not flag them as a violation of the zero-dependency rule. Every other
module path is still third-party.

## Dependency decisions are binding

The owner decides which library is used for a purpose, and that is the only library for
that purpose in this repository. The list of decided dependencies, each with what it is
for and any note on why, is the `deps` section of the workspace and project files; read it
before you add anything. If an entry covers your need, use it. If none does, do not add a
library: file a proposal that names the need, the candidate and why nothing listed fits,
and let the owner decide. Never keep a library in a module you touch that the owner has
replaced: migrate it. This holds for every module, including tests and tools, and for
every major version of a library.

A library this repository already downloads as an indirect requirement is the first
candidate to propose. Making it a direct requirement is preferred over adding another
library for the same job, unless it is outdated or unmaintained, or a significantly better
alternative exists; say which in the proposal. Do not make it direct on your own: it has
to be listed first.

## Testing: the one thing that will fool you

`go.work` spans every module, but **`./...` never crosses a nested `go.mod`
boundary**. `go test ./...` at the repository root tests only the root module and
exits 0 while your change is broken.

```bash
cd pkg/vars && go test ./...
cd pkg/vars && go test -run TestValueBool ./...     # single test
cd pkg/i18n && go test -race -run TestManager .
```

Whole-monorepo sweep, exactly as CI runs it:

```bash
./.github/actions/go-test-monorepo-action/go-test-monorepo-action.sh false true true false
#                                          only-list ↑  race ↑ fail-fast ↑ continue-on-error ↑
```

Or through the project tool, which also grades per-module coverage:

```bash
go run ./cmd/happyctl test
go run ./cmd/happyctl lint
go run ./cmd/happyctl info                 # resolved .happy.yaml schema
go run ./cmd/happyctl l10n report -t 95    # translation gate; CI runs exactly this
```

`golangci-lint` must be on `PATH`. `happyctl` detects it with `exec.LookPath` and
**silently disables linting** when absent - a passing lint run on a machine
without it checked nothing. There is no `.golangci.yml`; policy is defaults plus
`--disable=` from `.happy.yaml` (currently none: staticcheck is enabled).

`tools/happyvet` enforces slog-style alternating key/value args on
`pkg/logging.Logger` calls. It is a `tool` directive in the root `go.mod`:

```bash
go tool happyvet ./...     # from inside a module
```

## Test conventions: assert with `pkg/devel/testutils`

Tests assert with `github.com/happy-sdk/happy/pkg/devel/testutils`, not with
hand-written `if got != want { t.Fatalf(...) }` blocks. Requiring it in a
module's `go.mod` is not a new third-party dependency (it is in this repo, and
`pkg/` zero-dependency modules may use it in tests).

**Assertions are non-fatal.** `testutils.TestingIface` is only
`Errorf`, `Name` and `Helper`, so a failed assertion records the failure via
`Errorf` and returns `false`; the test keeps running. Code after a failed
assertion still executes, so a nil dereference or index panic can follow and bury
the real failure. Guard anything that depends on the assertion:

```go
v, err := Parse(input)
if !testutils.NoError(t, err) {
	return // or t.FailNow() inside a helper
}
testutils.Equal(t, "want", v.Name) // Equal(tt, want, got): want comes first
```

- Every assertion returns `bool` (`true` = passed); use it in `if !… { return }`.
  Inside helpers called from a test, use `t.FailNow()` since `return` would only
  leave the helper.
- Argument order is `want, got`, not `got, want`.
- Available: `NoError`, `Error`, `ErrorIs`, `Equal`, `NotEqual`, `EqualAny`, `EqualAnyf`, `Assert`,
  `True`, `False`, `Nil`, `NotNil`, `Len`, `HasPrefix`, `HasSuffix`, `Contains*`,
  `IsType`, plus table helpers `NewResults`/`Results.Add`/`Results.Test`.
- `Equal`/`NotEqual` require `comparable` types; use `EqualAny` otherwise.
- Existing tests that still use `t.Fatalf` are older; convert them when touching
  them, do not copy the pattern.

## Project root detection: repository boundary

`Finder.FindProjectDir` (`addons/workspace/pkg/project`, wrapped by `devel/pkg/pipeline.FindProjectDir`) recurses to the parent and **prefers the outermost**
project directory, so that a module directory resolves to the monorepo root
rather than to itself. But `Finder.IsProjectDir(dir, all=true)` treats any git repository
as a project, so when this repository was checked out inside another git
repository - exactly what the `happy-sdk/.github` workspace does with `src/happy`
- detection escaped into the outer repository, reporting the wrong `dir.path` and
never reading this repository's `.happy.yaml`. `lint` and `test` were the damaging
cases: both call `GoModules`, which enumerates from the resolved root, so they
swept every module in every sibling checkout.

Fixed by treating a git repository root as a hard boundary that stops the ascent -
a repository nested inside another is a separate project by definition. Module
directories inside this monorepo are not repository roots, so monorepo detection
is unaffected. `TestFindProjectDirStopsAtNestedRepositoryRoot` and
`TestFindProjectDirAscendsWithinNestedRepository` pin the boundary;
`TestFindProjectDirResolvesMonorepoModuleToRepositoryRoot` pins the behaviour the
outermost-match logic exists for. Change any of it and all three should be
consulted.

Shipped in `addons/devel v1.102.0` / `cmd/happyctl v1.200.1`; older installed
binaries still misbehave in a nested checkout.

## settings vs options vs vars

Three layers that are easy to confuse, and picking the wrong one produces code
that looks right and fits badly.

- **`pkg/vars`** — typed value/variable primitives (`Value`, `Variable`, `Kind`).
  The substrate everything else is built on.
- **`pkg/settings`** — *declared* configuration schema. Structs with
  `key:"name,save"` / `default:"…"` tags implement `Blueprint()`; a `Blueprint`
  compiles to a `Schema` → `Profile` → merged user `Preferences`. Reached via
  `sess.Settings()`.
- **`pkg/options`** — *runtime* key/value options with validation, parsers,
  read-only/once flags, and sealing; keys namespaced on `Spec.Extend`. Reached via
  `sess.Opts()` / `sess.Get("app.…")`.

Settings are declared once and validated at load. Options change while the
application runs. If a value comes from a config file, it is a setting.

## `.happy.yaml` is strict, and typed

The file is parsed with `go.yaml.in/yaml/v4` into a `map[string]any`, decoded with
`Schema.Decode` against the schema in `addons/workspace/pkg/project/config.go`, and the
profile is built from it as the `project` source over the schema defaults. Two consequences:

1. **An unknown key is a hard error** for every command that needs the project
   (`info`, `lint`, `test`, `release`), not a warning. They are shown as disabled
   with the cause, and running them prints it. Project-independent commands
   (`config`, `projects`, `--help`, `--version`) keep working:
   ```
   settings: profile: unknown key "agent.mcp.enabled" (known: enabled, instructions, mcp, skills)
   ```
   Never add a key without declaring it first: `version`, `ignore`, `agent` and `git` are
   fields of `project.Config` (`addons/workspace/pkg/project/config.go`); `releaser`,
   `linter`, `tests`, `changelog` and `deps` are extension structs in
   `addons/devel/pkg/pipeline/config.go`; `l10n` is `l10n.ProjectExtension()`. Extensions
   are registered through `workspace.Config.ProjectExtensions` and an app without one
   refuses its key. `Project.loadConfig` (`addons/workspace/pkg/project/open.go`) is where
   it fails. `addons/devel/README.md` has the table of every key (type, default, owner).
2. **The tree is not flattened.** Nested groups are keys of the schema, and a list of
   objects is a `settings.List[T]` field of `project.Config` or of an extension struct. `T` is a struct of settings
   types with one field tagged `id:"true"`, which identifies an item; `merge:"union"` on a
   list of plain values merges sources by union instead of replacing. For example:
   ```go
   type rule struct {
   	Name settings.String `key:"name" id:"true" mutation:"once" desc:"rule name"`
   	Mode settings.String `key:"mode" default:"strict" mutation:"mutable"`
   }

   Rules settings.List[rule] `key:"rules,save" mutation:"mutable"`
   ```
   An item field is settable from `config` only with `mutation:"mutable"` or
   `mutation:"once"` (once: given when the item is added); without a mutation tag it
   takes only its Go default.
   Items are decoded, defaulted and validated like any other group, so an unknown key or a
   wrong type inside an item is an error naming the key. Merging two sources matches items
   by the `id` field and merges each object per field. `config add` and `config remove`
   change items, `key[id].field` addresses one. Until a field of that kind is declared in
   `project.Config` or an extension, a list of objects in `.happy.yaml` is a wrong-type error naming the
   key. See the `pkg/settings` package documentation for the full model. Structured
   configuration that is not part of the project schema belongs in its own file under
   `.happy/`, referenced by a path setting.

## Runtime model

`happy.New(*Settings)` → `*app.Main` (builder: `Do`, `Before*`, `After*`,
`WithAddons`, `WithCommands`, `WithServices`, `WithFlags`, `WithBrand`,
`Tick`/`Tock`) → `Run()`. `sdk/app/internal/initializer` assembles an
`application.Runtime`; `sdk/app/engine` drives services, events, ticks, and cron
once a blocking command runs.

Every action receives `*session.Context` - the single handle to logging,
settings, options, events, and APIs. Addons expose typed APIs retrieved with
`happy.API[*MyAPI](sess)`.

## i18n

Keys are reverse-DNS paths rooted at the registering package's import path. Each
package declares `const i18np = "com.github.happy-sdk.happy.sdk.app"` and embeds
`locales/*.json` from `init()`. Which registration function to use follows the
layering rule:

| Function | Use in | Why |
| --- | --- | --- |
| `i18n.MustEmbed` | `happy`, `sdk/**`, `pkg/**` | no third-party deps, never released broken - fail loudly at start |
| `i18n.Embed` | `lib/**`, `addons/**` | issues surface on the app's `Initialize`/`Reload` |
| `i18n.EmbedIssues` | packages usable outside a happy app | caller may never call `Initialize` |

Locale set: `en, de, et, fi, fr, nl, ru, sv`. Render with `i18n.T` / `i18n.TL` /
`i18n.PTD`. The `addons/l10n` addon provides `l10n report|list|translate|generate|tui`
for maintaining bundles; CI fails below 95% coverage.

## Releasing

**Never run `happyctl release`.** It is a maintainer's command, run by hand at a
terminal - not something to do on request, and not something to do "with
confirmation". The pipeline stops at an interactive prompt showing what would be
published, and the command refuses to start without a terminal. Prepare the
repository, report what you verified and the versions you expect, then stop.

The guard fails fast, before any work: the confirmation sits after lint, test
and the `prepare release` commit, so failing at the prompt instead would leave a
stray commit behind. Underneath that, a release tags and pushes, and module
proxies cache a published tag immediately - it is fixed by releasing again,
never by deleting.

`Project.Release` runs, in order: the allowed checks (clean repository), lint,
test, commit of pending changes, the Go modules step (dependency updates,
confirmation, then per module tag and push of the commit and tag), verify
(builds the released modules against the pushed tags, so it runs after
publishing), changelog, and finalize. Flags:
`--dirty`, `--skip-lint`, `--skip-tests`, `--skip-remote-checks`.

Version policy is **hundred-block**, configured as
`releaser.bump: {kind: minor, strategy: hundred}`: a breaking change or Go version
sync jumps to the next full hundred minor (`v1.55.0` → `v1.100.0`) instead of
bumping major. Tags carry the module path as prefix (`pkg/vars/v1.200.0`); the
root module is plain `v1.200.0`.

The final **verify** step rebuilds and retests each released module with `go.work`
disabled. This matters: `go.work` makes every module resolve its siblings from
local source regardless of what its own `go.mod` requires, so nothing earlier in
the pipeline proves the published tags work together. Do not skip it.

See the `release-a-module` skill for the full procedure.
