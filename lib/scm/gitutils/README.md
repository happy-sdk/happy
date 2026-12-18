# gitutils

Git helpers for the Happy development tooling (`addons/devel`, `happyctl`).
See the package documentation (`go doc github.com/happy-sdk/happy/lib/scm/gitutils`)
for details.

- Repository discovery (`IsRepository`, `FindRepositoryRoot`) uses go-git.
  Everything else runs the real `git` binary in the given working directory.
- Errors from the functions that run git wrap `gitutils.Error`; test with
  `errors.Is`. `FindRepositoryRoot` returns its `filepath.Abs` error unwrapped.
- `Dirty`, `TagExists` and `RemoteTagExists` report `false` when git fails.
  Use `CheckDirty`, `CheckTagExists` and `CheckRemoteTagExists` when a
  failure must not look like "clean" or "no such tag".
- `Commit(sess, wd, paths, msg)` does nothing (returns nil) when `paths` are
  clean, otherwise stages and commits only `paths` (default `.`) with
  `-s` (Signed-off-by).
- `Tag(sess, wd, tag, msg)` creates a GPG-signed tag (`-s`); it fails without
  a signing key. Nothing here pushes (`Clone` does fetch from the remote).
