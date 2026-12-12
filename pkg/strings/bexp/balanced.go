// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2020 The Happy Authors

package bexp

import (
	"strings"
)

// BalancedResult is returned for the first non-nested matching pair
// of a and b in str.
type BalancedResult struct {
	Valid bool   // is BalancedResult valid
	Start int    // the index of the first match of a
	End   int    // the index of the matching b
	Pre   string // the preamble, a and b not included
	Body  string // the match, a and b not included
	Post  string // the postscript, a and b not included
}

// Balanced returns first non-nested matching pair of a and b in str.
func Balanced(a, b, str string) BalancedResult {
	return Range(a, b, str)
}

// Range retruns the first non-nested matching pair of a and b in str.
func Range(a, b, str string) BalancedResult {
	var (
		result []int
		ai     = -1
		bi     = -1
	)

	if len(a) > 0 {
		ai = strings.Index(str, a)
	}

	if ai < 0 {
		return composeBalancedResult(a, b, str, nil)
	}

	// Identical delimiters cannot nest: pair the first two occurrences.
	if a == b {
		if bi = strings.Index(str[ai+len(a):], b); bi >= 0 {
			result = []int{ai, bi + ai + len(a)}
		}
		return composeBalancedResult(a, b, str, result)
	}

	if len(b) > 0 {
		bi = strings.Index(str[ai+1:], b)
	}
	if bi != -1 {
		bi += ai + 1
	}
	if ai >= 0 && bi > 0 {
		result = doRange(a, b, ai, bi, str)
	}

	return composeBalancedResult(a, b, str, result)
}

func doRange(a, b string, ai, bi int, str string) []int {
	var (
		result []int
		begs   []int

		right int
		left  int
		i     = ai
	)
	left = len(str)
	for i < len(str) && i >= 0 && result == nil {
		//nolint:  nestif
		if i == ai {
			begs = append(begs, i)
			ai = strings.Index(str[i+1:], a)
			if ai != -1 {
				ai += i + 1
			}
		} else if len(begs) == 1 {
			result = []int{
				begs[len(begs)-1],
				bi,
			}
			begs = begs[:len(begs)-1]
		} else {
			beg := begs[len(begs)-1]
			begs = begs[:len(begs)-1]
			if beg < left {
				left = beg
				right = bi
			}
			bi = strings.Index(str[i+1:], b)
			if bi != -1 {
				bi += i + 1
			}
		}
		if ai < bi && ai >= 0 {
			i = ai
		} else {
			i = bi
		}
	}
	if len(begs) > 0 {
		result = []int{
			left,
			right,
		}
	}
	return result
}

func composeBalancedResult(a, b, str string, result []int) (bres BalancedResult) {
	if len(result) != 2 {
		return
	}
	if result[0]+len(a) < result[1] {
		bres = BalancedResult{
			Valid: true,
			Start: result[0],
			End:   result[1],
			Pre:   str[0:result[0]],
			Body:  str[result[0]+len(a) : result[1]],
			Post:  str[result[1]+len(b):],
		}
	} else {
		bres = BalancedResult{
			Valid: true,
			Start: result[0],
			End:   result[1],
			Pre:   str[0:result[0]],
			Body:  "",
			Post:  str[result[1]+len(b):],
		}
	}
	return
}
