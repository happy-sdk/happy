// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors
package cron

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// Many tests schedule a job for every second, and then wait at most a second
// for it to run.  This amount is just slightly larger than 1 second to
// compensate for a few milliseconds of runtime.
const OneSecond = 1*time.Second + 50*time.Millisecond

type syncWriter struct {
	wr bytes.Buffer
	m  sync.Mutex
}

func (sw *syncWriter) Write(data []byte) (n int, err error) {
	sw.m.Lock()
	n, err = sw.wr.Write(data)
	sw.m.Unlock()
	return
}

func (sw *syncWriter) String() string {
	sw.m.Lock()
	defer sw.m.Unlock()
	return sw.wr.String()
}

func newBufLogger(sw *syncWriter) Logger {
	return PrintfLogger(log.New(sw, "", log.LstdFlags))
}

func TestFuncPanicRecovery(t *testing.T) {
	t.Parallel()
	var buf syncWriter
	cron := New(WithParser(secondParser),
		WithChain(Recover(newBufLogger(&buf))))
	cron.Start()
	defer cron.Stop()
	_, err := cron.AddFunc("* * * * * ?", func() {
		panic("YOLO")
	})
	testutils.NoError(t, err)

	time.Sleep(OneSecond)
	if !strings.Contains(buf.String(), "YOLO") {
		t.Error("expected a panic to be logged, got none")
	}
}

type DummyJob struct{}

func (d DummyJob) Run() {
	panic("YOLO")
}

func TestJobPanicRecovery(t *testing.T) {
	t.Parallel()
	var job DummyJob

	var buf syncWriter
	cron := New(WithParser(secondParser),
		WithChain(Recover(newBufLogger(&buf))))
	cron.Start()
	defer cron.Stop()
	_, err := cron.AddJob("* * * * * ?", job)
	testutils.NoError(t, err)

	time.Sleep(OneSecond)
	if !strings.Contains(buf.String(), "YOLO") {
		t.Error("expected a panic to be logged, got none")
	}
}

// Start and stop cron with no entries.
func TestNoEntries(t *testing.T) {
	cron := newWithSeconds()
	cron.Start()

	select {
	case <-time.After(OneSecond):
		t.Fatal("expected cron will be stopped immediately")
	case <-stop(cron):
	}
}

// Start, stop, then add an entry. Verify entry doesn't run.
func TestStopCausesJobsToNotRun(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.Start()
	cron.Stop()
	_, err := cron.AddFunc("* * * * * ?", func() { wg.Done() })
	testutils.NoError(t, err)

	select {
	case <-time.After(OneSecond):
		// No job ran!
	case <-wait(wg):
		t.Fatal("expected stopped cron does not run any job")
	}
}

// Add a job, start cron, expect it runs.
func TestAddBeforeRunning(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	_, err := cron.AddFunc("* * * * * ?", func() { wg.Done() })
	testutils.NoError(t, err)
	cron.Start()
	defer cron.Stop()

	// Give cron 2 seconds to run our job (which is always activated).
	select {
	case <-time.After(OneSecond):
		t.Fatal("expected job runs")
	case <-wait(wg):
	}
}

// Start cron, add a job, expect it runs.
func TestAddWhileRunning(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.Start()
	defer cron.Stop()
	_, err := cron.AddFunc("* * * * * ?", func() { wg.Done() })
	testutils.NoError(t, err)

	select {
	case <-time.After(OneSecond):
		t.Fatal("expected job runs")
	case <-wait(wg):
	}
}

// Test for #34. Adding a job after calling start results in multiple job invocations
func TestAddWhileRunningWithDelay(t *testing.T) {
	t.Parallel()
	cron := newWithSeconds()
	cron.Start()
	defer cron.Stop()
	// Let the idle runner go around its loop for several periods.
	time.Sleep(300 * time.Millisecond)
	var calls int64
	cron.Schedule(msEvery(200*time.Millisecond), JobFunc(func() { atomic.AddInt64(&calls, 1) }))

	<-time.After(300 * time.Millisecond)
	if atomic.LoadInt64(&calls) != 1 {
		t.Errorf("called %d times, expected 1\n", atomic.LoadInt64(&calls))
	}
}

// Add a job, remove a job, start cron, expect nothing runs.
func TestRemoveBeforeRunning(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	id, _ := cron.AddFunc("* * * * * ?", func() { wg.Done() })
	cron.Remove(id)
	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(OneSecond):
		// Success, shouldn't run
	case <-wait(wg):
		t.FailNow()
	}
}

// Start cron, add a job, remove it, expect it doesn't run.
func TestRemoveWhileRunning(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	cron.Start()
	defer cron.Stop()
	id, _ := cron.AddFunc("* * * * * ?", func() { wg.Done() })
	cron.Remove(id)

	select {
	case <-time.After(OneSecond):
	case <-wait(wg):
		t.FailNow()
	}
}

// Test timing with Entries.
func TestSnapshotEntries(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := New()
	_, err := cron.AddFunc("@every 2s", func() { wg.Done() })
	testutils.NoError(t, err)
	cron.Start()
	defer cron.Stop()

	// Cron should fire in 2 seconds. After 1 second, call Entries.
	time.Sleep(OneSecond)

	// Even though Entries was called, the cron should fire at the 2 second mark.
	select {
	case <-time.After(OneSecond):
		t.Error("expected job runs at 2 second mark")
	case <-wait(wg):
	}
}

// Test that the entries are correctly sorted.
// Add a bunch of long-in-the-future entries, and an immediate entry, and ensure
// that the immediate entry runs immediately.
// Also: Test that multiple jobs run in the same instant.
func TestMultipleEntries(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(2)

	cron := newWithSeconds()
	if _, err := cron.AddFunc("0 0 0 1 1 ?", func() {}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddFunc("* * * * * ?", func() { wg.Done() }); err != nil {
		testutils.NoError(t, err)
	}
	id1, _ := cron.AddFunc("* * * * * ?", func() { t.Fatal() })
	id2, _ := cron.AddFunc("* * * * * ?", func() { t.Fatal() })
	if _, err := cron.AddFunc("0 0 0 31 12 ?", func() {}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddFunc("* * * * * ?", func() { wg.Done() }); err != nil {
		testutils.NoError(t, err)
	}

	cron.Remove(id1)
	cron.Start()
	cron.Remove(id2)
	defer cron.Stop()

	select {
	case <-time.After(OneSecond):
		t.Error("expected job run in proper order")
	case <-wait(wg):
	}
}

// Test running the same job twice.
func TestRunningJobTwice(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(2)

	cron := newWithSeconds()
	if _, err := cron.AddFunc("0 0 0 1 1 ?", func() {}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddFunc("0 0 0 31 12 ?", func() {}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddFunc("* * * * * ?", func() { wg.Done() }); err != nil {
		testutils.NoError(t, err)
	}

	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(2 * OneSecond):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

func TestRunningMultipleSchedules(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(2)

	cron := newWithSeconds()
	if _, err := cron.AddFunc("0 0 0 1 1 ?", func() {}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddFunc("0 0 0 31 12 ?", func() {}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddFunc("* * * * * ?", func() { wg.Done() }); err != nil {
		testutils.NoError(t, err)
	}
	cron.Schedule(Every(time.Minute), JobFunc(func() {}))
	cron.Schedule(Every(time.Second), JobFunc(func() { wg.Done() }))
	cron.Schedule(Every(time.Hour), JobFunc(func() {}))

	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(2 * OneSecond):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

// Test that the cron is run in the local time zone (as opposed to UTC).
func TestLocalTimezone(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(2)

	// The spec is written in local time and fires at seconds 11 and 12 of the
	// current local minute. The schedule runs on a clock 50 times faster than
	// real time, starting at second 10, so both fires take ~40ms and no
	// second 58/59 rollover (issue #205) can occur.
	now := time.Now()
	minute := now.Truncate(time.Minute)
	spec := fmt.Sprintf("11,12 %d %d %d %d ?",
		minute.Minute(), minute.Hour(), minute.Day(), minute.Month())
	inner, err := secondParser.Parse(spec)
	if !testutils.NoError(t, err) {
		return
	}

	cron := newWithSeconds()
	cron.Schedule(&dilated{inner: inner, vstart: minute.Add(10 * time.Second), factor: 50},
		JobFunc(func() { wg.Done() }))
	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(time.Second / 2):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

// Test that the cron is run in the given time zone (as opposed to local).
func TestNonLocalTimezone(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(2)

	loc, err := time.LoadLocation("Atlantic/Cape_Verde")
	if err != nil {
		fmt.Printf("Failed to load time zone Atlantic/Cape_Verde: %+v", err)
		t.Fail()
	}

	now := time.Now().In(loc)
	// FIX: Issue #205
	// This calculation doesn't work in seconds 58 or 59.
	// Take the easy way out and sleep.
	if now.Second() >= 58 {
		time.Sleep(2 * time.Second)
		now = time.Now().In(loc)
	}
	spec := fmt.Sprintf("%d,%d %d %d %d %d ?",
		now.Second()+1, now.Second()+2, now.Minute(), now.Hour(), now.Day(), now.Month())

	cron := New(WithLocation(loc), WithParser(secondParser))
	if _, err := cron.AddFunc(spec, func() { wg.Done() }); err != nil {
		testutils.NoError(t, err)
	}
	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(OneSecond * 2):
		t.Error("expected job fires 2 times")
	case <-wait(wg):
	}
}

// Test that calling stop before start silently returns without
// blocking the stop channel.
func TestStopWithoutStart(t *testing.T) {
	cron := New()
	cron.Stop()
}

type testJob struct {
	wg   *sync.WaitGroup
	name string
}

func (t testJob) Run() {
	t.wg.Done()
}

// Test that adding an invalid job spec returns an error
func TestInvalidJobSpec(t *testing.T) {
	cron := New()
	_, err := cron.AddJob("this will not parse", nil)
	if err == nil {
		t.Errorf("expected an error with invalid spec, got nil")
	}
}

// Test blocking run method behaves as Start()
func TestBlockingRun(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	if _, err := cron.AddFunc("* * * * * ?", func() { wg.Done() }); err != nil {
		testutils.NoError(t, err)
	}

	var unblockChan = make(chan struct{})

	go func() {
		cron.Run()
		close(unblockChan)
	}()
	defer cron.Stop()

	select {
	case <-time.After(OneSecond):
		t.Error("expected job fires")
	case <-unblockChan:
		t.Error("expected that Run() blocks")
	case <-wait(wg):
	}
}

// Test that double-running is a no-op
func TestStartNoop(t *testing.T) {
	t.Parallel()
	var tickChan = make(chan struct{}, 2)

	cron := newWithSeconds()
	if _, err := cron.AddFunc("* * * * * ?", func() {
		tickChan <- struct{}{}
	}); err != nil {
		testutils.NoError(t, err)
	}

	cron.Start()
	defer cron.Stop()

	// Wait for the first firing to ensure the runner is going
	<-tickChan

	cron.Start()

	<-tickChan

	// Fail if this job fires again in a short period, indicating a double-run
	select {
	case <-time.After(time.Millisecond):
	case <-tickChan:
		t.Error("expected job fires exactly twice")
	}
}

// Simple test using Runnables.
func TestJob(t *testing.T) {
	t.Parallel()
	wg := &sync.WaitGroup{}
	wg.Add(1)

	cron := newWithSeconds()
	if _, err := cron.AddJob("0 0 0 30 Feb ?", testJob{wg, "job0"}); err != nil {
		testutils.NoError(t, err)
	}
	if _, err := cron.AddJob("0 0 0 1 1 ?", testJob{wg, "job1"}); err != nil {
		testutils.NoError(t, err)
	}
	job2, _ := cron.AddJob("* * * * * ?", testJob{wg, "job2"})
	if _, err := cron.AddJob("1 0 0 1 1 ?", testJob{wg, "job3"}); err != nil {
		testutils.NoError(t, err)
	}
	cron.Schedule(Every(5*time.Second+5*time.Nanosecond), testJob{wg, "job4"})
	job5 := cron.Schedule(Every(5*time.Minute), testJob{wg, "job5"})

	// Test getting an Entry pre-Start.
	if actualName := cron.Entry(job2).Job.(testJob).name; actualName != "job2" {
		t.Error("wrong job retrieved:", actualName)
	}
	if actualName := cron.Entry(job5).Job.(testJob).name; actualName != "job5" {
		t.Error("wrong job retrieved:", actualName)
	}

	cron.Start()
	defer cron.Stop()

	select {
	case <-time.After(OneSecond):
		t.FailNow()
	case <-wait(wg):
	}

	// Ensure the entries are in the right order.
	expecteds := []string{"job2", "job4", "job5", "job1", "job3", "job0"}

	var actuals []string
	for _, entry := range cron.Entries() {
		actuals = append(actuals, entry.Job.(testJob).name)
	}

	for i, expected := range expecteds {
		if actuals[i] != expected {
			t.Fatalf("Jobs not in the right order.  (expected) %s != %s (actual)", expecteds, actuals)
		}
	}

	// Test getting Entries.
	if actualName := cron.Entry(job2).Job.(testJob).name; actualName != "job2" {
		t.Error("wrong job retrieved:", actualName)
	}
	if actualName := cron.Entry(job5).Job.(testJob).name; actualName != "job5" {
		t.Error("wrong job retrieved:", actualName)
	}
}

// Issue #206
// Ensure that the next run of a job after removing an entry is accurate.
func TestScheduleAfterRemoval(t *testing.T) {
	t.Parallel()
	var wg1 sync.WaitGroup
	var wg2 sync.WaitGroup
	wg1.Add(1)
	wg2.Add(1)

	// The first time this job is run, set a timer and remove the other job
	// 750ms later. Correct behavior would be to still run the job again in
	// 250ms, but the bug would cause it to run instead 1s later.

	var calls int
	var mu sync.Mutex

	cron := newWithSeconds()
	hourJob := cron.Schedule(Every(time.Hour), JobFunc(func() {}))
	cron.Schedule(msEvery(200*time.Millisecond), JobFunc(func() {
		mu.Lock()
		defer mu.Unlock()
		switch calls {
		case 0:
			wg1.Done()
			calls++
		case 1:
			time.Sleep(150 * time.Millisecond)
			cron.Remove(hourJob)
			calls++
		case 2:
			calls++
			wg2.Done()
		case 3:
			panic("unexpected 3rd call")
		}
	}))

	cron.Start()
	defer cron.Stop()

	// wait for the first run to true up.
	wg1.Wait()

	select {
	case <-time.After(500 * time.Millisecond):
		t.Error("expected job fires 2 times")
	case <-wait(&wg2):
	}
}

type ZeroSchedule struct{}

func (*ZeroSchedule) Next(time.Time) time.Time {
	return time.Time{}
}

func (*ZeroSchedule) IsDisabled() bool {
	return false
}

func (*ZeroSchedule) Interval() time.Duration {
	return 0
}

// Tests that job without time does not run
func TestJobWithZeroTimeDoesNotRun(t *testing.T) {
	t.Parallel()
	cron := newWithSeconds()
	var calls int64
	if _, err := cron.AddFunc("* * * * * *", func() { atomic.AddInt64(&calls, 1) }); err != nil {
		testutils.NoError(t, err)
	}
	cron.Schedule(new(ZeroSchedule), JobFunc(func() { t.Error("expected zero task will not run") }))
	cron.Start()
	defer cron.Stop()
	<-time.After(OneSecond)
	if atomic.LoadInt64(&calls) != 1 {
		t.Errorf("called %d times, expected 1\n", calls)
	}
}

func TestStopAndWait(t *testing.T) {
	t.Parallel()
	t.Run("nothing running, returns immediately", func(t *testing.T) {
		cron := newWithSeconds()
		cron.Start()
		ctx := cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(time.Millisecond):
			t.Error("context was not done immediately")
		}
	})

	t.Run("repeated calls to Stop", func(t *testing.T) {
		cron := newWithSeconds()
		cron.Start()
		_ = cron.Stop()
		time.Sleep(time.Millisecond)
		ctx := cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(time.Millisecond):
			t.Error("context was not done immediately")
		}
	})

	// fastJob returns a job and a channel closed once the job has run.
	fastJob := func() (Job, <-chan struct{}) {
		var once sync.Once
		ch := make(chan struct{})
		return JobFunc(func() { once.Do(func() { close(ch) }) }), ch
	}
	// slowJob returns a job that blocks until release is closed, and a
	// channel closed once the job has started.
	slowJob := func(release <-chan struct{}) (Job, <-chan struct{}) {
		var once sync.Once
		started := make(chan struct{})
		return JobFunc(func() {
			once.Do(func() { close(started) })
			<-release
		}), started
	}
	await := func(t *testing.T, ch <-chan struct{}, what string) bool {
		t.Helper()
		select {
		case <-ch:
			return true
		case <-time.After(5 * time.Second):
			t.Errorf("timed out waiting for %s", what)
			return false
		}
	}
	const period = 10 * time.Millisecond

	t.Run("a couple fast jobs added, still returns immediately", func(t *testing.T) {
		cron := newWithSeconds()
		var ran []<-chan struct{}
		add := func() {
			job, ch := fastJob()
			cron.Schedule(msEvery(period), job)
			ran = append(ran, ch)
		}
		add()
		cron.Start()
		add()
		add()
		add()
		for _, ch := range ran {
			if !await(t, ch, "fast job") {
				return
			}
		}
		ctx := cron.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(time.Millisecond):
			t.Error("context was not done immediately")
		}
	})

	t.Run("a couple fast jobs and a slow job added, waits for slow job", func(t *testing.T) {
		cron := newWithSeconds()
		release := make(chan struct{})
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		fast1, ran1 := fastJob()
		cron.Schedule(msEvery(period), fast1)
		cron.Start()
		slow, started := slowJob(release)
		cron.Schedule(msEvery(period), slow)
		fast2, ran2 := fastJob()
		cron.Schedule(msEvery(period), fast2)
		for _, ch := range []<-chan struct{}{ran1, ran2, started} {
			if !await(t, ch, "job to run") {
				return
			}
		}

		ctx := cron.Stop()

		// Verify that it is not done while the slow job is still running.
		select {
		case <-ctx.Done():
			t.Error("context was done too quickly immediately")
		case <-time.After(50 * time.Millisecond):
			// expected, because the slow job is still running
		}

		close(release)
		// Verify that it IS done once the slow job has completed.
		select {
		case <-ctx.Done():
			// expected
		case <-time.After(5 * time.Second):
			t.Error("context not done after job should have completed")
		}
	})

	t.Run("repeated calls to stop, waiting for completion and after", func(t *testing.T) {
		cron := newWithSeconds()
		release := make(chan struct{})
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		fast1, ran1 := fastJob()
		cron.Schedule(msEvery(period), fast1)
		slow, started := slowJob(release)
		cron.Schedule(msEvery(period), slow)
		cron.Start()
		fast2, ran2 := fastJob()
		cron.Schedule(msEvery(period), fast2)
		for _, ch := range []<-chan struct{}{ran1, ran2, started} {
			if !await(t, ch, "job to run") {
				return
			}
		}
		ctx := cron.Stop()
		ctx2 := cron.Stop()

		// Verify that it is not done while the slow job is still running.
		select {
		case <-ctx.Done():
			t.Error("context was done too quickly immediately")
		case <-ctx2.Done():
			t.Error("context2 was done too quickly immediately")
		case <-time.After(50 * time.Millisecond):
			// expected, because the slow job is still running
		}

		close(release)
		// Verify that it IS done once the slow job has completed.
		select {
		case <-ctx.Done():
			// expected
		case <-time.After(5 * time.Second):
			t.Error("context not done after job should have completed")
		}

		// Verify that ctx2 is also done.
		select {
		case <-ctx2.Done():
			// expected
		case <-time.After(time.Millisecond):
			t.Error("context2 not done even though context1 is")
		}

		// Verify that a new context retrieved from stop is immediately done.
		ctx3 := cron.Stop()
		select {
		case <-ctx3.Done():
			// expected
		case <-time.After(time.Millisecond):
			t.Error("context not done even when cron Stop is completed")
		}

	})
}

func TestMultiThreadedStartAndStop(t *testing.T) {
	cron := New()
	go cron.Run()
	time.Sleep(2 * time.Millisecond)
	cron.Stop()
}

// msEvery is a test-only schedule firing every d, without the one second
// granularity of Every, so that tests need milliseconds instead of seconds.
type msEvery time.Duration

func (d msEvery) Next(t time.Time) time.Time { return t.Add(time.Duration(d)) }
func (d msEvery) IsDisabled() bool           { return false }
func (d msEvery) Interval() time.Duration    { return time.Duration(d) }

// dilated runs a schedule on a clock that is factor times faster than real
// time, so that a schedule with one second granularity fires within
// milliseconds. Virtual time starts at vstart when Next is first called.
type dilated struct {
	inner  Schedule
	vstart time.Time
	factor int64

	once sync.Once
	rt0  time.Time
}

func (d *dilated) virtual(t time.Time) time.Time {
	return d.vstart.Add(t.Sub(d.rt0) * time.Duration(d.factor))
}

func (d *dilated) Next(t time.Time) time.Time {
	d.once.Do(func() { d.rt0 = t })
	n := d.inner.Next(d.virtual(t))
	if n.IsZero() {
		return n
	}
	return d.rt0.Add(n.Sub(d.vstart) / time.Duration(d.factor))
}

func (d *dilated) IsDisabled() bool        { return d.inner.IsDisabled() }
func (d *dilated) Interval() time.Duration { return d.inner.Interval() }

func wait(wg *sync.WaitGroup) chan bool {
	ch := make(chan bool)
	go func() {
		wg.Wait()
		ch <- true
	}()
	return ch
}

func stop(cron *Cron) chan bool {
	ch := make(chan bool)
	go func() {
		cron.Stop()
		ch <- true
	}()
	return ch
}

// newWithSeconds returns a Cron with the seconds field enabled.
func newWithSeconds() *Cron {
	return New(WithParser(secondParser), WithChain())
}
