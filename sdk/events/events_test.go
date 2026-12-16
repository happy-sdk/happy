// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package events

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func TestNew(t *testing.T) {
	ev := New("scope", "key")
	testutils.Assert(t, ev.Scope() == "scope" && ev.Key() == "key", "got %q/%q", ev.Scope(), ev.Key())
	testutils.Assert(t, ev.Time().IsZero(), "template event must have zero Time")
	testutils.Assert(t, ev.Payload() == nil, "template event must have no payload")
}

func TestNewStringValueDoNotPanic(t *testing.T) {
	ev := New("s", "k")
	defer func() {
		if r := recover(); r != nil {
			testutils.Assert(t, false, "panic: %v", r)
			t.FailNow()
		}
	}()
	testutils.Equal(t, "", ev.String(), "String()")
	testutils.Assert(t, ev.Value().Empty(), "Value() of template event should be empty")
}

func TestCreateKeepsScopeKeyAndSetsTime(t *testing.T) {
	tpl := New("scope", "key")
	before := time.Now()
	ev := tpl.Create("val", nil)
	after := time.Now()
	testutils.Assert(t, ev.Scope() == "scope" && ev.Key() == "key", "got %q/%q", ev.Scope(), ev.Key())
	testutils.Assert(t, !ev.Time().Before(before) && !ev.Time().After(after), "Time %v not in [%v,%v]", ev.Time(), before, after)
	testutils.Assert(t, ev.String() == "val" && ev.Value().String() == "val", "value = %q", ev.String())
	testutils.Assert(t, ev.Payload() == nil, "nil payload should yield nil Payload")
	testutils.Assert(t, tpl.Time().IsZero(), "Create must not mutate the template")
}

func TestCreateWithPayload(t *testing.T) {
	m := new(vars.Map)
	if !testutils.NoError(t, m.Store("a", "b")) {
		t.FailNow()
	}
	ev := New("s", "k").Create(nil, m)
	if !testutils.Assert(t, ev.Payload() != nil, "expected payload") {
		t.FailNow()
	}
	testutils.Equal(t, "b", ev.Payload().Get("a").String(), "payload a")
}

func TestCreateInvalidValueIsNilValue(t *testing.T) {
	ev := New("s", "k").Create(vars.NilValue, nil)
	testutils.Assert(t, ev.Value() == vars.NilValue, "Value = %#v, want NilValue", ev.Value())
	_ = ev.String() // must not panic
}

func TestCreateLogsUnreadablePayload(t *testing.T) {
	bad, verr := vars.New("bad", nil, false)
	testutils.Assert(t, verr != nil, "vars.New(nil) should fail")
	m := new(vars.Map)
	// Map.Store accepts a Variable carrying an invalid value as is.
	if !testutils.NoError(t, m.Store("bad", bad)) {
		return
	}

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	tests := []struct {
		scope, key, want string
	}{
		{"scope", "key", "key(scope): "},
		{"", "key", "key: "},
	}
	for _, tt := range tests {
		buf.Reset()
		ev := New(tt.scope, tt.key).Create("v", m)
		testutils.Assert(t, strings.Contains(buf.String(), tt.want), "log %q lacks %q", buf.String(), tt.want)
		testutils.Assert(t, !strings.Contains(buf.String(), "key(): "), "empty scope must not be printed: %q", buf.String())
		testutils.Assert(t, ev.Payload() != nil, "event must still carry a payload")
		testutils.Equal(t, "v", ev.String(), "value")
		testutils.Equal(t, tt.scope, ev.Scope(), "scope")
	}
}
