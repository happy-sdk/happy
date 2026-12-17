// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

// Package testutils provides assertions for tests in the happy repository.
//
// Every assertion takes a [TestingIface] (a *testing.T, *testing.B or
// *testing.F) first and returns a bool: true when it holds. A failed
// assertion reports through Errorf and does not stop the test, so check the
// result when the rest of the test depends on it:
//
//	got, err := Parse(input)
//	if !testutils.NoError(t, err) {
//		return
//	}
//	testutils.Equal(t, "want", got.Name)
//
// Arguments are ordered want, got: the expected value comes before the
// actual one, e.g. Equal(t, want, got).
//
// The trailing msgAndArgs of an assertion is an optional message. When its
// first element is a string it is a format string and the remaining elements
// are its arguments; otherwise all elements are joined into the message:
//
//	testutils.Equal(t, 1, n, "n after %d calls", calls)
//
// Use [Equal] for comparable types and [EqualAny] for the rest. [Assert]
// checks a boolean condition; prefer it to True and False.
package testutils
