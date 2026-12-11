// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package stats

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestStateStringTitleVerbatim(t *testing.T) {
	p := New("100% done %s %d")
	if err := p.Set("a", "b"); err != nil {
		t.Fatal(err)
	}
	out := p.State().String()
	if !strings.Contains(out, "100% done %s %d @ ") {
		t.Errorf("title not verbatim in output:\n%s", out)
	}
	if strings.Contains(out, "%!") {
		t.Errorf("output contains format error:\n%s", out)
	}
}

func TestZeroValueProfiler(t *testing.T) {
	var p Profiler
	if v := p.Get("x"); v.String() != "" {
		t.Errorf("Get on missing key = %q", v.String())
	}
	if err := p.Set("a", "b"); err != nil {
		t.Fatal(err)
	}
	if got := p.Get("a").String(); got != "b" {
		t.Errorf("Get(a) = %q", got)
	}

	var q Profiler
	q.Update()
	st := q.State()
	if st.Get("goroutines.current").String() == "" {
		t.Error("expected goroutines.current after Update")
	}
	if st.Time().IsZero() {
		t.Error("expected state time to be set")
	}
	_ = st.String()

	var r Profiler
	_ = r.State()
}

func TestStateJSONRoundTrip(t *testing.T) {
	p := New("title % x")
	if err := p.Set("a", "b"); err != nil {
		t.Fatal(err)
	}
	orig := p.State()
	data, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	var got State
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.title != orig.title {
		t.Errorf("title = %q, want %q", got.title, orig.title)
	}
	if !got.time.Equal(orig.time.Truncate(1e9)) {
		t.Errorf("time = %v, want %v", got.time, orig.time)
	}
	if len(got.vars) != len(orig.vars) {
		t.Fatalf("vars len = %d, want %d", len(got.vars), len(orig.vars))
	}
	for k, v := range orig.vars {
		if got.Get(k).String() != v.String() {
			t.Errorf("var %s = %q, want %q", k, got.Get(k).String(), v.String())
		}
	}
}
