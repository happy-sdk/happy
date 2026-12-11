// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package events

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/vars"
)

func TestNew(t *testing.T) {
	ev := New("scope", "key")
	if ev.Scope() != "scope" || ev.Key() != "key" {
		t.Errorf("got %q/%q", ev.Scope(), ev.Key())
	}
	if !ev.Time().IsZero() {
		t.Error("template event must have zero Time")
	}
	if ev.Payload() != nil {
		t.Error("template event must have no payload")
	}
}

func TestNewStringValueDoNotPanic(t *testing.T) {
	ev := New("s", "k")
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	if s := ev.String(); s != "" {
		t.Errorf("String() = %q, want empty", s)
	}
	if !ev.Value().Empty() {
		t.Error("Value() of template event should be empty")
	}
}

func TestCreateKeepsScopeKeyAndSetsTime(t *testing.T) {
	tpl := New("scope", "key")
	before := time.Now()
	ev := tpl.Create("val", nil)
	after := time.Now()
	if ev.Scope() != "scope" || ev.Key() != "key" {
		t.Errorf("got %q/%q", ev.Scope(), ev.Key())
	}
	if ev.Time().Before(before) || ev.Time().After(after) {
		t.Errorf("Time %v not in [%v,%v]", ev.Time(), before, after)
	}
	if ev.String() != "val" || ev.Value().String() != "val" {
		t.Errorf("value = %q", ev.String())
	}
	if ev.Payload() != nil {
		t.Error("nil payload should yield nil Payload")
	}
	if !tpl.Time().IsZero() {
		t.Error("Create must not mutate the template")
	}
}

func TestCreateWithPayload(t *testing.T) {
	m := new(vars.Map)
	if err := m.Store("a", "b"); err != nil {
		t.Fatal(err)
	}
	ev := New("s", "k").Create(nil, m)
	if ev.Payload() == nil {
		t.Fatal("expected payload")
	}
	if got := ev.Payload().Get("a").String(); got != "b" {
		t.Errorf("payload a = %q, want b", got)
	}
}

func TestCreateInvalidValueIsNilValue(t *testing.T) {
	ev := New("s", "k").Create(vars.NilValue, nil)
	if ev.Value() != vars.NilValue {
		t.Errorf("Value = %#v, want NilValue", ev.Value())
	}
	_ = ev.String() // must not panic
}
