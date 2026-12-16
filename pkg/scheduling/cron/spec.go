// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors
package cron

import (
	"math/bits"
	"time"
)

// ScheduleSpec specifies a duty cycle (to the second granularity), based on a
// traditional crontab specification. It is computed initially and stored as bit sets.
type ScheduleSpec struct {
	Second, Minute, Hour, Dom, Month, Dow uint64

	// Location overrides the time zone for this schedule. A nil Location
	// (or time.Local) means the location of the time passed to Next is used.
	Location *time.Location

	Disabled bool
}

// bounds provides a range of acceptable values (plus a map of name to value).
type bounds struct {
	min, max uint
	names    map[string]uint
}

// The bounds for each field.
var (
	seconds = bounds{0, 59, nil}
	minutes = bounds{0, 59, nil}
	hours   = bounds{0, 23, nil}
	dom     = bounds{1, 31, nil}
	months  = bounds{1, 12, map[string]uint{
		"jan": 1,
		"feb": 2,
		"mar": 3,
		"apr": 4,
		"may": 5,
		"jun": 6,
		"jul": 7,
		"aug": 8,
		"sep": 9,
		"oct": 10,
		"nov": 11,
		"dec": 12,
	}}
	dow = bounds{0, 6, map[string]uint{
		"sun": 0,
		"mon": 1,
		"tue": 2,
		"wed": 3,
		"thu": 4,
		"fri": 5,
		"sat": 6,
	}}
)

const (
	firstDowBit = 1 << 60
	lastDomBit  = 1 << 61
	lastDowBit  = 1 << 62
	starBit     = 1 << 63
)

// Next returns the next time this schedule is activated, greater than the given
// time.  If no time can be found to satisfy the schedule, return the zero time.
func (s *ScheduleSpec) Next(t time.Time) time.Time {
	if s.Disabled {
		return time.Time{}
	}

	// Convert to schedule's timezone, preserving original timezone for return.
	origLocation := t.Location()
	loc := s.Location
	if loc == nil || loc == time.Local {
		loc = t.Location()
	} else {
		t = t.In(loc)
	}

	// Start at the next second.
	t = t.Add(1*time.Second - time.Duration(t.Nanosecond())*time.Nanosecond)

	// If no time is found within five years, return zero.
	yearLimit := t.Year() + 5

	// Track if a field has been incremented.
	added := false

WRAP:
	if t.Year() > yearLimit {
		return time.Time{}
	}

	// Handle last-day-of-month case.
	if s.Dom&lastDomBit != 0 {
		year, month, day := t.Date()
		// Calculate last day of the current month.
		lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
		// If current day is past the last day or after midnight on the last day, move to next month's last day.
		if day > lastDay || (day == lastDay && s.dayOver(t)) {
			t = time.Date(year, month+1, 1, 0, 0, 0, 0, loc)
			// Re-derive year along with month: time.Date already rolled the
			// year forward on a December->January overflow, but year here
			// is a local copy that must be refreshed too, or the
			// recalculated lastDay/t below silently use the old year.
			year, month, _ = t.Date()
			lastDay = time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
			added = true
		}
		// Move to the last day, keeping the time of day when already on it.
		t = toDay(t, year, month, lastDay, loc)
	}

	// Handle last-weekday case.
	year, month, day := t.Date()
	if s.Dow&lastDowBit != 0 {
		// Find the last workday (Monday-Friday) or specific weekday in the month.
		dowBits := s.Dow &^ lastDowBit // Clear lastDowBit
		lastDowDay := lastDowOfMonth(year, month, dowBits, loc)
		// If current day is past the last Dow or after midnight on that day, move to next month.
		if day > lastDowDay || (day == lastDowDay && s.dayOver(t)) {
			t = time.Date(year, month+1, 1, 0, 0, 0, 0, loc)
			year, month, _ = t.Date()
			lastDowDay = lastDowOfMonth(year, month, dowBits, loc)
			added = true
		}
		// Move to the last Dow, keeping the time of day when already on it.
		t = toDay(t, year, month, lastDowDay, loc)
	}

	// Handle first-weekday case (e.g., @firstweekday).
	isFirstWeekday := s.Dow&firstDowBit != 0
	if isFirstWeekday {
		year, month, day := t.Date()
		// Find the first workday in the current month.
		dowBits := s.Dow &^ firstDowBit
		firstDowDay := firstDowOfMonth(year, month, dowBits, loc)
		// If current day is past the first workday or after midnight on that day, move to next month.
		if day > firstDowDay || (day == firstDowDay && s.dayOver(t)) {
			t = time.Date(year, month+1, 1, 0, 0, 0, 0, loc)
			// See the analogous fix above: year must be refreshed too on a
			// December->January rollover, not just month.
			year, month, _ = t.Date()
			firstDowDay = firstDowOfMonth(year, month, dowBits, loc)
			added = true
		}
		// Move to the first workday, keeping the time of day when already on it.
		t = toDay(t, year, month, firstDowDay, loc)
	}

	// Find the first applicable month.
	monthAdvanced := false
	for 1<<uint(t.Month())&s.Month == 0 {
		added = true
		monthAdvanced = true
		// Always step from the 1st so that day overflow cannot skip a month.
		t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
		if t.Month() == time.January {
			goto WRAP
		}
	}
	if monthAdvanced && (isFirstWeekday || s.Dom&lastDomBit != 0 || s.Dow&lastDowBit != 0) {
		// Snap to the special day (last day, last Dow, first workday) of the
		// selected month instead of leaving t on the 1st.
		goto WRAP
	}

	// Handle non-last-day/non-last-Dow/non-first-weekday day matching.
	if s.Dom&lastDomBit == 0 && s.Dow&lastDowBit == 0 && !isFirstWeekday {
		for !dayMatches(s, t) {
			if !added {
				added = true
				t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
			}
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			if t.Hour() != 0 { // Handle DST transitions.
				if t.Hour() > 12 {
					t = t.Add(time.Duration(24-t.Hour()) * time.Hour)
				} else {
					t = t.Add(time.Duration(-t.Hour()) * time.Hour)
				}
			}
			if t.Day() == 1 {
				goto WRAP
			}
		}
	}

	// Find matching hour.
	for 1<<uint(t.Hour())&s.Hour == 0 {
		if !added {
			added = true
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, loc)
		}
		t = stepTo(t, time.Hour, time.Hour)
		if t.Hour() == 0 {
			t = s.snapSpecialDay(t, loc)
			goto WRAP
		}
	}

	// Find matching minute.
	for 1<<uint(t.Minute())&s.Minute == 0 {
		if !added {
			added = true
			t = t.Truncate(time.Minute)
		}
		t = stepTo(t, time.Minute, time.Minute)
		if t.Minute() == 0 {
			t = s.snapSpecialDay(t, loc)
			goto WRAP
		}
	}

	// Find matching second.
	for 1<<uint(t.Second())&s.Second == 0 {
		if !added {
			added = true
			t = t.Truncate(time.Second)
		}
		t = t.Add(1 * time.Second)
		if t.Second() == 0 {
			t = s.snapSpecialDay(t, loc)
			goto WRAP
		}
	}

	return t.In(origLocation)
}

// dayOver reports whether t is later than the last time of day the schedule
// fires, so that nothing remains on t's day.
func (s *ScheduleSpec) dayOver(t time.Time) bool {
	h := bits.Len64(fieldBits(s.Hour, hours)) - 1
	m := bits.Len64(fieldBits(s.Minute, minutes)) - 1
	sec := bits.Len64(fieldBits(s.Second, seconds)) - 1
	if h < 0 || m < 0 || sec < 0 {
		return true
	}
	last := h*3600 + m*60 + sec
	return t.Hour()*3600+t.Minute()*60+t.Second() > last
}

// toDay returns t unchanged when it already is on the given day, otherwise
// midnight on that day.
func toDay(t time.Time, year int, month time.Month, day int, loc *time.Location) time.Time {
	if y, mo, d := t.Date(); y == year && mo == month && d == day {
		return t
	}
	return time.Date(year, month, day, 0, 0, 0, 0, loc)
}

// Interval returns the shortest duration between consecutive times the schedule
// would trigger, or -1 when the schedule is disabled.
//
// For Second, Minute and Hour the result is exact: the smallest circular gap
// between set values of the finest field that has more than one value (wrapping
// around the field's range), or one full period of that field when it has a
// single value and every finer field has a single value too. For example
// "@hourly" is 1h, "0 0 * * *" is 24h and "*/5 * * * *" is 5m.
//
// Day and month fields are approximated, because real gaps depend on the calendar:
//   - Dow gaps are exact in days (a single weekday is 7 days).
//   - Dom gaps between listed days are exact in days; a single day, or any
//     "L" (last day / last weekday of month) expression, counts a month as the
//     shortest one, 28 days.
//   - Month: when the days recur at most monthly, each month step counts as
//     28 days and a single month counts as 365 days.
//   - If both Dom and Dow are restricted, the smaller of the two is returned.
func (s *ScheduleSpec) Interval() time.Duration {
	if s.Disabled {
		return -1
	}
	const day = 24 * time.Hour
	const month = 28 * day

	if g, ok := multiGap(s.Second, seconds); ok {
		return time.Duration(g) * time.Second
	}
	if g, ok := multiGap(s.Minute, minutes); ok {
		return time.Duration(g) * time.Minute
	}
	if g, ok := multiGap(s.Hour, hours); ok {
		return time.Duration(g) * time.Hour
	}

	// Single time of day: the period is determined by the day/month fields.
	domFull := isFull(s.Dom, dom)
	dowFull := isFull(s.Dow, dow)
	if domFull && dowFull {
		return day
	}
	period := time.Duration(-1)
	use := func(d time.Duration) {
		if period < 0 || d < period {
			period = d
		}
	}
	if !domFull {
		if s.Dom&lastDomBit != 0 {
			use(month)
		} else if g, ok := multiGap(s.Dom, dom); ok {
			use(time.Duration(g) * day)
		} else {
			use(month)
		}
	}
	if !dowFull {
		if s.Dow&(lastDowBit|firstDowBit) != 0 {
			use(month)
		} else if g, ok := multiGap(s.Dow, dow); ok {
			use(time.Duration(g) * day)
		} else {
			use(7 * day)
		}
	}
	if period >= month && !isFull(s.Month, months) {
		if g, ok := multiGap(s.Month, months); ok {
			return time.Duration(g) * month
		}
		return 365 * day
	}
	return period
}

// fieldBits strips the special (star, last) bits and bits outside the bounds.
func fieldBits(v uint64, r bounds) uint64 {
	return v & getBits(r.min, r.max, 1)
}

func isFull(v uint64, r bounds) bool {
	return fieldBits(v, r) == getBits(r.min, r.max, 1)
}

// multiGap returns the smallest circular gap between set values of the field
// and true when more than one value is set. With one or no values it returns false.
func multiGap(v uint64, r bounds) (uint, bool) {
	v = fieldBits(v, r)
	if bits.OnesCount64(v) < 2 {
		return 0, false
	}
	size := r.max - r.min + 1
	first, prev := uint(0), uint(0)
	min := size
	seen := false
	for i := r.min; i <= r.max; i++ {
		if v&(1<<i) == 0 {
			continue
		}
		if !seen {
			first, seen = i, true
		} else if i-prev < min {
			min = i - prev
		}
		prev = i
	}
	if wrap := first + size - prev; wrap < min {
		min = wrap
	}
	return min, true
}

func (s *ScheduleSpec) IsDisabled() bool {
	return s.Disabled
}

// firstDowOfMonth returns the first day of the month that falls on one of the
// weekdays in dowBits (firstDowBit must already be cleared). When dowBits is
// Monday-Friday it returns the first workday of the month.
func firstDowOfMonth(year int, month time.Month, dowBits uint64, loc *time.Location) int {
	for day := 1; day < 7; day++ {
		wd := uint(time.Date(year, month, day, 0, 0, 0, 0, loc).Weekday())
		if dowBits&(1<<wd) != 0 {
			return day
		}
	}
	return 7
}

// dayMatches returns true if the schedule's day-of-week and day-of-month
// restrictions are satisfied by the given time.
//
//	func dayMatches(s *ScheduleSpec, t time.Time) bool {
//		return (s.Dom&(1<<uint(t.Day())) != 0 || s.Dom&starBit != 0) &&
//			(s.Dow&(1<<uint(t.Weekday())) != 0 || s.Dow&starBit != 0)
//	}
func dayMatches(s *ScheduleSpec, t time.Time) bool {
	domMatch := 1<<uint(t.Day())&s.Dom > 0
	dowMatch := 1<<uint(t.Weekday())&s.Dow > 0
	if s.Dom&starBit > 0 || s.Dow&starBit > 0 {
		return domMatch && dowMatch
	}
	return domMatch || dowMatch
}

// Expression is a cron spec string (e.g. "@daily" or "0 6 * * *") that can be
// stored as a setting; it is not validated until passed to a Parser.
type Expression string

// MarshalSetting converts the Expression setting to a byte slice for storage or transmission.
func (e *Expression) MarshalSetting() ([]byte, error) {
	// Simply cast the String to a byte slice.
	return []byte(*e), nil
}

// UnmarshalSetting updates the Expression setting from a byte slice, typically read from storage or received in a message.
func (e *Expression) UnmarshalSetting(data []byte) error {
	*e = Expression(data)
	return nil
}

// String returns Expression string
func (e Expression) String() string {
	return string(e)
}

func annual(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      1 << dom.min,
		Month:    1 << months.min,
		Dow:      all(dow),
		Location: loc,
	}
}

func quarterly(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      1 << dom.min,
		Month:    (1 << 1) | (1 << 4) | (1 << 7) | (1 << 10), // Jan, Apr, Jul, Oct
		Dow:      all(dow),
		Location: loc,
	}
}

func monthly(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      1 << dom.min,
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func lastday(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      getBits(28, 31, 1) | lastDomBit, // Possible last days, flagged as 'L'
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func lastweekday(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      all(dom),
		Month:    all(months),
		Dow:      getBits(1, 5, 1) | lastDowBit, // Last workday (Mon-Fri)
		Location: loc,
	}
}

func firstweekday(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      all(dom),
		Month:    all(months),
		Dow:      getBits(1, 5, 1) | firstDowBit, // First workday (Mon-Fri)
		Location: loc,
	}
}

func weekly(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      all(dom),
		Month:    all(months),
		Dow:      1 << dow.min,
		Location: loc,
	}
}

func weekdays(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min, // 0 seconds
		Minute:   1 << minutes.min, // 0 minutes
		Hour:     1 << hours.min,   // 0 hours (midnight)
		Dom:      all(dom),         // Any day of month
		Month:    all(months),      // Any month
		Dow:      getBits(1, 5, 1), // Monday (1) to Friday (5)
		Location: loc,
	}
}

func weekends(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,    // 0 seconds
		Minute:   1 << minutes.min,    // 0 minutes
		Hour:     1 << hours.min,      // 0 hours (midnight)
		Dom:      all(dom),            // Any day of month
		Month:    all(months),         // Any month
		Dow:      (1 << 0) | (1 << 6), // Sunday (0) and Saturday (6)
		Location: loc,
	}
}

func midnight(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << hours.min,
		Dom:      all(dom),
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func noon(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     1 << 12, // 12:00
		Dom:      all(dom),
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

func hourly(loc *time.Location) *ScheduleSpec {
	return &ScheduleSpec{
		Second:   1 << seconds.min,
		Minute:   1 << minutes.min,
		Hour:     all(hours),
		Dom:      all(dom),
		Month:    all(months),
		Dow:      all(dow),
		Location: loc,
	}
}

// lastDowOfMonth returns the last day of the month that falls on one of the
// weekdays in dowBits (lastDowBit must already be cleared). When dowBits is
// Monday-Friday it returns the last workday of the month.
func lastDowOfMonth(year int, month time.Month, dowBits uint64, loc *time.Location) int {
	day := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
	for ; day > 1; day-- {
		wd := uint(time.Date(year, month, day, 0, 0, 0, 0, loc).Weekday())
		if dowBits&(1<<wd) != 0 {
			break
		}
	}
	return day
}

// snapSpecialDay moves t to midnight of the special day (last day, last Dow or
// first weekday) of t's month, according to the schedule.
func (s *ScheduleSpec) snapSpecialDay(t time.Time, loc *time.Location) time.Time {
	year, month, _ := t.Date()
	switch {
	case s.Dom&lastDomBit != 0:
		return time.Date(year, month+1, 0, 0, 0, 0, 0, loc)
	case s.Dow&lastDowBit != 0:
		return time.Date(year, month, lastDowOfMonth(year, month, s.Dow&^lastDowBit, loc), 0, 0, 0, 0, loc)
	case s.Dow&firstDowBit != 0:
		return time.Date(year, month, firstDowOfMonth(year, month, s.Dow&^firstDowBit, loc), 0, 0, 0, 0, loc)
	}
	return t
}

// stepTo advances t by one unit and re-anchors the result to the start of that
// unit (unit is time.Hour or time.Minute). In zones whose DST change is not a
// whole hour the step lands off the boundary, and continuing from there would
// step over the boundary of the following unit. When re-anchoring would not
// move forward (the start of the unit lies before t) the result is rounded up
// instead.
func stepTo(t time.Time, step, unit time.Duration) time.Time {
	n := t.Add(step)
	var off time.Duration
	if unit == time.Hour {
		off = time.Duration(n.Minute())*time.Minute + time.Duration(n.Second())*time.Second + time.Duration(n.Nanosecond())
	} else {
		off = time.Duration(n.Second())*time.Second + time.Duration(n.Nanosecond())
	}
	if off == 0 {
		return n
	}
	if a := n.Add(-off); a.After(t) {
		return a
	}
	return n.Add(unit - off)
}
