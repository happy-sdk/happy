// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package address

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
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
	p, err := a.Parse("/" + a.Instance() + "/x")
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
		testutils.Assert(t, errors.Is(err, ErrAddr), in)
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
		testutils.Assert(t, re.MatchString(a.Instance()), in)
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
		testutils.Assert(t, errors.Is(err, ErrAddr), in)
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
	testutils.Assert(t, errors.Is(err, ErrAddr))

	_, err = a.ResolveService("happy://H/inst/service/x")
	testutils.NoError(t, err)
}

func TestAccessorsWithQueryAndFragment(t *testing.T) {
	a, err := Parse("happy://H/Inst/X?a=b&c=d#f")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://h/inst/X?a=b&c=d#f", a.String())
	// Path drops the query only; the fragment stays.
	testutils.Equal(t, "happy://h/inst/X#f", a.Path())
	testutils.Equal(t, "inst", a.Instance())
	testutils.Equal(t, "b", a.Query().Get("a"))
	testutils.Equal(t, "d", a.Query().Get("c"))
	testutils.Equal(t, "f", a.URL().Fragment)
	testutils.Equal(t, "/inst/X", a.URL().Path)
	// Path must not mutate the address.
	testutils.Equal(t, "a=b&c=d", a.URL().RawQuery)
}

func TestParseErrors(t *testing.T) {
	_, err := Parse("")
	testutils.Error(t, err)
	_, err = Parse("happy://h/%zz")
	testutils.Error(t, err)
}

func TestParseRelativeIsRootedAtCurrent(t *testing.T) {
	cur, err := Current()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.HasSuffix(cur.Instance(), "-test"), cur.Instance())
	a, err := Parse("x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, cur.Host(), a.Host())
	testutils.Equal(t, cur.Instance(), a.Instance())
	testutils.Equal(t, cur.String()+"/x", a.String())
}

func TestCurrentForDepth(t *testing.T) {
	a, err := CurrentForDepth(0)
	if !testutils.NoError(t, err) {
		return
	}
	cur, err := Current()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, cur.String(), a.String())
	testutils.Assert(t, strings.HasSuffix(a.Instance(), "-test"), a.Instance())
}

func TestResolveService(t *testing.T) {
	a, err := Parse("happy://h/inst")
	if !testutils.NoError(t, err) {
		return
	}
	s, err := a.ResolveService("foo")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://h/inst/service/foo", s.String())

	s, err = a.ResolveService("happy://h/inst/service/bar")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://h/inst/service/bar", s.String())

	for _, in := range []string{
		"../x",
		"service/../..",
		"happy://h/inst/other/x",
		"happy://h/%zz",
	} {
		_, err := a.ResolveService(in)
		testutils.Error(t, err, in)
	}
}

// ".../servicefoo" is a literal path element below the service root, so it
// stays inside the service namespace and is accepted.
func TestResolveServiceLiteralDots(t *testing.T) {
	a, err := Parse("happy://h/inst")
	if !testutils.NoError(t, err) {
		return
	}
	s, err := a.ResolveService(".../servicefoo")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://h/inst/service/.../servicefoo", s.String())
}

func TestFromModuleEmptyHostAndModule(t *testing.T) {
	_, err := FromModule("", "")
	if testutils.Error(t, err) {
		testutils.Assert(t, errors.Is(err, ErrAddr))
	}
	a, err := FromModule("H", "")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://h/", a.String())
	testutils.Equal(t, "", a.Instance())
	testutils.Equal(t, "", a.Module())
}

func TestFromModuleDropsInvalidChars(t *testing.T) {
	a, err := FromModule("h", "Github.com/A/B C!")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "com-github-a-bc", a.Instance())
}

func TestModuleFromFuncName(t *testing.T) {
	testutils.Equal(t, "github.com/a/b", moduleFromFuncName("github.com/a/b.Func"))
	testutils.Equal(t, "github.com/a/b", moduleFromFuncName("github.com/a/b.(*T).Method"))
}

func TestAddressParseRef(t *testing.T) {
	base, err := FromModule("Host", "github.com/a/b")
	if !testutils.NoError(t, err) {
		return
	}
	for _, tc := range []struct {
		ref, host, instance string
		module, reversedns  string
		wantErr             bool
	}{
		{ref: "happy://OTHER/Inst2/x", host: "other", instance: "inst2"},
		{ref: "happy://host/inst/x", host: "host", instance: "inst"},
		{ref: "happy:///x", wantErr: true},
		{ref: "mailto:x@y", wantErr: true},
		{ref: "http://other/inst/x", wantErr: true},
		{ref: "happy://other", wantErr: true},
		{ref: "happy://other/", wantErr: true},
		{ref: "/" + base.Instance() + "/x", host: base.Host(), instance: base.Instance(), module: base.Module(), reversedns: base.ReverseDNS()},
		{ref: "../" + base.Instance() + "/x", host: base.Host(), instance: base.Instance(), module: base.Module(), reversedns: base.ReverseDNS()},
		{ref: "/svc", host: base.Host(), instance: "svc"},
		{ref: "../svc", host: base.Host(), instance: "svc"},
		{ref: "?q=1", host: base.Host(), instance: base.Instance(), module: base.Module(), reversedns: base.ReverseDNS()},
		{ref: "#frag", host: base.Host(), instance: base.Instance(), module: base.Module(), reversedns: base.ReverseDNS()},
		{ref: "/" + base.Instance() + "/svc", host: base.Host(), instance: base.Instance(), module: base.Module(), reversedns: base.ReverseDNS()},
	} {
		got, err := base.Parse(tc.ref)
		if tc.wantErr {
			testutils.Assert(t, errors.Is(err, ErrAddr), tc.ref)
			continue
		}
		if !testutils.NoError(t, err, tc.ref) {
			continue
		}
		testutils.Equal(t, tc.host, got.Host(), tc.ref)
		testutils.Equal(t, tc.instance, got.Instance(), tc.ref)
		if tc.module != "" {
			testutils.Equal(t, tc.module, got.Module(), tc.ref)
			testutils.Equal(t, tc.reversedns, got.ReverseDNS(), tc.ref)
		}
	}
}

func TestResolveServiceBoundary(t *testing.T) {
	a, err := Parse("happy://h/inst")
	if !testutils.NoError(t, err) {
		return
	}
	for _, in := range []string{"happy://h/inst/service", "happy://h/inst/service/x"} {
		_, err := a.ResolveService(in)
		testutils.NoError(t, err, in)
	}
	for _, in := range []string{
		"happy://h/inst/servicefoo",
		"happy://h/inst/service-x",
		"happy://h/other/service/x",
	} {
		_, err := a.ResolveService(in)
		testutils.Error(t, err, in)
	}
	_, err = a.ResolveService("happy://h/other/service/x")
	if err != nil {
		testutils.Assert(t, strings.Contains(err.Error(), "instance"), err.Error())
	}
}

func TestFromModuleHostValidation(t *testing.T) {
	bad := []string{"h/x", "h?q=1#f", "u@h", "h#f", "a/../b", "h x", "h\tx", " h", "h ", "", "   "}
	for _, module := range []string{"", "a/b"} {
		for _, host := range bad {
			a, err := FromModule(host, module)
			if !testutils.Error(t, err, "host %q module %q", host, module) {
				continue
			}
			testutils.Assert(t, a == nil, "address must be nil for host %q", host)
			testutils.Assert(t, errors.Is(err, ErrAddr), "want ErrAddr for host %q: %v", host, err)
			if strings.TrimSpace(host) != "" {
				testutils.Assert(t, strings.Contains(err.Error(), fmt.Sprintf("%q", host)), "error must name host %q: %v", host, err)
			}
		}
	}
	a, err := FromModule("h:8080", "a/b")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "h:8080", a.Host())
	testutils.Equal(t, "a-b", a.Instance())
}

func TestParseRejectsDotSegments(t *testing.T) {
	for _, in := range []string{
		"happy://h/Inst/../x",
		"happy://h/inst/./x",
		"happy://h/inst/service/..",
		"happy://h/inst/%2e%2e/x",
	} {
		_, err := Parse(in)
		if !testutils.Error(t, err, in) || !testutils.ErrorIs(t, err, ErrAddr) {
			return
		}
	}
}

func TestResolveServiceRejectsEscape(t *testing.T) {
	a, err := Parse("happy://h/inst")
	if !testutils.NoError(t, err) {
		return
	}
	for _, in := range []string{"service/../../x", "../x", "../../other/service/x", "happy://h/inst/service/../../x"} {
		_, err = a.ResolveService(in)
		testutils.Error(t, err, in)
	}
}

func TestParseRejectsInstanceNotMatchingRegexp(t *testing.T) {
	for _, in := range []string{
		"happy://h/Inst_ance/x",
		"happy://h/in st",
		"happy://h/1inst",
		"happy://h/inst-",
		"happy://h/i",
	} {
		a, err := Parse(in)
		if !testutils.Assert(t, errors.Is(err, ErrAddr), "Parse(%q): want ErrAddr, got %v (addr %v)", in, err, a) {
			continue
		}
	}
	a, err := Parse("happy://h/Valid-Inst/x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "valid-inst", a.Instance())
}

func TestParseSchemeCaseInsensitive(t *testing.T) {
	for _, in := range []string{"HAPPY://h/inst/x", "Happy://H/Inst/x"} {
		a, err := Parse(in)
		if !testutils.NoError(t, err, in) {
			continue
		}
		testutils.Equal(t, "happy://h/inst/x", a.String())
		testutils.Equal(t, "h", a.Host())
		testutils.Equal(t, "inst", a.Instance())
	}
}

// A relative ref that resolves to a different first path element changes the
// instance; it is derived from the resolved path, and module and reverse DNS
// are kept only when the instance is unchanged.
func TestAddressParseRelativeChangesInstance(t *testing.T) {
	base, err := Parse("happy://h/inst/service/a")
	if !testutils.NoError(t, err) {
		return
	}
	for _, ref := range []string{"../../other/x", "/other/x", "/Other/x"} {
		got, err := base.Parse(ref)
		if !testutils.NoError(t, err, ref) {
			continue
		}
		testutils.Equal(t, "other", got.Instance(), ref)
		testutils.Equal(t, "happy://h/other/x", strings.Replace(got.String(), "/Other/", "/other/", 1), ref)
	}

	mod, err := FromModule("h", "github.com/a/b")
	if !testutils.NoError(t, err) {
		return
	}
	got, err := mod.Parse("/other/x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "other", got.Instance())
	testutils.Equal(t, "", got.Module())
	testutils.Equal(t, "", got.ReverseDNS())

	got, err = mod.Parse("?q=1")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "github.com/a/b", got.Module())

	// Resolving to an empty instance is rejected.
	for _, ref := range []string{"/", "../../.."} {
		_, err = base.Parse(ref)
		testutils.Assert(t, errors.Is(err, ErrAddr), ref)
	}
}

func TestResolveServiceFromServiceAddress(t *testing.T) {
	a, err := Parse("happy://h/inst/service/a")
	if !testutils.NoError(t, err) {
		return
	}
	s, err := a.ResolveService("b")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://h/inst/service/b", s.String())
	for _, in := range []string{"../other/x", "a/../../x", "../../other/x"} {
		_, err = a.ResolveService(in)
		testutils.Assert(t, errors.Is(err, ErrAddr), in)
	}
}

func TestResolveServiceRejectsForeignBase(t *testing.T) {
	a, err := Parse("happy://h/inst/not-a-service")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = a.ResolveService("x")
	testutils.Assert(t, errors.Is(err, ErrAddr))
}

func TestResolveServiceZeroValue(t *testing.T) {
	var a Address
	_, err := a.ResolveService("x")
	testutils.Assert(t, errors.Is(err, ErrAddr))
}

func TestParseAbsoluteRefModule(t *testing.T) {
	a, err := FromModule("h", "github.com/a/b")
	if !testutils.NoError(t, err) {
		return
	}
	other, err := a.Parse("happy://h/other-inst")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "other-inst", other.Instance())
	testutils.Equal(t, "", other.Module())
	testutils.Equal(t, "", other.ReverseDNS())

	same, err := a.Parse("happy://h/" + a.Instance() + "/x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, a.Module(), same.Module())
	testutils.Equal(t, a.ReverseDNS(), same.ReverseDNS())
}

func TestNilAndZeroAddressDoNotPanic(t *testing.T) {
	var z Address
	var np *Address
	for name, a := range map[string]*Address{"zero": &z, "nil": np} {
		t.Run(name, func(t *testing.T) {
			testutils.Equal(t, "", a.String())
			testutils.Equal(t, "", a.Path())
			testutils.Equal(t, 0, len(a.Query()))
			testutils.Nil(t, a.URL())
			testutils.Equal(t, "", fmt.Sprint(a))
			testutils.Equal(t, "", fmt.Sprintf("%v", a))
		})
	}
	got, err := np.Parse("happy://example.com/foo")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "example.com", got.Host())
}

func TestIsTestBinary(t *testing.T) {
	for _, tc := range []struct {
		arg0 string
		want bool
	}{
		{"address.test", true},
		{"/tmp/go-build123/b001/address.test", true},
		{"address.test.exe", true},
		{"myapp", false},
		{"/usr/bin/myapp", false},
		{"myapp.exe", false},
		{"address.test-renamed", false},
		{"", false},
	} {
		testutils.Equal(t, tc.want, isTestBinary(tc.arg0), tc.arg0)
	}
}

// TestCurrentAppliesTestSuffix runs under go test, whose binary is named
// *.test, so the instance must carry the -test suffix.
func TestCurrentAppliesTestSuffix(t *testing.T) {
	a, err := Current()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.HasSuffix(a.Instance(), "-test"), a.Instance())
	d, err := CurrentForDepth(1)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.HasSuffix(d.Instance(), "-test"), d.Instance())
}

func TestFromModuleRejectsDotSegments(t *testing.T) {
	for _, in := range []string{"a/./b", "a/b/../c", "a/..", "../a", "./a", ".", "..", "a/b/."} {
		a, err := FromModule("h", in)
		testutils.Nil(t, a, in)
		testutils.ErrorIs(t, err, ErrAddr, in)
	}
}

// A one-character module does not satisfy Regexp, which needs at least two
// characters, and is documented as rejected.
func TestFromModuleSingleCharacterModuleRejected(t *testing.T) {
	a, err := FromModule("h", "x")
	testutils.Nil(t, a)
	testutils.ErrorIs(t, err, ErrAddr)
}

func TestParseRejectsUserinfoAndBadPort(t *testing.T) {
	for _, in := range []string{
		"happy://u:p@h/inst",
		"happy://u@h/inst",
		"happy://:p@h/inst",
		"happy://h:99999/inst",
		"happy://h:65536/inst",
		"happy://[::1]:70000/inst",
	} {
		a, err := Parse(in)
		if !testutils.Error(t, err, in) || !testutils.ErrorIs(t, err, ErrAddr, in) {
			continue
		}
		testutils.Assert(t, a == nil, in)
		testutils.Assert(t, !strings.Contains(err.Error(), ":p@"), "error leaks password: %v", err)
	}
	for _, in := range []string{"happy://h:0/inst", "happy://h:65535/inst", "happy://h/inst", "happy://[::1]:80/inst"} {
		_, err := Parse(in)
		testutils.NoError(t, err, in)
	}
}

func TestFromModuleRejectsPortOutOfRange(t *testing.T) {
	for _, host := range []string{"h:99999", "h:65536"} {
		_, err := FromModule(host, "x/y")
		testutils.ErrorIs(t, err, ErrAddr, host)
	}
	_, err := FromModule("h:65535", "x/y")
	testutils.NoError(t, err)
}

func TestResolveServiceRejectsUserinfo(t *testing.T) {
	a, err := FromModule("h", "x/y")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = a.Parse("happy://u:p@h/inst")
	testutils.ErrorIs(t, err, ErrAddr)
}
