// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package cli_test

import (
	"os"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/cli"
)

// stdin replaces os.Stdin with a pipe holding input for the test duration.
func stdin(t *testing.T, input string) {
	t.Helper()
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if _, err := w.WriteString(input); !testutils.NoError(t, err) {
		t.FailNow()
	}
	_ = w.Close()
	orig := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = orig
		_ = r.Close()
	})
}

func TestAskForConfirmationEOF(t *testing.T) {
	stdin(t, "")
	testutils.False(t, cli.AskForConfirmation("question?"))
}

func TestAskForConfirmationRetriesOnUnknownAnswer(t *testing.T) {
	stdin(t, "maybe\nyes\n")
	testutils.True(t, cli.AskForConfirmation("question?"))
}

func TestAskForConfirmationRetryThenNo(t *testing.T) {
	stdin(t, "huh\nno\n")
	testutils.False(t, cli.AskForConfirmation("question?"))
}

func TestAskForInputEOF(t *testing.T) {
	stdin(t, "no newline")
	testutils.Equal(t, "", cli.AskForInput("question?"))
}

func TestAskForInputTrims(t *testing.T) {
	stdin(t, "  spaced  \n")
	testutils.Equal(t, "spaced", cli.AskForInput("question?"))
}

func TestAskForSecretWithoutTerminal(t *testing.T) {
	stdin(t, "secret\n")
	testutils.Equal(t, "", cli.AskForSecret("secret?"))
}
