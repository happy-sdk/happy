// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

// Package address provides functions for working with "happy" addresses,
// which are URL-like strings that define the location of a resource in the "happy" system.
// It includes functions for parsing and resolving addresses, as well as methods for converting
// addresses to strings and checking the format of addresses. The package also provides a
// convenient way to get the current application's address in the "happy" system.
package address

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// MustCompile against following expression.
	Regexp = "^[a-z][a-z0-9-./]*[a-z0-9]$"
	dot    = '.'
)

var instanceRe = regexp.MustCompile(Regexp) //nolint:gochecknoglobals

var (
	ErrAddr = errors.New("address")

	alnum = &unicode.RangeTable{ //nolint:gochecknoglobals
		R16: []unicode.Range16{
			{'0', '9', 1},
			{'A', 'Z', 1},
			{'a', 'z', 1},
		},
	}
)

// Address represents a happy address in the form of happy://host/instance/path.
// The happy address is a scheme-based URL that defines the location of a module
// or service within a service mesh.
type Address struct {
	// url is the underlying URL representation of the happy address.
	url *url.URL

	// Host is the hostname component of the happy address.
	host string

	// Instance is the instance component of the happy address, which defines the service mesh the address belongs to.
	instance string

	module     string
	reversedns string
}

// String reassembles the Address into a valid URL string.
// The general form of the result is one of:
//
//	happy://userinfo@host/path?query#fragment
//
// Any non-ASCII characters in host are escaped.
// To obtain the path, String uses net.URL.EscapedPath().
//
// In the second form, the following rules apply:
//   - if u.User is nil, userinfo@ is omitted.
//   - if u.Host is non-empty and u.Path begins with a /,
//     the form host/path does not add its own /.
//   - if u.RawQuery is empty, ?query is omitted.
//   - if u.Fragment is empty, #fragment is omitted.
//
// String returns "" for a nil or zero-value Address, so it is safe to format.
func (a *Address) String() string {
	if a == nil || a.url == nil {
		return ""
	}
	return a.url.String()
}

// Path returns the address as a URL string with the query removed.
// Despite its name it is not just the path component: the scheme, host and
// any fragment are kept (happy://h/inst/x?a=b#f becomes happy://h/inst/x#f).
// The receiver is not modified.
// Path returns "" for a nil or zero-value Address.
func (a *Address) Path() string {
	if a == nil || a.url == nil {
		return ""
	}
	urlCopy := *a.url
	urlCopy.RawQuery = ""
	return urlCopy.String()
}

// Host returns the lower-cased host of the address.
func (a *Address) Host() string {
	return a.host
}

// URL returns the underlying URL. It is not a copy; do not modify it.
// URL returns nil for a nil or zero-value Address.
func (a *Address) URL() *url.URL {
	if a == nil {
		return nil
	}
	return a.url
}

// Query returns the parsed query values of the address, without the fragment.
// It returns empty url.Values for a nil or zero-value Address.
func (a *Address) Query() url.Values {
	if a == nil || a.url == nil {
		return url.Values{}
	}
	return a.url.Query()
}

// Instance returns the lower-cased instance, the first path element.
// It is empty for a host-only address from FromModule with an empty module.
func (a *Address) Instance() string {
	return a.instance
}

// ReverseDNS returns the reversed-domain form of the module path, or empty.
func (a *Address) ReverseDNS() string {
	return a.reversedns
}

// Module returns the go module path as given to FromModule, or empty.
func (a *Address) Module() string {
	return a.module
}

// Parse takes a string representation of an address and returns a pointer to a new Address struct.
// A relative ref is resolved against the receiver; the instance of the result is
// the first element of the resolved path, so a ref such as "/other/x" changes it.
// Module and ReverseDNS are kept only if the instance is unchanged. A ref that
// resolves to an empty instance returns an ErrAddr error.
// If the input string is not a valid representation of an address, an error is returned.
// A nil or zero-value receiver has no base to resolve against, so ref is parsed on its own.
func (a *Address) Parse(ref string) (*Address, error) {
	if a == nil {
		a = &Address{}
	}
	var (
		refurl *url.URL
		err    error
	)
	if a.url == nil {
		// Zero-value Address has no base URL to resolve ref against;
		// parse ref directly instead of panicking on a nil receiver.
		refurl, err = url.Parse(ref)
	} else {
		refurl, err = a.url.Parse(ref)
	}
	if err != nil {
		return nil, err
	}
	if given, perr := url.Parse(ref); perr == nil && a.url != nil && given.Scheme == "" && given.Host == "" {
		// Relative ref: validate the resolved URL like any address, so the
		// instance is the first element of the resolved path. Module and
		// reverse DNS of the base are kept only if the instance is unchanged.
		parsed, err := Parse(refurl.String())
		if err != nil {
			return nil, err
		}
		if parsed.instance == a.instance {
			parsed.module = a.module
			parsed.reversedns = a.reversedns
		}
		return parsed, nil
	}
	if refurl.Scheme != "happy" {
		return nil, fmt.Errorf("%w: unsupported scheme in address %s", ErrAddr, refurl)
	}
	// Absolute ref: run the resolved URL through the package level Parse so
	// host and instance are validated and normalised as for any address.
	parsed, err := Parse(refurl.String())
	if err != nil {
		return nil, err
	}
	if parsed.instance == a.instance {
		parsed.module = a.module
		parsed.reversedns = a.reversedns
	}
	return parsed, nil
}

// ResolveService returns the resolved service Adddress
// for the given network and instance address.
// If the address cannot be resolved, or belongs to a different host, it returns an error.
func (a *Address) ResolveService(svc string) (*Address, error) {

	// The receiver must be an instance address or a service address of it;
	// anything else (including a zero value) cannot be a base for service refs.
	if a == nil || a.url == nil {
		return nil, fmt.Errorf("%w: cannot resolve service on an empty address", ErrAddr)
	}
	root := "/" + a.instance + "/service"
	if bp := a.url.Path; bp != "/"+a.instance && bp != root && !strings.HasPrefix(bp, root+"/") {
		return nil, fmt.Errorf("%w: %s is not an instance or service address", ErrAddr, a.String())
	}
	if !hasHappyScheme(svc) {
		svc = "/" + path.Join(a.instance, "service", svc)
	}
	svcaddr, err := a.Parse(svc)
	if err != nil {
		return nil, err
	}

	if !strings.EqualFold(svcaddr.host, a.host) {
		return nil, fmt.Errorf("%w: service %s is not on host %s", ErrAddr, svcaddr.String(), a.host)
	}

	p := svcaddr.url.Path
	if p != root && !strings.HasPrefix(p, root+"/") {
		if first, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/"); first != a.instance {
			return nil, fmt.Errorf("%w: service %s is not in instance %s", ErrAddr, svcaddr.String(), a.instance)
		}
		return nil, fmt.Errorf("%w: not a service %s", ErrAddr, svcaddr.String())
	}

	return svcaddr, nil
}

// FromModule returns a new Address created from the given go module path.
// The host must be a plain hostname (optionally with a port): it must not be
// empty or contain whitespace, "/", "?", "#" or "@", else an ErrAddr error is returned. The instance segment is the module path
// lower-cased, reversed domain and joined with "-"; characters other than
// letters, digits, "-" and "." are dropped (so "github.com/A/b_c" becomes
// "com-github-a-bc"). A module path with an empty element (e.g. a trailing
// slash), a "." or ".." element, or whose instance does not match Regexp
// returns an ErrAddr error.
// Module() keeps the module path as given.
// If the module is empty, the resulting address has an empty path component
// (host only) and an empty Module()/ReverseDNS(). If the module is not an
// empty string, it must be a valid module path that conforms to Go's
// package name syntax; both single-segment paths (e.g. "hello", as produced
// by a bare `go mod init hello`) and fully-qualified paths (e.g.
// "github.com/user/hello") are supported, as long as the instance matches
// Regexp, which needs at least two characters: a one-character module such as
// "x" returns an ErrAddr error. Both populate Module() and
// ReverseDNS() on the returned Address.
func FromModule(host, modulepath string) (*Address, error) {
	if err := validateHost(host); err != nil {
		return nil, err
	}
	if modulepath == "" {
		// Host only address, no instance.
		return &Address{
			url:  &url.URL{Scheme: "happy", Host: strings.ToLower(host), Path: "/"},
			host: strings.ToLower(host),
		}, nil
	}
	// The instance is derived from the lower-cased module path with
	// every segment normalised, joined by "-".
	lower := strings.ToLower(modulepath)
	segs := strings.Split(lower, "/")
	for _, seg := range segs {
		if seg == "." || seg == ".." {
			return nil, fmt.Errorf("%w: invalid module path %q: dot path element %q", ErrAddr, modulepath, seg)
		}
		if slugify(seg) == "" {
			return nil, fmt.Errorf("%w: invalid module path %q: empty path element", ErrAddr, modulepath)
		}
	}
	var instance string
	if len(segs) == 1 {
		instance = slugify(segs[0])
	} else {
		reversedns := reverseDns(lower)
		parts := strings.Split(reversedns, ".")
		for i, p := range parts {
			parts[i] = slugify(p)
		}
		instance = strings.Join(parts, "-")
	}
	instance = strings.ReplaceAll(instance, ".", "-")
	if !instanceRe.MatchString(instance) {
		return nil, fmt.Errorf("%w: invalid module path %q: instance %q does not match %s", ErrAddr, modulepath, instance, Regexp)
	}
	addr, err := Parse("happy://" + host + "/" + instance)
	if err != nil {
		return nil, err
	}
	addr.module = modulepath
	addr.reversedns = reverseDns(modulepath)
	return addr, nil
}

// validateHost rejects hosts that are empty or that contain characters which
// would change the structure of the address ("/", "?", "#", "@", whitespace).
func validateHost(host string) error {
	if strings.TrimSpace(host) == "" {
		return fmt.Errorf("%w: empty host %q", ErrAddr, host)
	}
	if strings.ContainsFunc(host, unicode.IsSpace) || strings.ContainsAny(host, "/?#@") {
		return fmt.Errorf("%w: invalid host %q: must not contain whitespace, \"/\", \"?\", \"#\" or \"@\"", ErrAddr, host)
	}
	if i := strings.LastIndex(host, ":"); i >= 0 && !strings.HasSuffix(host, "]") {
		return validatePort(host[i+1:])
	}
	return nil
}

// validatePort accepts an empty port or a decimal number in 0-65535.
func validatePort(port string) error {
	if port == "" {
		return nil
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n > 65535 {
		return fmt.Errorf("%w: invalid port %q: must be in 0-65535", ErrAddr, port)
	}
	return nil
}

// slugify lower-cases s and drops every character that is not a letter,
// digit, "-" or ".".
func slugify(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == dot:
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return -1
	}, s)
}

func reverseDns(u string) string {
	var rev []string
	var rmdomain bool
	sl := strings.Split(u, "/")

	if strings.Contains(sl[0], ".") {
		rmdomain = true
		domainparts := strings.Split(sl[0], ".")
		slices.Reverse(domainparts)
		rev = append(rev, ensure(strings.Join(domainparts, ".")))
	}

	p := len(sl)
	for i := 0; i < p; i++ {
		if rmdomain && i == 0 {
			continue
		}
		rev = append(rev, (sl[i]))
	}
	// slices.Reverse(rev)
	rdns := strings.Join(rev, ".")
	return rdns
}

// Current returns the happy address of the current application: this host and
// an instance derived from the main module path. The instance is suffixed
// "-test" when the executable is named like a go test binary (*.test); a test
// binary renamed with go test -o is not detected. See isTestBinary.
func Current() (*Address, error) {
	var name string
	if info, available := debug.ReadBuildInfo(); available {

		if info.Path == "command-line-arguments" {
			return nil, errors.Join(
				fmt.Errorf("%w: unable to read module info", ErrAddr),
				fmt.Errorf("%w: possible reason go run main.go vs go run ./", ErrAddr),
			)
		} else {
			name = info.Path
		}

	} else {
		pc, _, _, _ := runtime.Caller(0)
		name = moduleFromFuncName(runtime.FuncForPC(pc).Name())
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	if runningTestBinary() && !strings.HasSuffix(name, "-test") {
		name += "-test"
	}

	return FromModule(host, name)
}

// runningTestBinary reports whether the process is a binary built by
// go test. See isTestBinary.
func runningTestBinary() bool {
	if len(os.Args) == 0 {
		return false
	}
	return isTestBinary(os.Args[0])
}

// isTestBinary reports whether arg0 names an executable built by go test,
// which is named <package>.test (<package>.test.exe on Windows). It looks at
// the name instead of calling testing.Testing so that the testing package is
// not linked into applications.
//
// This is a heuristic: a test binary renamed with go test -o, or one built
// by other tooling, is not detected, and a regular program that happens to be
// named *.test is.
func isTestBinary(arg0 string) bool {
	base := filepath.Base(arg0)
	base = strings.TrimSuffix(base, ".exe")
	return strings.HasSuffix(base, ".test")
}

// moduleFromFuncName strips the function (and receiver) from a fully
// qualified function name, leaving the package path.
func moduleFromFuncName(fn string) string {
	ps := strings.Split(fn, ".")
	pl := len(ps)
	if pl >= 2 && ps[pl-2][0] == '(' {
		return strings.Join(ps[0:pl-2], ".")
	}
	return strings.Join(ps[0:pl-1], ".")
}

// CurrentForDepth is like Current but, when build info has no module path,
// derives the name from the caller d frames up the stack. The "-test" suffix
// is applied as in Current.
func CurrentForDepth(d int) (*Address, error) {
	var name string
	if info, available := debug.ReadBuildInfo(); available {

		if info.Path == "command-line-arguments" {
			return nil, errors.Join(
				fmt.Errorf("%w: unable to read module info", ErrAddr),
				fmt.Errorf("%w: possible reason go run main.go vs go run ./", ErrAddr),
			)
		} else if info.Path != "" {
			name = info.Path
		}
	}
	if name == "" {
		pc, _, _, _ := runtime.Caller(d)
		name = moduleFromFuncName(runtime.FuncForPC(pc).Name())
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	if runningTestBinary() && !strings.HasSuffix(name, "-test") {
		name += "-test"
	}
	return FromModule(host, name)
}

// // Valid returns true if s is string which is valid app name.
// func Valid(s string) bool {
// 	re := regexp.MustCompile(Regexp)
// 	return re.MatchString(s)
// }

// Parse takes a string address and returns a new Address instance.
// The host and the instance (first path element) are required and are
// lower-cased; the instance must then match Regexp. The scheme is case
// insensitive. Addresses whose path holds "." or ".." segments are rejected
// with ErrAddr. Userinfo ("user:pass@host") and a port outside 0-65535 are
// rejected with ErrAddr too; the userinfo error never repeats the address, so
// credentials do not reach logs. If the address is not valid, an error is
// returned.
func Parse(rawAddr string) (*Address, error) {
	if rawAddr == "" {
		return nil, fmt.Errorf("%w: empty address", ErrAddr)
	}
	if !hasHappyScheme(rawAddr) {
		host, err := Current()
		if err != nil {
			return nil, err
		}
		full, err := url.JoinPath(host.String(), rawAddr)
		if err != nil {
			return nil, err
		}
		return Parse(full)
	}
	url, err := url.Parse(rawAddr)
	if err != nil {
		return nil, err
	}
	if url.User != nil {
		// Never echo rawAddr: it holds the credentials.
		return nil, fmt.Errorf("%w: address must not contain userinfo", ErrAddr)
	}
	if err := validatePort(url.Port()); err != nil {
		return nil, err
	}
	// An empty host is not allowed: every address is located on a host.
	if url.Host == "" {
		return nil, fmt.Errorf("%w: missing host in address %s", ErrAddr, rawAddr)
	}
	urlparts := strings.Split(url.Path, "/")
	// Dot segments would make the instance differ from where the path
	// resolves; they are rejected rather than cleaned.
	for _, seg := range urlparts {
		if seg == "." || seg == ".." {
			return nil, fmt.Errorf("%w: dot segment in address %s", ErrAddr, rawAddr)
		}
	}
	if len(urlparts) < 2 || urlparts[1] == "" {
		return nil, fmt.Errorf("%w: missing instance in address %s", ErrAddr, rawAddr)
	}
	// Host and instance are case insensitive; normalise to lower case.
	url.Host = strings.ToLower(url.Host)
	urlparts[1] = strings.ToLower(urlparts[1])
	url.Path = strings.Join(urlparts, "/")
	url.RawPath = ""
	instance := urlparts[1]
	if !instanceRe.MatchString(instance) {
		return nil, fmt.Errorf("%w: instance %q in address %s does not match %s", ErrAddr, instance, rawAddr, Regexp)
	}
	return &Address{
		url:      url,
		host:     url.Host,
		instance: instance,
	}, nil
}

// hasHappyScheme reports whether s starts with the "happy://" prefix,
// ignoring case as URL schemes are case insensitive (RFC 3986).
func hasHappyScheme(s string) bool {
	const prefix = "happy://"
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func ensure(in string) string {
	if in == "-" {
		return in
	}

	var b bytes.Buffer
	for _, c := range in {
		isAlnum := unicode.Is(alnum, c)
		isSpace := unicode.IsSpace(c)
		isLower := unicode.IsLower(c)
		if isSpace || (!isAlnum && c != dot) {
			continue
		}
		if !isLower {
			c = unicode.ToLower(c)
		}
		b.WriteRune(c)
	}
	return b.String()
}
