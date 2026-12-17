// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package testutils

// Data is a table of test inputs and the results wanted for them.
type Data[IN, WANT any] []struct {
	In   IN
	Want WANT
}

// NamedData is like Data, with a Name for each table entry.
type NamedData[IN, WANT any] []struct {
	Name string
	In   IN
	Want WANT
}

// Result is one comparison for Results: Title labels it, and Want and Got
// are the expected and actual values.
type Result[T comparable] struct {
	Title string
	Want  T
	Got   T
}

// Results collects Result values to be checked together with Test.
type Results[T comparable] []Result[T]

// NewResults returns an empty Results.
func NewResults[T comparable]() Results[T] {
	return Results[T]{}
}

// Add appends a comparison named name of want against got.
func (td *Results[T]) Add(name string, want, got T) {
	*td = append(*td, Result[T]{name, want, got})
}

// Test compares Want with Got for every entry, as Equal does, using the Title
// as message. Every entry is checked; failures do not stop the test.
func (td Results[T]) Test(ti TestingIface) {
	for _, test := range td {
		equal(ti, test.Want, test.Got, test.Title)
	}
}
