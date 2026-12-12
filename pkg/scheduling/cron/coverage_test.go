// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors
package cron

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("tzdata for %s unavailable: %v", name, err)
	}
	return loc
}

func TestWithSeconds(t *testing.T) {
	c := New(WithSeconds())
	_, err := c.AddFunc("*/5 * * * * *", func() {})
	testutils.NoError(t, err)
	_, err = c.AddFunc("* * * * *", func() {})
	testutils.Error(t, err, "five fields must be rejected when seconds are required")

	from := time.Date(2012, 7, 9, 15, 0, 1, 0, time.UTC)
	sched, err := c.parser.Parse("*/5 * * * * *")
	if !testutils.NoError(t, err) {
		return
	}
	want := time.Date(2012, 7, 9, 15, 0, 5, 0, time.UTC)
	testutils.Equal(t, want, sched.Next(from).UTC())
}

func TestCronLocation(t *testing.T) {
	testutils.Equal(t, time.Local, New().Location())
	ny := mustLoc(t, "America/New_York")
	testutils.Equal(t, ny, New(WithLocation(ny)).Location())
}

func TestEntryValid(t *testing.T) {
	c := New()
	id, err := c.AddFunc("@hourly", func() {})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, c.Entry(id).Valid())
	c.Remove(id)
	testutils.Assert(t, !c.Entry(id).Valid())
	testutils.Assert(t, !Entry{}.Valid())
}

func TestPredefinedParsers(t *testing.T) {
	from := time.Date(2012, 7, 9, 15, 0, 0, 0, time.UTC) // Monday
	at := func(y int, m time.Month, d, h, mi, s int) time.Time {
		return time.Date(y, m, d, h, mi, s, 0, time.UTC)
	}
	tests := []struct {
		name  string
		parse func(string) (Schedule, error)
		spec  string
		want  time.Time
	}{
		{"optional second, omitted", ParseWithOptionalSecond, "30 16 * * *", at(2012, 7, 9, 16, 30, 0)},
		{"optional second, given", ParseWithOptionalSecond, "10 30 16 * * *", at(2012, 7, 9, 16, 30, 10)},
		{"optional dow, omitted", ParseWithOptionalDow, "30 16 10 7", at(2012, 7, 10, 16, 30, 0)},
		{"optional dow, given", ParseWithOptionalDow, "30 16 * 7 3", at(2012, 7, 11, 16, 30, 0)},
		{"minimal", ParseMinimal, "10 7 *", at(2012, 7, 10, 0, 0, 0)},
		{"minimal with dow", ParseMinimal, "* * 3", at(2012, 7, 11, 0, 0, 0)},
		{"minimal optional dow, omitted", ParseMinimalWithOptionalDow, "10 8", at(2012, 8, 10, 0, 0, 0)},
		{"minimal optional dow, given", ParseMinimalWithOptionalDow, "* * 5", at(2012, 7, 13, 0, 0, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := tt.parse(tt.spec)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.want, s.Next(from).UTC())
		})
	}

	// Accessors return parsers with the same behaviour.
	for name, p := range map[string]Parser{
		"optional second": OptionalSecondParser(),
		"optional dow":    OptionalDowParser(),
		"minimal":         MinimalParser(),
		"minimal dow":     MinimalWithOptionalDowParser(),
	} {
		_, err := p.Parse("@daily")
		testutils.NoError(t, err, name)
	}

	// Required fields are still enforced.
	_, err := ParseMinimal("* * * * *")
	testutils.Error(t, err)
	_, err = ParseWithOptionalDow("*")
	testutils.Error(t, err)
	_, err = ParseWithOptionalSecond("* * *")
	testutils.Error(t, err)
}

func TestParseOptionString(t *testing.T) {
	tests := map[ParseOption]string{
		Second:         "Second",
		SecondOptional: "SecondOptional",
		Minute:         "Minute",
		Hour:           "Hour",
		Dom:            "Dom",
		Month:          "Month",
		Dow:            "Dow",
		DowOptional:    "DowOptional",
		Descriptor:     "Descriptor",
		Minute | Hour:  "Unknown",
	}
	for o, want := range tests {
		testutils.Equal(t, want, o.String())
	}
}

func TestExpression(t *testing.T) {
	e := Expression("0 6 * * *")
	testutils.Equal(t, "0 6 * * *", e.String())
	b, err := e.MarshalSetting()
	testutils.NoError(t, err)
	testutils.Equal(t, "0 6 * * *", string(b))

	var got Expression
	testutils.NoError(t, got.UnmarshalSetting([]byte("@daily")))
	testutils.Equal(t, Expression("@daily"), got)
	testutils.Equal(t, "@daily", got.String())
}

func TestConstantDelayInterval(t *testing.T) {
	testutils.Equal(t, 90*time.Minute, Every(90*time.Minute).Interval())
	testutils.Assert(t, !Every(0).IsDisabled())
	testutils.Assert(t, ConstantDelaySchedule{Disabled: true}.IsDisabled())
}

func TestDescriptorSchedules(t *testing.T) {
	from := time.Date(2012, 7, 6, 12, 0, 0, 0, time.UTC) // Friday noon
	tests := []struct {
		spec string
		want []time.Time
	}{
		{"@weekdays", []time.Time{
			time.Date(2012, 7, 9, 0, 0, 0, 0, time.UTC),  // Mon
			time.Date(2012, 7, 10, 0, 0, 0, 0, time.UTC), // Tue
		}},
		{"@weekends", []time.Time{
			time.Date(2012, 7, 7, 0, 0, 0, 0, time.UTC), // Sat
			time.Date(2012, 7, 8, 0, 0, 0, 0, time.UTC), // Sun
			time.Date(2012, 7, 14, 0, 0, 0, 0, time.UTC),
		}},
		{"@noon", []time.Time{
			time.Date(2012, 7, 7, 12, 0, 0, 0, time.UTC), // strictly after 12:00:00
			time.Date(2012, 7, 8, 12, 0, 0, 0, time.UTC),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			s, err := ParseStandard(tt.spec)
			if !testutils.NoError(t, err) {
				return
			}
			next := from
			for _, want := range tt.want {
				next = s.Next(next)
				testutils.Equal(t, want, next.UTC())
			}
		})
	}
}

func TestNextFiveYearLimit(t *testing.T) {
	from := time.Date(2012, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, spec := range []string{"0 0 30 2 *", "0 0 31 4 *"} {
		s, err := ParseStandard(spec)
		if !testutils.NoError(t, err, spec) {
			continue
		}
		testutils.Assert(t, s.Next(from).IsZero(), spec)
	}
	// Feb 29 is found within the limit only when a leap year is in reach.
	s, err := ParseStandard("0 0 29 2 *")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, time.Date(2012, 2, 29, 0, 0, 0, 0, time.UTC),
		s.Next(time.Date(2012, 1, 1, 0, 0, 0, 0, time.UTC)).UTC())
	testutils.Equal(t, time.Date(2016, 2, 29, 0, 0, 0, 0, time.UTC),
		s.Next(time.Date(2012, 3, 1, 0, 0, 0, 0, time.UTC)).UTC())
}

func TestNextDisabled(t *testing.T) {
	s := &ScheduleSpec{Disabled: true}
	testutils.Assert(t, s.Next(time.Now()).IsZero())
}

func TestNextCronTZ(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	tokyo := mustLoc(t, "Asia/Tokyo")

	// CRON_TZ overrides the location of the time passed in.
	s, err := ParseStandard("CRON_TZ=Asia/Tokyo 0 9 * * *")
	if !testutils.NoError(t, err) {
		return
	}
	from := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC) // 09:00 in Tokyo
	got := s.Next(from)
	testutils.Equal(t, time.Date(2020, 1, 2, 9, 0, 0, 0, tokyo).UTC(), got.UTC())

	// A time in another zone must be returned in the caller's location.
	got = s.Next(from.In(ny))
	testutils.Equal(t, time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC), got.UTC())

	// TZ= prefix is equivalent.
	s2, err := ParseStandard("TZ=Asia/Tokyo 0 9 * * *")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, got.UTC(), s2.Next(from).UTC())

	_, err = ParseStandard("CRON_TZ=Not/AZone 0 9 * * *")
	testutils.Error(t, err)
}

func TestNextDST(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	sched := func(spec string) Schedule {
		s, err := NewParser(Minute | Hour | Dom | Month | Dow).Parse("CRON_TZ=America/New_York " + spec)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	ds := func(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, ny) }

	// Spring forward 2021-03-14: 02:00 EST jumps to 03:00 EDT.
	// A daily 02:30 job has no 02:30 that day; it must not run twice or hang.
	s := sched("30 2 * * *")
	// The nonexistent 02:30 is skipped: the job runs on the next day that has it.
	got := s.Next(ds(2021, 3, 13, 12, 0))
	testutils.Equal(t, ds(2021, 3, 15, 2, 30).UTC(), got.UTC())
	testutils.Equal(t, ds(2021, 3, 16, 2, 30).UTC(), s.Next(got).UTC())
	// The day before the gap runs normally.
	testutils.Equal(t, ds(2021, 3, 13, 2, 30).UTC(), s.Next(ds(2021, 3, 13, 0, 0)).UTC())

	// Hourly across spring forward: 01:00 EST -> 03:00 EDT (02:00 does not exist).
	h := sched("0 * * * *")
	testutils.Equal(t, ds(2021, 3, 14, 3, 0).UTC(), h.Next(ds(2021, 3, 14, 1, 0)).UTC())

	// Daily midnight across spring forward keeps local midnight.
	d := sched("0 0 * * *")
	testutils.Equal(t, ds(2021, 3, 14, 0, 0).UTC(), d.Next(ds(2021, 3, 13, 0, 0)).UTC())
	testutils.Equal(t, ds(2021, 3, 15, 0, 0).UTC(), d.Next(ds(2021, 3, 14, 0, 0)).UTC())

	// Fall back 2021-11-07: 02:00 EDT becomes 01:00 EST. Hourly fires once
	// per wall hour, and the following midnight is still local midnight.
	f := sched("0 0 * * *")
	testutils.Equal(t, ds(2021, 11, 8, 0, 0).UTC(), f.Next(ds(2021, 11, 7, 0, 0)).UTC())
	g := sched("0 * * * *")
	n := ds(2021, 11, 7, 0, 0)
	for i := 0; i < 5; i++ {
		prev := n
		n = g.Next(n)
		testutils.Assert(t, n.After(prev))
		testutils.Equal(t, time.Hour, n.Sub(prev), "hourly step across fall back")
	}
}
