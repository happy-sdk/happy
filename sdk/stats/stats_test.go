// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package stats

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"encoding/json/v2"
	"github.com/happy-sdk/happy/pkg/vars"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestStateStringTitleVerbatim(t *testing.T) {
	p := New("100% done %s %d")
	if !testutils.NoError(t, p.Set("a", "b")) {
		t.FailNow()
	}
	out := p.State().String()
	testutils.Assert(t, strings.Contains(out, "100% done %s %d @ "), "title not verbatim in output:\n%s", out)
	testutils.Assert(t, !strings.Contains(out, "%!"), "output contains format error:\n%s", out)
}

func TestZeroValueProfiler(t *testing.T) {
	var p Profiler
	testutils.Equal(t, "", p.Get("x").String(), "Get on missing key")
	if !testutils.NoError(t, p.Set("a", "b")) {
		t.FailNow()
	}
	testutils.Equal(t, "b", p.Get("a").String(), "Get(a)")

	var q Profiler
	q.Update()
	st := q.State()
	testutils.NotEqual(t, "", st.Get("goroutines.current").String(), "expected goroutines.current after Update")
	testutils.Assert(t, !st.Time().IsZero(), "expected state time to be set")
	_ = st.String()

	var r Profiler
	_ = r.State()
}

func TestStateJSONRoundTrip(t *testing.T) {
	p := New("title % x")
	if !testutils.NoError(t, p.Set("a", "b")) {
		t.FailNow()
	}
	orig := p.State()
	data, err := json.Marshal(orig)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var got State
	if !testutils.NoError(t, json.Unmarshal(data, &got)) {
		t.FailNow()
	}
	testutils.Equal(t, orig.title, got.title, "title")
	testutils.Assert(t, got.time.Equal(orig.time.Truncate(1e9)), "time = %v, want %v", got.time, orig.time)
	if !testutils.Equal(t, len(orig.vars), len(got.vars), "vars len") {
		t.FailNow()
	}
	for k, v := range orig.vars {
		testutils.Equal(t, v.String(), got.Get(k).String(), "var %s", k)
	}
}

func TestSetTimeLocation(t *testing.T) {
	loc := time.FixedZone("test", 3*3600)
	p := New("t")
	p.SetTimeLocation(loc)
	p.Update()
	_, off := p.State().Time().Zone()
	testutils.Equal(t, 3*3600, off, "zone offset")

	// A nil location falls back to UTC.
	p.SetTimeLocation(nil)
	p.Update()
	_, off = p.State().Time().Zone()
	testutils.Equal(t, 0, off, "nil location is UTC")
}

func TestStateAccessors(t *testing.T) {
	p := New("t")
	if !testutils.NoError(t, p.Set("a", "1")) || !testutils.NoError(t, p.Set("b", "2")) {
		return
	}
	st := p.State()
	got := map[string]string{}
	st.Range(func(v vars.Variable) { got[v.Name()] = v.String() })
	testutils.Equal(t, "1", got["a"])
	testutils.Equal(t, "2", got["b"])
	testutils.Equal(t, len(st.Vars()), len(got), "Range visits every var")
	testutils.Equal(t, "1", st.Vars()["a"].String())
	testutils.Equal(t, "", st.Get("missing").String())

	var zero State
	zero.Range(func(vars.Variable) { t.Error("zero state has no vars") })
	testutils.Equal(t, "", zero.Get("a").String())
	testutils.Assert(t, zero.Vars() == nil, "zero Vars is nil")
}

func TestStateStringSorted(t *testing.T) {
	st := State{
		title: "T",
		time:  time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		vars:  map[string]vars.Variable{},
	}
	for _, k := range []string{"zeta", "alpha", "mid"} {
		v, err := vars.New(k, "v-"+k, true)
		if !testutils.NoError(t, err) {
			return
		}
		st.vars[k] = v
	}
	out := st.String()
	testutils.Assert(t, strings.Contains(out, "T @ 2026-01-02T03:04:05Z"), "title and time:\n%s", out)
	a, m, z := strings.Index(out, "alpha"), strings.Index(out, "mid"), strings.Index(out, "zeta")
	testutils.Assert(t, a >= 0 && a < m && m < z, "rows sorted by key:\n%s", out)
	testutils.Assert(t, strings.Contains(out, "METRIC") && strings.Contains(out, "VALUE"), "header:\n%s", out)
}

func TestStateUnmarshalJSONErrors(t *testing.T) {
	var st State
	testutils.Error(t, json.Unmarshal([]byte(`{"title":`), &st))
	testutils.Error(t, json.Unmarshal([]byte(`{"title":"t","time":"nope","vars":{}}`), &st))
	testutils.Error(t, json.Unmarshal([]byte(`{"title":"t","time":"2026-01-02T03:04:05Z","vars":{"":"x"}}`), &st))
}

func TestProfilerConcurrentUpdates(t *testing.T) {
	p := New("t")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				p.Update()
				_ = p.Set(fmt.Sprintf("k%d", i), i)
				_ = p.Get("goroutines.current")
				_ = p.State().String()
			}
		}()
	}
	wg.Wait()
	st := p.State()
	for i := range 8 {
		testutils.Equal(t, strconv.Itoa(i), st.Get(fmt.Sprintf("k%d", i)).String())
	}
	testutils.Assert(t, st.Get("goroutines.min").Int() <= st.Get("goroutines.max").Int(), "min <= max")
}
