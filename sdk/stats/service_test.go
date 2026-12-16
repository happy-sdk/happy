// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package stats_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/session"
	"github.com/happy-sdk/happy/sdk/stats"
)

const hostAddress = "happy://test.local/svc"

type noSettings struct{ settings.Settings }

func (s *noSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func newSession(t *testing.T, kv map[string]any) (*session.Context, *logging.Buffer) {
	t.Helper()
	buf := logging.NewBuffer()
	cfg := logging.DefaultConfig()
	cfg.SetSlogOutput = false
	cfg.Level = logging.LevelHappy
	logger := logging.New(cfg, logging.NewTextAdapter(buf))

	bp, err := (&noSettings{}).Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	schema, err := bp.Schema("test.module", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	profile, err := schema.Profile("test", nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	all := []*options.OptionSpec{options.NewOption("app.address", hostAddress)}
	for k, v := range kv {
		all = append(all, options.NewOption(k, v))
	}
	spec, err := options.New("test", all...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	sealed, err := spec.Seal()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	ctx, cancel := context.WithCancel(context.Background())
	sess, err := (&session.Config{
		Logger:     logger,
		Profile:    profile,
		Opts:       sealed,
		ReadyEvent: session.ReadyEvent(),
		EventCh:    make(chan events.Event, 256),
		APIs:       make(map[string]api.Provider),
		Context:    ctx,
		CancelFunc: cancel,
	}).Init()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(func() {
		cancel()
		sess.Destroy(nil)
		_ = logger.Dispose()
	})
	return sess, buf
}

func newContainer(t *testing.T, sess *session.Context, svc *services.Service) *services.Container {
	t.Helper()
	host, err := address.Parse(hostAddress)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	addr, err := host.ResolveService(svc.Slug())
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	c, err := services.NewContainer(sess, addr, svc)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return c
}

func TestAsServiceIdentity(t *testing.T) {
	svc := stats.AsService(stats.New("t"))
	testutils.Equal(t, "Stats", svc.Name())
	testutils.Equal(t, "app-runtime-stats", svc.Slug())
}

func TestAsServiceTick(t *testing.T) {
	sess, _ := newSession(t, nil)
	prof := stats.New("t")
	c := newContainer(t, sess, stats.AsService(prof))
	testutils.Assert(t, c.HasTick(), "stats service has a tick")

	// Without a start time only the runtime stats are refreshed.
	if !testutils.NoError(t, c.Tick(sess, time.Now(), 0)) {
		return
	}
	testutils.NotEqual(t, "", prof.Get("goroutines.current").String(), "goroutines.current")
	testutils.Equal(t, "", prof.Get("app.uptime").String(), "no uptime without start time")

	// With a start time the uptime is recorded.
	started := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if !testutils.NoError(t, prof.Set("app.started.at", started)) {
		return
	}
	if !testutils.NoError(t, c.Tick(sess, time.Now(), 0)) {
		return
	}
	d, err := time.ParseDuration(prof.Get("app.uptime").String())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, d >= time.Hour, "uptime %v is at least an hour", d)
}

func TestAsServiceTickInvalidStartTime(t *testing.T) {
	sess, _ := newSession(t, nil)
	prof := stats.New("t")
	c := newContainer(t, sess, stats.AsService(prof))
	if !testutils.NoError(t, prof.Set("app.started.at", "yesterday-ish")) {
		return
	}
	testutils.Error(t, c.Tick(sess, time.Now(), 0))
	testutils.Equal(t, "", prof.Get("app.uptime").String(), "uptime must not be set")
}

func runCron(t *testing.T, sess *session.Context, prof *stats.Profiler) {
	t.Helper()
	c := newContainer(t, sess, stats.AsService(prof))
	if !testutils.NoError(t, c.Register(sess)) {
		t.FailNow()
	}
	if !testutils.NoError(t, c.Start(sess.Context(), sess)) {
		t.FailNow()
	}
	// Stop waits for the running cron jobs.
	testutils.NoError(t, c.Stop(sess, nil))
}

func TestAsServiceCronCollectsStorageInfo(t *testing.T) {
	dir := t.TempDir()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "f"), make([]byte, 2048), 0o600)) {
		return
	}
	sess, _ := newSession(t, map[string]any{
		"app.services.cron_on_service_start": true,
		"app.fs.path.cache":                  dir,
		"app.fs.path.tmp":                    dir,
	})
	prof := stats.New("t")
	runCron(t, sess, prof)
	for _, k := range []string{"fs.cache.size", "fs.tmp.size", "fs.available"} {
		testutils.NotEqual(t, "", prof.Get(k).String(), k)
	}
}

func TestAsServiceCronLogsStorageErrors(t *testing.T) {
	missing := t.TempDir() + "/missing"
	sess, buf := newSession(t, map[string]any{
		"app.services.cron_on_service_start": true,
		"app.fs.path.cache":                  missing,
		"app.fs.path.tmp":                    missing,
	})
	prof := stats.New("t")
	runCron(t, sess, prof)
	for _, k := range []string{"fs.cache.size", "fs.tmp.size", "fs.available"} {
		testutils.Equal(t, "", prof.Get(k).String(), k)
	}
	testutils.Assert(t, buf.String() != "", "errors are logged")
}
