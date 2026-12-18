// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package gitutils provides the small set of git operations used by the
// Happy development tooling (addons/devel and happyctl): repository
// discovery, branch, remote and tag queries, committing and tagging.
//
// # How git is invoked
//
// Repository discovery (IsRepository, FindRepositoryRoot) uses go-git and
// needs no git binary. Every other function runs the real `git` executable
// found on PATH, with wd as its working directory, through the session's
// command runner. A session context is therefore required, and the behaviour
// (hooks, config, signing) is that of the installed git.
//
// # Errors
//
// Failures of the functions that run git are returned wrapped in Error, so
// callers can use errors.Is(err, gitutils.Error), and the underlying cause is
// kept in the chain. FindRepositoryRoot is the exception: it returns the
// error from filepath.Abs as is, without wrapping it in Error.
//
// # Queries that hide errors
//
// Dirty, TagExists and RemoteTagExists return only a bool and report false
// when git itself fails, so a failure looks the same as "clean" or "no such
// tag". Code that must not mistake a failure for those answers, such as
// releases, should use CheckDirty, CheckTagExists and CheckRemoteTagExists,
// which return the error.
//
// # Writing operations
//
// Commit does nothing and returns nil when the given paths are clean. It
// scopes status, add and commit to the paths in arg (default ".") and signs
// off the commit (-s). Tag creates a GPG-signed tag (-s) and so fails when
// no signing key is available. Clone fetches from the remote, but
// none of these functions push.
package gitutils
