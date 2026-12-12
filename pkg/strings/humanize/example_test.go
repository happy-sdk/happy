// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package humanize_test

import (
	"fmt"
	"time"

	"github.com/happy-sdk/happy/pkg/strings/humanize"
)

func ExampleDuration() {
	fmt.Println(humanize.Duration(90*time.Minute, false))
	fmt.Println(humanize.Duration(90*time.Minute, true))
	// Seconds are dropped once the duration reaches a day.
	fmt.Println(humanize.Duration(25*time.Hour+30*time.Second, false))
	// Milliseconds are dropped once the duration reaches a minute.
	fmt.Println(humanize.Duration(time.Minute+500*time.Millisecond, false))
	// Output:
	// 1 hour 30 minutes
	// 1h 30m
	// 1 day 1 hour
	// 1 minute
}
