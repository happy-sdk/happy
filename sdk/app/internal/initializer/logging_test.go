// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package initializer_test

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestLoggingTimestampFormat(t *testing.T) {
	orig := os.Stdout
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		return
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	a := app.New(&happy.Settings{
		Logging: happy.LoggingSettings{
			Level:           logging.LevelInfo,
			TimestampFormat: "2006",
		},
	})
	a.Do(func(sess *session.Context, args action.Args) error {
		sess.Log().Info("timestamp-format-marker")
		return nil
	})
	a.Run()

	if !testutils.NoError(t, w.Close()) {
		return
	}
	os.Stdout = orig
	out, err := io.ReadAll(r)
	if !testutils.NoError(t, err) {
		return
	}
	line := regexp.MustCompile(`(?m)^.*timestamp-format-marker.*$`).FindString(string(out))
	if !testutils.Assert(t, line != "", "marker not logged: %q", string(out)) {
		return
	}
	testutils.Assert(t, strings.Contains(line, strconv.Itoa(time.Now().Year())), "year-only timestamp expected: %q", line)
	testutils.Assert(t, !regexp.MustCompile(`\d{2}:\d{2}:\d{2}`).MatchString(line), "default timestamp used: %q", line)
}
