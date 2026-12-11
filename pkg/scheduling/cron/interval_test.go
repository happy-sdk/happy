// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors
package cron

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestScheduleInterval(t *testing.T) {
	const day = 24 * time.Hour
	tests := []struct {
		spec string
		want time.Duration
	}{
		{"* * * * * *", time.Second},
		{"*/15 * * * * *", 15 * time.Second},
		{"0,50 * * * * *", 10 * time.Second},
		{"* * * * *", time.Minute},
		{"*/5 * * * *", 5 * time.Minute},
		{"0 * * * *", time.Hour},
		{"0,30 * * * *", 30 * time.Minute},
		{"5,10 12 * * *", 5 * time.Minute},
		{"0 */6 * * *", 6 * time.Hour},
		{"0 0 * * *", day},
		{"0 12 * * 1-5", day},
		{"0 0 * * 1", 7 * day},
		{"0 0 * * 0,6", day},
		{"0 0 1,15 * *", 14 * day},
		{"0 0 1 * *", 28 * day},
		{"0 0 1 1,7 *", 6 * 28 * day},
		{"0 0 1 1 *", 365 * day},
		{"@hourly", time.Hour},
		{"@daily", day},
		{"@midnight", day},
		{"@noon", day},
		{"@weekdays", day},
		{"@weekends", day},
		{"@weekly", 7 * day},
		{"@monthly", 28 * day},
		{"@lastday", 28 * day},
		{"@lastweekday", 28 * day},
		{"@yearly", 365 * day},
		{"@every 1s", time.Second},
		{"@every 90m", 90 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			sched, err := NewParser(SecondOptional | Minute | Hour | Dom | Month | Dow | Descriptor).Parse(tt.spec)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.want, sched.Interval())
		})
	}
}

func TestScheduleIntervalDisabled(t *testing.T) {
	testutils.Equal(t, time.Duration(-1), (&ScheduleSpec{Disabled: true}).Interval())
}

func TestConstantDelayScheduleInterval(t *testing.T) {
	testutils.Equal(t, 3*time.Second, ConstantDelaySchedule{Delay: 3 * time.Second}.Interval())
}
