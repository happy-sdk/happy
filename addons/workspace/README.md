# Workspace addon

`github.com/happy-sdk/happy/addons/workspace` gives a binary built on the happy
SDK the commands to create and maintain a **workspace** (a directory of
repository checkouts side by side) and to list **projects**. The names of the
files are the binary's own, and the binary can add its own sections to both
files.

The module has three layers, versioned together:

| Package | What it is | Imports |
| --- | --- | --- |
| `lib/wsfile` | Reads and writes the workspace file; the extension registry. Use it **without** the addon. | no SDK, no addon (a test checks it) |
| `pkg/project`, `pkg/projects` | The project model, project detection, project discovery. | the SDK, `lib/wsfile` |
| `workspace` (root) | `Settings`, `Config`, the addon and its commands. | all of the above |

## Concepts

- **Workspace.** A directory marked by a *marker file* (default
  `.happy-workspace.yaml`). It is local state, not a repository. Checkouts live
  in `layout.repos` (default `src`), personal files in `layout.scratch`.
- **Project.** A directory with a *project file* (default `.happy.yaml`) or a
  git repository. The core keys of the project file are `version`, `ignore`,
  `agent` and `git`.
- **Meta directory** (default `.happy`). Holds what tools generate for a
  project.
- **One marker per workspace, one project file per project.** A binary refuses
  a file that has a key it does not know. A directory that has only a file of
  another name is not recognised: with the marker `.acme-workspace.yaml`, a
  directory holding `.happy-workspace.yaml` is not a workspace.

## Config

```go
ws, err := workspace.New(workspace.Config{
	Settings: workspace.Settings{
		Marker:      ".acme-workspace.yaml",
		ProjectFile: ".acme.yaml",
		MetaDir:     ".acme",
	},
	WorkspaceExtensions: []wsfile.Extension{&Team{}},
	ProjectExtensions:   []wsfile.Extension{&Service{}},
})
if err != nil {
	return err // for example: a conflict between extension keys
}
app.WithAddons(ws.Addon())
```

The application needs `CLI: happy.CliSettings{WithGlobalFlags: true}` in its
`happy.Settings`. Without it the SDK has no `--help`/`-h` flag, and the flags
of `workspace init` (`--org`, `--remote`, `--repos`, `--yes`, ...) cannot be
discovered.

`Settings` holds the three names. They are **data set in code**: they are not
saved and no preference or `config` command changes them. An empty name is the
default. `Settings.Projects` (search paths, ignored paths, cache) is different:
those are preferences a user may change.

### Extensions

An extension is a Go struct that describes one top-level section as settings
and names it with `Key()`; it implements `wsfile.Extension`:

```go
type Service struct {
	Region   settings.String `key:"region" default:"north" mutation:"mutable"`
	Replicas settings.Int    `key:"replicas" default:"1" mutation:"mutable"`
}

func (*Service) Key() string                               { return "service" }
func (s *Service) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }
```

Extensions are top-level sections only; they cannot add keys inside a happy
section. `WorkspaceExtensions` adds sections to the workspace file and
`ProjectExtensions` to the project file. Sections that no extension names are
refused, and sections of extensions survive when a tool rewrites the file,
together with the comments and the order of the keys.

### Conflicts: happy wins

An extension that takes a key of the file itself (for the workspace file
`version`, `org`, `layout`, `agents`, `repos`, `hq`; for the project file
`version`, `ignore`, `agent`, `git`), or a key another extension of the same
file takes, is an error that **names the key**. `workspace.New` returns it
before any file is read.

### Commands and switches

| Command | |
| --- | --- |
| `workspace init [dir]` | Create a workspace: the marker, its directories, the agent entrypoints. |
| `workspace info` | Show the layout and what is checked out. |
| `workspace clone`, `workspace sync` | Clone the declared repositories that are missing. |
| `projects ls` | List the projects on this machine. |

| `Config` field | Effect |
| --- | --- |
| `DisableWorkspaceCommand` | Removes `workspace`. |
| `DisableProjectsCommand` | Removes `projects`. |
| `InitAtTopLevel` | Also mounts `init` at the top level. |
| `AllowNonEmptyInit` | Lets `init` run in a directory that has entries. |
| `ProjectDetector` | An extra rule that makes a directory a project. |

`init` **refuses a directory that is not empty**, hidden entries included. It
checks before it asks a question or writes a file. A workspace root that
already holds files is most often a mistake, and a checkout nested inside
another repository breaks the tools that find a project root by ascending,
silently. A binary for developers who turn a directory of existing checkouts
into a workspace sets `AllowNonEmptyInit`.

## Use the library alone

`lib/wsfile` needs neither the SDK nor the addon:

```go
reg, err := wsfile.NewRegistry(wsfile.Reserved(wsfile.CoreKeys()), &Team{})
f := wsfile.Format{Marker: ".acme-workspace.yaml", Registry: reg}
ws, err := f.Create(root, wsfile.Default())      // write a marker
ws, err = f.Load(root)                           // read it again
team, err := wsfile.SectionOf(ws, &Team{})       // read a section
```

See the runnable examples in `go doc ./lib/wsfile`.

## Try it: `examples/examplectl`

`examples/examplectl` is a small binary that uses a marker `.acme-workspace.yaml`,
a project file `.acme.yaml`, a meta directory `.acme`, a `team` section in the
workspace file and a `service` section in the project file. Its test runs it
in process, in temporary directories.

To try the addon from outside the happy repository, make a scratch directory
with a `go.work` that uses your local checkout of the modules, and run the
example from a directory inside it. The `go work edit -replace` line is there
because the deprecated `lib/workspace` module requires the addon at `v0.0.0`,
which is only resolved locally:

```sh
mkdir scratch && cd scratch
go work init
go work use -r /path/to/happy            # every module of your checkout
go work edit -replace github.com/happy-sdk/happy/addons/workspace@v0.0.0=/path/to/happy/addons/workspace

mkdir demo && cd demo
go run github.com/happy-sdk/happy/addons/workspace/examples/examplectl workspace init --yes
go run github.com/happy-sdk/happy/addons/workspace/examples/examplectl workspace info
```

`examplectl` sets `CLI.WithGlobalFlags: true`; a binary that does not gets no
`--help`. With it, `workspace init --help` lists the flags of `init`.

`init` writes `.acme-workspace.yaml` with the `team` section. Running `init`
again, or in a directory that already has files, fails and writes nothing.
