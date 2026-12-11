// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package stats

import (
	"encoding/json/v2"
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
