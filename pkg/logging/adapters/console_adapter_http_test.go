// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package adapters

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(s string) string { return ansiRe.ReplaceAllString(s, "") }

var httpTestTime = time.Date(2025, 9, 6, 12, 30, 45, 123000000, time.UTC)

// httpRec returns the record an adapter receives from the logger pipeline for
// HTTP events: the internal marker attribute is already stripped from it.
func httpRec(t time.Time, args ...any) slog.Record {
	r := slog.NewRecord(t, logging.LevelOut.Level(), "", 0)
	r.Add(args...)
	return r
}

func newHTTPTestAdapter(w *logging.Buffer, mod func(*logging.Config)) *ConsoleAdapter {
	config := logging.DefaultConfig()
	config.SetSlogOutput = false
	config.TimeFormat = "15:04:05.000"
	if mod != nil {
		mod(&config)
	}
	l := logging.New(config, NewConsoleAdapter(w, ConsoleAdapterDefaultTheme()))
	return logging.GetAdaptersFromHandler[*ConsoleAdapter](l.Handler())[0]
}

func TestConsoleAdapterHttpMethod(t *testing.T) {
	theme := ConsoleAdapterDefaultTheme().Build()
	for _, m := range []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace,
	} {
		got := theme.HttpMethod(m, 200)
		testutils.Assert(t, strings.Contains(got, "\x1b["), "%s should be styled: %q", m, got)
		testutils.Equal(t, " "+m+strings.Repeat(" ", 7-len(m))+" 200 ", plain(got))
	}
	// unknown method is not styled but formatted the same way
	testutils.Equal(t, " BREW    418 ", theme.HttpMethod("BREW", 418))
	// theme that was never built has no styles
	testutils.Equal(t, " GET     500 ", ConsoleAdapterTheme{}.HttpMethod("GET", 500))
}

func TestConsoleAdapterHTTP(t *testing.T) {
	buf := logging.NewBuffer()
	a := newHTTPTestAdapter(buf, nil)

	rec := httpRec(httpTestTime, "user", "bob")
	if !testutils.NoError(t, a.HTTP(context.Background(), "GET", 404, "/missing/path", rec)) {
		return
	}
	testutils.Equal(t, " GET     404  12:30:45.123 /missing/path {\"user\":\"bob\"}\n", plain(buf.String()))
}

func TestConsoleAdapterHTTPNoTimestampNoAttrs(t *testing.T) {
	buf := logging.NewBuffer()
	a := newHTTPTestAdapter(buf, func(c *logging.Config) { c.NoTimestamp = true })

	rec := httpRec(httpTestTime)
	if !testutils.NoError(t, a.HTTP(context.Background(), "DELETE", 204, "/a/1", rec)) {
		return
	}
	testutils.Equal(t, " DELETE  204  /a/1\n", plain(buf.String()))
}

func TestConsoleAdapterHTTPGroupAndAdapterAttrs(t *testing.T) {
	buf := logging.NewBuffer()
	a := newHTTPTestAdapter(buf, func(c *logging.Config) { c.NoTimestamp = true })
	h := a.WithAttrs([]slog.Attr{slog.String("svc", "api")}).(*ConsoleAdapter)
	h = h.WithGroup("req").(*ConsoleAdapter)

	rec := httpRec(httpTestTime, "id", 7)
	if !testutils.NoError(t, h.HTTP(context.Background(), "POST", 500, "/x", rec)) {
		return
	}
	line := plain(buf.String())
	testutils.Assert(t, strings.HasPrefix(line, " POST    500  /x {"), line)
	testutils.Assert(t, strings.Contains(line, `"svc":"api"`), line)
	testutils.Assert(t, strings.Contains(line, `"req.id":7`), line)
	testutils.Assert(t, strings.HasSuffix(line, "}\n"), line)
}

func TestConsoleAdapterHTTPAddSource(t *testing.T) {
	buf := logging.NewBuffer()
	a := newHTTPTestAdapter(buf, func(c *logging.Config) { c.AddSource = true; c.NoTimestamp = true })

	var pcs [1]uintptr
	runtime.Callers(1, pcs[:])
	rec := slog.NewRecord(httpTestTime, logging.LevelOut.Level(), "", pcs[0])
	if !testutils.NoError(t, a.HTTP(context.Background(), "GET", 200, "/s", rec)) {
		return
	}
	line := plain(buf.String())
	testutils.Assert(t, strings.Contains(line, "console_adapter_http_test.go:"), line)
	testutils.Assert(t, strings.HasSuffix(line, "\n"), line)
}

func TestConsoleAdapterHTTPBatchHandleOrder(t *testing.T) {
	buf := logging.NewBuffer()
	a := newHTTPTestAdapter(buf, func(c *logging.Config) { c.NoTimestamp = true })

	var batch []logging.HttpRecord
	for i, c := range []struct {
		m    string
		code int
		p    string
	}{{"GET", 200, "/one"}, {"PUT", 202, "/two"}, {"PATCH", 409, "/three"}} {
		batch = append(batch, logging.HttpRecord{
			Ctx:    context.Background(),
			Record: httpRec(httpTestTime.Add(time.Duration(i) * time.Second)),
			Method: c.m, Code: c.code, Path: c.p,
		})
	}
	if !testutils.NoError(t, a.HTTPBatchHandle(batch)) {
		return
	}
	want := " GET     200  /one\n PUT     202  /two\n PATCH   409  /three\n"
	testutils.Equal(t, want, plain(buf.String()))
}

func TestConsoleAdapterBatchHandleOrder(t *testing.T) {
	buf := logging.NewBuffer()
	a := newHTTPTestAdapter(buf, func(c *logging.Config) { c.NoTimestamp = true })
	var batch []logging.Record
	for _, m := range []string{"first", "second", "third"} {
		batch = append(batch, logging.Record{Ctx: context.Background(),
			Record: slog.NewRecord(httpTestTime, logging.LevelInfo.Level(), m, 0)})
	}
	if !testutils.NoError(t, a.BatchHandle(batch)) {
		return
	}
	lines := strings.Split(strings.TrimSuffix(plain(buf.String()), "\n"), "\n")
	if !testutils.Len(t, lines, 3) {
		return
	}
	for i, m := range []string{"first", "second", "third"} {
		testutils.Assert(t, strings.HasSuffix(lines[i], " "+m), lines[i])
	}
}

func TestConsoleAdapterReadyNoop(t *testing.T) {
	a := newHTTPTestAdapter(logging.NewBuffer(), nil)
	a.Ready()
}

func TestBufferedConsoleAdapter(t *testing.T) {
	buf := logging.NewBuffer()
	config := logging.DefaultConfig()
	config.SetSlogOutput = false
	config.NoTimestamp = true
	config.Adapter.BatchSize = 8
	l := logging.New(config, NewBufferedConsoleAdapter(buf, ConsoleAdapterDefaultTheme()))

	l.Info("hello", slog.String("a", "b"))
	l.Warn("careful")
	ctx := context.Background()
	_ = l.Handler().Handle(ctx, logging.NewHttpRecord(httpTestTime, "GET", 200, "/ping"))
	_ = l.Handler().Handle(ctx, logging.NewHttpRecord(httpTestTime, "POST", 503, "/down"))
	l.Info("last")
	if !testutils.NoError(t, l.Flush()) {
		return
	}
	if !testutils.NoError(t, l.Dispose()) {
		return
	}
	out := plain(buf.String())
	// records must come out in the order they were logged, across kinds
	idx := -1
	for _, want := range []string{"hello {\"a\":\"b\"}", "careful", " GET     200  /ping", " POST    503  /down", "last"} {
		i := strings.Index(out[idx+1:], want)
		if !testutils.Assert(t, i >= 0, "missing or out of order %q in:\n%s", want, out) {
			return
		}
		idx += 1 + i
	}
	testutils.Assert(t, !strings.Contains(out, "__logging_http"), out)
}
