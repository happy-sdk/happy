// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package initializer

// UseRealPaths makes the initializer resolve config and cache like a
// production run instead of isolating them under the temp directory, and
// returns a function restoring the previous behaviour.
func UseRealPaths() (restore func()) {
	prev := isolatedPaths
	isolatedPaths = func() bool { return false }
	return func() { isolatedPaths = prev }
}
