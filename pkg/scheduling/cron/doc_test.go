// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors
package cron_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/scheduling/cron"
)

// Example_descriptors lists the next three activations of every predefined
// descriptor, starting from Wednesday 2024-01-10 12:30 UTC.
func Example_descriptors() {
	from := time.Date(2024, 1, 10, 12, 30, 0, 0, time.UTC)
	for _, d := range []string{
		"@yearly", "@quarterly", "@monthly", "@lastday", "@lastweekday",
		"@firstweekday", "@weekly", "@weekdays", "@weekends", "@daily",
		"@noon", "@hourly",
	} {
		sched, err := cron.NewParser(cron.Descriptor).Parse("CRON_TZ=UTC " + d)
		if err != nil {
			fmt.Println(d, err)
			continue
		}
		var out []string
		n := from
		for range 3 {
			n = sched.Next(n)
			out = append(out, n.Format("Mon 2006-01-02 15:04"))
		}
		fmt.Printf("%s: %s\n", d, strings.Join(out, " | "))
	}
	// Output:
	// @yearly: Wed 2025-01-01 00:00 | Thu 2026-01-01 00:00 | Fri 2027-01-01 00:00
	// @quarterly: Mon 2024-04-01 00:00 | Mon 2024-07-01 00:00 | Tue 2024-10-01 00:00
	// @monthly: Thu 2024-02-01 00:00 | Fri 2024-03-01 00:00 | Mon 2024-04-01 00:00
	// @lastday: Wed 2024-01-31 00:00 | Thu 2024-02-29 00:00 | Sun 2024-03-31 00:00
	// @lastweekday: Wed 2024-01-31 00:00 | Thu 2024-02-29 00:00 | Fri 2024-03-29 00:00
	// @firstweekday: Thu 2024-02-01 00:00 | Fri 2024-03-01 00:00 | Mon 2024-04-01 00:00
	// @weekly: Sun 2024-01-14 00:00 | Sun 2024-01-21 00:00 | Sun 2024-01-28 00:00
	// @weekdays: Thu 2024-01-11 00:00 | Fri 2024-01-12 00:00 | Mon 2024-01-15 00:00
	// @weekends: Sat 2024-01-13 00:00 | Sun 2024-01-14 00:00 | Sat 2024-01-20 00:00
	// @daily: Thu 2024-01-11 00:00 | Fri 2024-01-12 00:00 | Sat 2024-01-13 00:00
	// @noon: Thu 2024-01-11 12:00 | Fri 2024-01-12 12:00 | Sat 2024-01-13 12:00
	// @hourly: Wed 2024-01-10 13:00 | Wed 2024-01-10 14:00 | Wed 2024-01-10 15:00
}

// Example_last shows the L character in the day-of-month and day-of-week fields.
func Example_last() {
	from := time.Date(2024, 1, 10, 12, 30, 0, 0, time.UTC)
	for _, spec := range []string{"CRON_TZ=UTC 0 0 L * *", "CRON_TZ=UTC 0 0 * * L"} {
		sched, err := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow).Parse(spec)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(spec, "->", sched.Next(from).Format("Mon 2006-01-02 15:04"))
	}
	// Output:
	// CRON_TZ=UTC 0 0 L * * -> Wed 2024-01-31 00:00
	// CRON_TZ=UTC 0 0 * * L -> Sun 2024-01-28 00:00
}

// Example_disabled shows that the "-" spec parses to a disabled schedule and
// that AddFunc then registers nothing: it returns ID -1 and a nil error.
func Example_disabled() {
	sched, err := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow).Parse("-")
	fmt.Println(err, sched.(interface{ IsDisabled() bool }).IsDisabled())

	c := cron.New()
	id, err := c.AddFunc("-", func() {})
	fmt.Println(id, err, len(c.Entries()))
	// Output:
	// <nil> true
	// -1 <nil> 0
}

func TestNewChainIsEmpty(t *testing.T) {
	// New does not install Recover: a panicking job is not recovered by the
	// default chain, it is only recovered when Recover is configured.
	c := cron.New()
	id, err := c.AddFunc("@hourly", func() {})
	if !testutils.NoError(t, err) {
		return
	}
	e := c.Entry(id)
	testutils.NotNil(t, e.WrappedJob)
	// With an empty chain WrappedJob is the job itself.
	if _, ok := e.WrappedJob.(cron.JobFunc); !ok {
		t.Errorf("expected WrappedJob to be the unwrapped JobFunc, got %T", e.WrappedJob)
	}
}

func TestEntryMissingIsZero(t *testing.T) {
	e := cron.New().Entry(42)
	if e.ID != 0 || e.Schedule != nil || e.Job != nil || e.WrappedJob != nil {
		t.Errorf("expected zero Entry, got %+v", e)
	}
	if e.Valid() {
		t.Error("zero Entry must not be Valid")
	}
}

func TestExpressionRoundTrip(t *testing.T) {
	var e cron.Expression
	if !testutils.NoError(t, e.UnmarshalSetting([]byte("@daily"))) {
		return
	}
	b, err := e.MarshalSetting()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "@daily", string(b))
	testutils.Equal(t, "@daily", e.String())
}
