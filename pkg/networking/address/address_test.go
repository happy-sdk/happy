// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package address

import (
	"errors"
	"regexp"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestZeroValueAddressParseDoesNotPanic is a regression test: calling
// Parse on a zero-value Address (no underlying url.URL set) panicked with
// a nil pointer dereference inside net/url, since (*url.URL).Parse cannot
// be called on a nil receiver. Parse must instead fall back to parsing ref
// directly when there is no base URL to resolve against.
func TestZeroValueAddressParseDoesNotPanic(t *testing.T) {
	var a Address
	got, err := a.Parse("happy://example.com/foo")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.Host() != "example.com" {
		t.Errorf("expected host %q, got %q", "example.com", got.Host())
	}
}

func TestFromModuleEmptyModulePath(t *testing.T) {
	a, err := FromModule("example.com", "")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if a.Host() != "example.com" {
		t.Errorf("expected host %q, got %q", "example.com", a.Host())
	}
}

// TestFromModuleSingleSegmentHasReverseDNS is a regression test: FromModule
// early-returned for a single-segment module path (e.g. "hello", as produced
// by a bare `go mod init hello`) without ever setting Module()/ReverseDNS(),
// even though reverseDns("hello") correctly computes "hello". Since
// ReverseDNS() is the common way callers derive an app identifier (see
// sdk/app/internal/initializer), this broke app identifier derivation for
// the single most common `go mod init` invocation.
func TestFromModuleSingleSegmentHasReverseDNS(t *testing.T) {
	a, err := FromModule("example.com", "hello")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if a.Module() != "hello" {
		t.Errorf("expected module %q, got %q", "hello", a.Module())
	}
	if a.ReverseDNS() != "hello" {
		t.Errorf("expected non-empty ReverseDNS() %q, got %q", "hello", a.ReverseDNS())
	}
}

func TestFromModuleAndResolveService(t *testing.T) {
	a, err := FromModule("example.com", "github.com/happy-sdk/happy")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if a.Module() != "github.com/happy-sdk/happy" {
		t.Errorf("expected module %q, got %q", "github.com/happy-sdk/happy", a.Module())
	}

	svc, err := a.ResolveService("mysvc")
	if err != nil {
		t.Fatalf("expected no error resolving service, got %v", err)
	}
	if svc.Host() != "example.com" {
		t.Errorf("expected service host %q, got %q", "example.com", svc.Host())
	}
}

func TestParseKeepsModule(t *testing.T) {
	a, err := FromModule("h", "github.com/a/b")
	if !testutils.NoError(t, err) {
		return
	}
	p, err := a.Parse("x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, a.Module(), p.Module())
	testutils.Equal(t, a.ReverseDNS(), p.ReverseDNS())
	r, err := a.ResolveService("x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, a.Module(), r.Module())
	testutils.Equal(t, a.ReverseDNS(), r.ReverseDNS())
}

func TestParseRejectsMissingInstanceOrHost(t *testing.T) {
	for _, in := range []string{"happy://h", "happy://h/", "happy://h//x", "happy:///x"} {
		_, err := Parse(in)
		if !testutils.Error(t, err, in) {
			continue
		}
		testutils.True(t, errors.Is(err, ErrAddr), in)
	}
}

func TestParseLowercasesHostAndInstance(t *testing.T) {
	a, err := Parse("happy://H/Inst/Svc")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "h", a.Host())
	testutils.Equal(t, "inst", a.Instance())
	testutils.Equal(t, "happy://h/inst/Svc", a.String())
}

func TestFromModuleInstanceMatchesRegexp(t *testing.T) {
	re := regexp.MustCompile(Regexp)
	for in, want := range map[string]string{
		"github.com/A/b_c": "com-github-a-bc",
		"Hello":            "hello",
		"github.com/a/b":   "com-github-a-b",
	} {
		a, err := FromModule("H", in)
		if !testutils.NoError(t, err, in) {
			continue
		}
		testutils.Equal(t, want, a.Instance(), in)
		testutils.True(t, re.MatchString(a.Instance()), in)
		testutils.Equal(t, "h", a.Host())
		testutils.Equal(t, in, a.Module())
	}
}

func TestFromModuleRejectsMalformed(t *testing.T) {
	for _, in := range []string{"github.com/a/b/", "/a", "a//b", "_", "1a"} {
		_, err := FromModule("h", in)
		if !testutils.Error(t, err, in) {
			continue
		}
		testutils.True(t, errors.Is(err, ErrAddr), in)
	}
	_, err := FromModule("", "a")
	testutils.Error(t, err)
}

func TestResolveServiceRejectsOtherHost(t *testing.T) {
	a, err := Parse("happy://h/inst")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = a.ResolveService("happy://other/inst/service/x")
	if !testutils.Error(t, err) {
		return
	}
	testutils.True(t, errors.Is(err, ErrAddr))

	_, err = a.ResolveService("happy://H/inst/service/x")
	testutils.NoError(t, err)
}
