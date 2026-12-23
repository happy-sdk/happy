# Devel addon

`github.com/happy-sdk/happy/addons/devel` gives a binary built on the happy SDK
the commands that maintain a Go project: `release`, `test`, `lint` and `info`.
It also holds `pkg/gomodule`, a library for Go modules and their versions.

The addon **extends the workspace addon**
(`github.com/happy-sdk/happy/addons/workspace`): it adds the sections of the
dev tools to the project file the workspace addon reads, and it takes the names
of the files from it. A binary that wants only workspaces and projects uses the
workspace addon alone, and the project file of such a binary refuses the keys
of this addon as unknown. The dependency goes one way: `devel` needs the
workspace addon, the workspace addon does not know `devel`.

## Commands

| Command | What it does | Project file section |
| --- | --- | --- |
| `info` | Prints the project directory and the resolved configuration. | none |
| `lint` | Runs `golangci-lint` over the Go modules of the project. | `linter` |
| `test` | Runs `go test` over the Go modules of the project and grades coverage. | `tests` |
| `release` | Bumps, tags and releases the Go modules of the project. | `releaser`, `changelog`, `deps` |

All four need a project. Without one, or when its project file is refused,
they are listed as disabled with the cause, and the rest of the binary keeps
working. `lint`, `test` and `release` also need the tools they run (`go`,
`golangci-lint`, `git`).

## Switches

`devel.Config` has one field per feature. The zero value switches everything on,
so each switch is a `No` field:

| `Config` field | Removes the command | and the project file sections |
| --- | --- | --- |
| `NoRelease` | `release` | `releaser`, `changelog`, `deps` |
| `NoTest` | `test` | `tests` |
| `NoLint` | `lint` | `linter` |
| `NoInfo` | `info` | none |

A feature that is off registers no command and adds no section, so a project
file that has the section is refused and the key is named in the error: with
`NoRelease`, a `releaser:` key is an unknown key.

`Config.Settings` holds the settings the addon owns. The names of the files are
not among them: they come from the workspace addon.

## Build a binary with both addons

```go
ws, err := workspace.New(workspace.Config{
	Settings: workspace.Settings{
		Marker:      ".acme-workspace.yaml",
		ProjectFile: ".acme.yaml",
		MetaDir:     ".acme",
	},
})
if err != nil {
	return err
}
// The names come from ws; Config only switches features.
d, err := devel.New(ws, devel.Config{NoRelease: true})
if err != nil {
	return err // for example: a section of the binary that conflicts with one of devel
}

a := happy.New(&happy.Settings{
	Name: "Examplectl",
	Slug: "examplectl",
	CLI:  happy.CliSettings{WithGlobalFlags: true}, // without it there is no --help
})
a.WithAddons(ws.Addon(), d.Addon())
a.WithFlags(d.WorkDirFlag())      // --wd, where the project is looked for from
a.BeforeAlways(d.BeforeAlways)    // finds and opens the project
a.Run()
```

Create the workspace addon first and give it to `devel.New`. `devel.Addon(ws,
cnf)` returns the addon alone, for a binary that does not use the project of
the current directory itself. A section of the binary that has the key of an
enabled feature (for example `linter`) is an error that names the key, returned
by `devel.New` before any file is read. `devel.New` also sets the workspace
addon's project detector, so a Go module that depends on happy counts as a
project; it fails if the binary already set a detector.

`examples/examplectl` is this binary. Its test runs it in process, in
temporary directories, through `--help` and file loading only: nothing is
released, linted or tested for real.

## `pkg/gomodule`

`pkg/gomodule` loads the Go modules of a project directory (`Load`, `LoadAll`,
`Count`) and works out what a release does to them: the order in which they
release (`TopologicalReleaseQueue`), the version bump (`BumpKind`,
`BumpStrategy`, `Package.LoadReleaseInfo`), tags and `go mod tidy`
(`Package.ApplyTagTask`, `Package.GoModTidy`), and the dependencies the modules
share (`GetCommonDeps`, `GetLatestVersion`). The release command is built on
it. It takes a happy `*session.Context` and can be imported without the addon.

## The project file

The project file (default `.happy.yaml`, a binary may name it otherwise) is
strict: a key that no addon or binary declared is an error, and so is a wrong
type. The sections owned by an addon are present only when the binary
registered that addon. `<meta>` stands for the meta directory (default
`.happy`). The repository's own `.happy.yaml` is the commented reference with
examples.

The table is read from the schemas (the blueprints of `project.Config`, of the
extensions in `pkg/pipeline` and of `l10n.ProjectExtension()`), and a test
(`TestReadmeKeyReference`) fails when the keys of the workspace and devel rows
and the table drift apart. The `l10n` rows are checked against the code of
`addons/l10n` by hand. A "detected" default is worked out when the project
opens and used when the key is not set.

<!-- keys:begin -->
| Key | Type | Default | Owner |
| --- | --- | --- | --- |
| `version` | string | `v1.0.0` | workspace |
| `ignore` | list of strings | none | workspace |
| `agent.enabled` | bool | `true` | workspace |
| `agent.instructions` | string | `<meta>/AGENTS.md` | workspace |
| `agent.skills` | string | `<meta>/skills` | workspace |
| `agent.mcp` | string | `<meta>/mcp.yaml` | workspace |
| `git.author.name` | string | detected from the git configuration | workspace |
| `git.author.email` | string | detected from the git configuration | workspace |
| `git.committer.name` | string | detected from the git configuration | workspace |
| `git.committer.email` | string | detected from the git configuration | workspace |
| `git.branch` | string | `main` (the current branch when detected) | workspace |
| `git.remote.name` | string | `origin` (detected when there is a remote) | workspace |
| `git.remote.url` | string | detected from the git remote | workspace |
| `releaser.enabled` | bool | `false` | devel |
| `releaser.dist` | string | `<meta>/build` | devel |
| `releaser.bump.kind` | string, `major` or `minor` | `major` | devel |
| `releaser.bump.strategy` | string, `single`, `hundred` or `thousand` | `single` | devel |
| `releaser.verify.enabled` | bool | `true` | devel |
| `changelog.disabled` | bool | `false` | devel |
| `deps.go.latest` | list of strings | none | devel |
| `linter.enabled` | bool | `true` when `golangci-lint` is found, else `false` | devel |
| `linter.golangci-lint.enabled` | bool | `true` when `golangci-lint` is found, else `false` | devel |
| `linter.golangci-lint.path` | string | detected from `PATH` | devel |
| `linter.golangci-lint.disable` | list of strings | none | devel |
| `tests.enabled` | bool | `true` when `go` is found, else `false` | devel |
| `l10n.layout` | string, `per-lang` or `unified` | `per-lang` | l10n |
| `l10n.filename` | string | `{lang}.json` for `per-lang`, `translations.json` for `unified` | l10n |
<!-- keys:end -->

`version` is the schema version of the file. Keys of a binary's own sections
are not in this table: a binary documents its own.
