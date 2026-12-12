// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

// Package humanize formats values as short, human-readable strings.
//
// [Duration] renders a [time.Duration] such as "1 hour 30 minutes" or "1h 30m".
// It is deliberately lossy: see its documentation for the precision rules.
//
// Byte sizes are not handled here; see github.com/happy-sdk/happy/pkg/bytesize.
package humanize
