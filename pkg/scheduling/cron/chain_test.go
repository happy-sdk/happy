// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors
package cron

import (
	"io"
	"log"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func appendingJob(slice *[]int, value int) Job {
	var m sync.Mutex
	return JobFunc(func() {
		m.Lock()
		*slice = append(*slice, value)
		m.Unlock()
	})
}

func appendingWrapper(slice *[]int, value int) JobWrapper {
	return func(j Job) Job {
		return JobFunc(func() {
			appendingJob(slice, value).Run()
			j.Run()
		})
	}
}

func TestChain(t *testing.T) {
	var nums []int
	var (
		append1 = appendingWrapper(&nums, 1)
		append2 = appendingWrapper(&nums, 2)
		append3 = appendingWrapper(&nums, 3)
		append4 = appendingJob(&nums, 4)
	)
	NewChain(append1, append2, append3).Then(append4).Run()
	if !reflect.DeepEqual(nums, []int{1, 2, 3, 4}) {
		t.Error("unexpected order of calls:", nums)
	}
}

func TestChainRecover(t *testing.T) {
	panickingJob := JobFunc(func() {
		panic("panickingJob panics")
	})

	t.Run("panic exits job by default", func(t *testing.T) {
		defer func() {
			if err := recover(); err == nil {
				t.Errorf("panic expected, but none received")
			}
		}()
		NewChain().Then(panickingJob).
			Run()
	})

	t.Run("Recovering JobWrapper recovers", func(t *testing.T) {
		NewChain(Recover(PrintfLogger(log.New(io.Discard, "", 0)))).
			Then(panickingJob).
			Run()
	})

	t.Run("composed with the *IfStillRunning wrappers", func(t *testing.T) {
		NewChain(Recover(PrintfLogger(log.New(io.Discard, "", 0)))).
			Then(panickingJob).
			Run()
	})
}

// failsafe bounds every wait in these tests. It is never the thing a test
// decides on: a healthy run is signalled long before it expires.
const failsafe = 30 * time.Second

// syncJob is a Job that reports its progress through channels. If gate is
// non-nil the job blocks after it started until gate is closed.
type syncJob struct {
	gate     chan struct{}
	startedC chan struct{}
	doneC    chan struct{}

	m        sync.Mutex
	started  int
	done     int
	inflight int
	maxCon   int
	events   []string
}

func newSyncJob(gated bool) *syncJob {
	j := &syncJob{
		startedC: make(chan struct{}, 64),
		doneC:    make(chan struct{}, 64),
	}
	if gated {
		j.gate = make(chan struct{})
	}
	return j
}

func (j *syncJob) Run() {
	j.m.Lock()
	j.started++
	j.inflight++
	j.maxCon = max(j.maxCon, j.inflight)
	j.events = append(j.events, "start")
	j.m.Unlock()
	j.startedC <- struct{}{}

	if j.gate != nil {
		<-j.gate
	}

	j.m.Lock()
	j.done++
	j.inflight--
	j.events = append(j.events, "done")
	j.m.Unlock()
	j.doneC <- struct{}{}
}

func (j *syncJob) Started() int {
	j.m.Lock()
	defer j.m.Unlock()
	return j.started
}

func (j *syncJob) Done() int {
	j.m.Lock()
	defer j.m.Unlock()
	return j.done
}

func (j *syncJob) MaxConcurrent() int {
	j.m.Lock()
	defer j.m.Unlock()
	return j.maxCon
}

func (j *syncJob) Events() []string {
	j.m.Lock()
	defer j.m.Unlock()
	return append([]string(nil), j.events...)
}

func waitSignal(t *testing.T, c <-chan struct{}, what string) bool {
	t.Helper()
	select {
	case <-c:
		return true
	case <-time.After(failsafe):
		t.Errorf("timed out waiting for %s", what)
		return false
	}
}

func TestChainDelayIfStillRunning(t *testing.T) {
	t.Run("runs immediately", func(t *testing.T) {
		j := newSyncJob(false)
		wrappedJob := NewChain(DelayIfStillRunning(DiscardLogger)).Then(j)
		go wrappedJob.Run()
		if !waitSignal(t, j.doneC, "job to finish") {
			return
		}
		testutils.Equal(t, 1, j.Done(), "job runs once, immediately")
	})

	t.Run("second run immediate if first done", func(t *testing.T) {
		j := newSyncJob(false)
		wrappedJob := NewChain(DelayIfStillRunning(DiscardLogger)).Then(j)
		go wrappedJob.Run()
		if !waitSignal(t, j.doneC, "first run to finish") {
			return
		}
		go wrappedJob.Run()
		if !waitSignal(t, j.doneC, "second run to finish") {
			return
		}
		testutils.Equal(t, 2, j.Done(), "both runs completed")
		testutils.Equal(t, 2, j.Started(), "both runs started")
	})

	t.Run("second run delayed if first not done", func(t *testing.T) {
		j := newSyncJob(true)
		attempted := make(chan struct{}, 1)
		probe := func(next Job) Job {
			return JobFunc(func() {
				attempted <- struct{}{}
				next.Run()
			})
		}
		wrappedJob := NewChain(DelayIfStillRunning(DiscardLogger)).Then(j)
		probed := NewChain(probe).Then(wrappedJob)

		go wrappedJob.Run()
		if !waitSignal(t, j.startedC, "first run to start") {
			return
		}
		// Second run is requested while the first is still blocked.
		go probed.Run()
		if !waitSignal(t, attempted, "second run to be requested") {
			return
		}
		testutils.Equal(t, 1, j.Started(), "only first run started while it is blocked")
		testutils.Equal(t, 0, j.Done(), "first run not finished")

		close(j.gate)
		if !waitSignal(t, j.doneC, "first run to finish") {
			return
		}
		if !waitSignal(t, j.doneC, "second run to finish") {
			return
		}
		testutils.Equal(t, 2, j.Started(), "both runs started")
		testutils.Equal(t, 2, j.Done(), "both runs done")
		testutils.Equal(t, 1, j.MaxConcurrent(), "runs never overlapped")
		testutils.Equal(t, "start,done,start,done", strings.Join(j.Events(), ","), "runs serialised")
	})
}

func TestChainSkipIfStillRunning(t *testing.T) {
	t.Run("runs immediately", func(t *testing.T) {
		j := newSyncJob(false)
		wrappedJob := NewChain(SkipIfStillRunning(DiscardLogger)).Then(j)
		go wrappedJob.Run()
		if !waitSignal(t, j.doneC, "job to finish") {
			return
		}
		testutils.Equal(t, 1, j.Done(), "job runs once, immediately")
	})

	t.Run("second run immediate if first done", func(t *testing.T) {
		j := newSyncJob(false)
		wrappedJob := NewChain(SkipIfStillRunning(DiscardLogger)).Then(j)
		go wrappedJob.Run()
		if !waitSignal(t, j.doneC, "first run to finish") {
			return
		}
		go wrappedJob.Run()
		if !waitSignal(t, j.doneC, "second run to finish") {
			return
		}
		testutils.Equal(t, 2, j.Done(), "both runs completed")
	})

	t.Run("second run skipped if first not done", func(t *testing.T) {
		j := newSyncJob(true)
		wrappedJob := NewChain(SkipIfStillRunning(DiscardLogger)).Then(j)
		go wrappedJob.Run()
		if !waitSignal(t, j.startedC, "first run to start") {
			return
		}
		// The wrapper skips without blocking, so Run returns on this goroutine.
		wrappedJob.Run()
		testutils.Equal(t, 1, j.Started(), "second run did not start")
		testutils.Equal(t, 0, j.Done(), "first run not finished")

		close(j.gate)
		if !waitSignal(t, j.doneC, "first run to finish") {
			return
		}
		testutils.Equal(t, 1, j.Started(), "second run was skipped")
		testutils.Equal(t, 1, j.Done(), "only first run done")
	})

	t.Run("skip 10 jobs on rapid fire", func(t *testing.T) {
		j := newSyncJob(true)
		wrappedJob := NewChain(SkipIfStillRunning(DiscardLogger)).Then(j)
		go wrappedJob.Run()
		if !waitSignal(t, j.startedC, "first run to start") {
			return
		}
		for i := 0; i < 10; i++ {
			wrappedJob.Run()
		}
		close(j.gate)
		if !waitSignal(t, j.doneC, "first run to finish") {
			return
		}
		testutils.Equal(t, 1, j.Started(), "10 jobs dropped")
		testutils.Equal(t, 1, j.Done(), "1 job executed")
	})

	t.Run("different jobs independent", func(t *testing.T) {
		j1, j2 := newSyncJob(true), newSyncJob(true)
		chain := NewChain(SkipIfStillRunning(DiscardLogger))
		wrappedJob1 := chain.Then(j1)
		wrappedJob2 := chain.Then(j2)
		go wrappedJob1.Run()
		go wrappedJob2.Run()
		if !waitSignal(t, j1.startedC, "job 1 to start") || !waitSignal(t, j2.startedC, "job 2 to start") {
			return
		}
		for i := 0; i < 10; i++ {
			wrappedJob1.Run()
			wrappedJob2.Run()
		}
		close(j1.gate)
		close(j2.gate)
		if !waitSignal(t, j1.doneC, "job 1 to finish") || !waitSignal(t, j2.doneC, "job 2 to finish") {
			return
		}
		testutils.Equal(t, 1, j1.Done(), "job 1 executed once")
		testutils.Equal(t, 1, j2.Done(), "job 2 executed once")
		testutils.Equal(t, 1, j1.Started(), "job 1 overlapping runs skipped")
		testutils.Equal(t, 1, j2.Started(), "job 2 overlapping runs skipped")
	})
}
