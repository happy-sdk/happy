// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"bytes"
	"testing"

	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/sdk/app"
)

// isolate points every user directory of the application at a temporary one.
func isolate(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_CACHE_HOME", home+"/cache")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("XDG_DATA_HOME", home+"/data")
}

// quiet sends the application log into a buffer.
func quiet(app *app.Main) {
	cnf := logging.DefaultConfig()
	cnf.NoTimestamp = true
	app.WithLogger(logging.New(cnf, logging.NewJSONAdapter(new(bytes.Buffer))))
}
