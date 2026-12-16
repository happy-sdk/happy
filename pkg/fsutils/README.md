
## Running as a service and multi-user hosts

Directories are resolved without assuming a service manager. When the
environment provides `RUNTIME_DIRECTORY`, `STATE_DIRECTORY`, `CACHE_DIRECTORY`
or `CONFIGURATION_DIRECTORY` (systemd sets them from `RuntimeDirectory=`,
`StateDirectory=`, ...), they are used. Without a usable runtime directory the
fallback is a per-user `/tmp/<slug>-<uid>`, created 0700 and verified with
`EnsurePrivateDir`: symlinks, directories owned by another uid (also when the
caller is root) and directories writable by others are rejected.

Behaviour changes for callers: `UserDataDir`, `UserStateDir` and similar can
return `""` when no home is known, and `STATE_DIRECTORY` changes where data
lives for processes that have it set.

Shared settings and profiles: a service that gets `CONFIGURATION_DIRECTORY`
or `STATE_DIRECTORY` resolves different paths than an operator CLI without
those variables, so settings saved by the operator are **not** automatically
seen by the service. Supported alternative: run the operator command with the
same variables (for example `systemd-run -p ... --pty`, or export
`CONFIGURATION_DIRECTORY=/etc/<app>` and `STATE_DIRECTORY=/var/lib/<app>`), or
run it as the service account via `sudo -u`. Existing installations that do not
set these variables keep their previous `HOME`/`XDG_*` locations.

`app.instance.max` counts every tracked process of the app, including CLI and
hook commands, except commands configured `Immediate`, which skip boot and are
not tracked. Make status/control/hook commands immediate, or leave the limit 0
on hosts where regular commands run beside a service.

## FileInfo.Btime

On Linux `Btime` is the birth time from `statx`. If the filesystem does not
provide it (STATX_BTIME missing from the returned mask, e.g. NFS or some FUSE
filesystems), `Btime` falls back to the oldest of `Mtime` and `Ctime`.
