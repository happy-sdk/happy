// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors
package cron

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestNextLastWithMonthRestriction covers L (last day) and nL (last Dow)
// combined with a restricted month field.
func TestNextLastWithMonthRestriction(t *testing.T) {
	base := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	tests := []struct {
		spec string
		want [3]string
	}{
		{"0 0 L 2 *", [3]string{"2024-02-29", "2025-02-28", "2026-02-28"}},
		{"0 0 L 4,6 *", [3]string{"2024-04-30", "2024-06-30", "2025-04-30"}},
		{"0 0 L 12 *", [3]string{"2024-12-31", "2025-12-31", "2026-12-31"}},
		{"0 0 L */2 *", [3]string{"2024-01-31", "2024-03-31", "2024-05-31"}},
		{"0 0 L * *", [3]string{"2024-01-31", "2024-02-29", "2024-03-31"}},
		{"@lastday", [3]string{"2024-01-31", "2024-02-29", "2024-03-31"}},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			s, err := ParseStandard(tt.spec)
			if !testutils.NoError(t, err) {
				return
			}
			prev := base
			for i, want := range tt.want {
				next := s.Next(prev)
				testutils.Equal(t, want+" 00:00", next.Format("2006-01-02 15:04"), "activation %d", i+1)
				prev = next
			}
		})
	}
}

// TestNextLastDowWithMonthRestriction builds specs directly because the
// parser does not support the nL syntax.
func TestNextLastDowWithMonthRestriction(t *testing.T) {
	base := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	month := func(m ...time.Month) uint64 {
		var b uint64
		for _, x := range m {
			b |= 1 << uint(x)
		}
		return b
	}
	tests := []struct {
		name   string
		months uint64
		dow    uint64
		want   [3]string
	}{
		{"last Friday Feb", month(time.February), 1<<5 | lastDowBit, [3]string{"2024-02-23", "2025-02-28", "2026-02-27"}},
		{"last Friday Apr,Jun", month(time.April, time.June), 1<<5 | lastDowBit, [3]string{"2024-04-26", "2024-06-28", "2025-04-25"}},
		{"last Friday Dec", month(time.December), 1<<5 | lastDowBit, [3]string{"2024-12-27", "2025-12-26", "2026-12-25"}},
		{"last Friday any month", getBits(1, 12, 1), 1<<5 | lastDowBit, [3]string{"2024-01-26", "2024-02-23", "2024-03-29"}},
		{"last workday Mar,Aug", month(time.March, time.August), getBits(1, 5, 1) | lastDowBit, [3]string{"2024-03-29", "2024-08-30", "2025-03-31"}},
		{"last workday Nov", month(time.November), getBits(1, 5, 1) | lastDowBit, [3]string{"2024-11-29", "2025-11-28", "2026-11-30"}},
		{"last Monday Feb,Apr", month(time.February, time.April), 1<<1 | lastDowBit, [3]string{"2024-02-26", "2024-04-29", "2025-02-24"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := lastweekday(time.UTC)
			s.Month = tt.months
			s.Dow = tt.dow
			prev := base
			for i, want := range tt.want {
				next := s.Next(prev)
				testutils.Equal(t, want+" 00:00", next.Format("2006-01-02 15:04"), "activation %d", i+1)
				prev = next
			}
		})
	}
}

// TestParseRejectsLInCombination ensures L cannot be mixed with other values.
func TestParseRejectsLInCombination(t *testing.T) {
	for _, spec := range []string{
		"0 0 5,L * *", "0 0 * * 1,L", "0 0 L-1 * *", "0 0 L,5 * *",
		"0 0 L/2 * *", "0 0 * * 5L", "0 0 * * 1-5L",
	} {
		t.Run(spec, func(t *testing.T) {
			if _, err := ParseStandard(spec); err == nil {
				t.Errorf("ParseStandard(%q) succeeded, want error", spec)
			}
		})
	}
	for _, spec := range []string{"0 0 L * *", "0 0 * * L"} {
		if _, err := ParseStandard(spec); !testutils.NoError(t, err) {
			return
		}
	}
}

// TestWeekdayDescriptors checks that @lastweekday and @firstweekday select the
// last and first Monday-Friday day of the month, including months that start
// or end on a weekend.
func TestWeekdayDescriptors(t *testing.T) {
	p := NewParser(Minute | Hour | Dom | Month | Dow | Descriptor)
	tests := []struct {
		spec string
		base time.Time
		want []string
	}{
		// 2023-09-30 Sat, 2023-12-31 Sun, 2024-03-31 Sun, 2024-05-31 Fri.
		{"@lastweekday", time.Date(2023, 9, 1, 0, 0, 0, 0, time.UTC), []string{"2023-09-29", "2023-10-31", "2023-11-30", "2023-12-29"}},
		{"@lastweekday", time.Date(2024, 3, 29, 0, 0, 1, 0, time.UTC), []string{"2024-04-30", "2024-05-31", "2024-06-28"}},
		// 2023-04-01 Sat, 2023-10-01 Sun, 2024-02-01 Thu.
		{"@firstweekday", time.Date(2023, 3, 15, 0, 0, 0, 0, time.UTC), []string{"2023-04-03", "2023-05-01", "2023-06-01"}},
		{"@firstweekday", time.Date(2023, 9, 10, 0, 0, 0, 0, time.UTC), []string{"2023-10-02", "2023-11-01", "2023-12-01", "2024-01-01"}},
		{"@firstweekday", time.Date(2023, 12, 31, 12, 0, 0, 0, time.UTC), []string{"2024-01-01", "2024-02-01"}},
	}
	for _, tt := range tests {
		t.Run(tt.spec+" "+tt.base.Format("2006-01-02"), func(t *testing.T) {
			s, err := p.Parse(tt.spec)
			if !testutils.NoError(t, err) {
				return
			}
			prev := tt.base
			for i, want := range tt.want {
				next := s.Next(prev)
				testutils.Equal(t, want+" 00:00", next.Format("2006-01-02 15:04"), "activation %d", i+1)
				prev = next
			}
		})
	}
}

// TestNextSpecialDayWithTimeOfDay checks that L and nL schedules with a
// non-midnight fire time still fire on the special day.
func TestNextSpecialDayWithTimeOfDay(t *testing.T) {
	p := NewParser(Minute | Hour | Dom | Month | Dow | Descriptor)
	utc := func(y int, m time.Month, d, h, mi int) time.Time {
		return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
	}
	tests := []struct {
		name string
		spec string
		from time.Time
		want string
	}{
		{"before fire time", "0 12 L * *", utc(2024, 1, 31, 10, 0), "2024-01-31 12:00"},
		{"at midnight", "0 12 L * *", utc(2024, 1, 31, 0, 0), "2024-01-31 12:00"},
		{"after fire time", "30 8 L * *", utc(2024, 1, 31, 10, 0), "2024-02-29 08:30"},
		{"after later fire time", "0 12 L * *", utc(2024, 1, 31, 12, 0), "2024-02-29 12:00"},
		{"day before", "0 12 L * *", utc(2024, 1, 15, 20, 0), "2024-01-31 12:00"},
		{"year rollover", "0 12 L * *", utc(2024, 12, 31, 13, 0), "2025-01-31 12:00"},
		{"year rollover before", "0 12 L * *", utc(2024, 12, 31, 11, 0), "2024-12-31 12:00"},
		{"last dow", "0 12 * * L", utc(2024, 1, 28, 10, 0), "2024-01-28 12:00"},
		{"last dow after", "0 12 * * L", utc(2024, 1, 28, 12, 0), "2024-02-25 12:00"},
		{"lastday midnight", "@lastday", utc(2024, 1, 31, 0, 0), "2024-02-29 00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := p.Parse(tt.spec)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.want, s.Next(tt.from).Format("2006-01-02 15:04"))
		})
	}
}
