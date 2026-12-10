// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package adapters

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/logging"
)

// An attribute stays in the group that was open when it was given with With; later groups hold only what follows.
func TestConsoleAdapterGroupsFollowCallOrder(t *testing.T) {
	var out bytes.Buffer
	config := logging.DefaultConfig()
	config.NoTimestamp = true
	logger := logging.New(config, NewConsoleAdapter(&out, ConsoleAdapterDefaultTheme()))
	logger.With("a", 1).WithGroup("g").With("b", 2).WithGroup("h").Info("m", "c", 3, slog.Group("d", "e", 4))
	for _, want := range []string{`"a":1`, `"g.b":2`, `"g.h.c":3`, `"g.h.d":{"e":4}`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %q", want, out.String())
		}
	}
	if strings.Count(out.String(), `:1`) != 1 {
		t.Errorf("written more than once: %q", out.String())
	}
}
