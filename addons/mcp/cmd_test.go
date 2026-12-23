// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/happy-sdk/happy/addons/mcp/discovery"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestIsDisconnect(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"eof", io.EOF, true},
		{"wrapped eof", fmt.Errorf("read: %w", io.EOF), true},
		{"canceled", context.Canceled, true},
		{"server closing", errors.New("jsonrpc2: server is closing: EOF"), true},
		{"unrelated", errors.New("boom"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, isDisconnect(tt.err), "isDisconnect(%v)", tt.err)
		})
	}
}

func TestRepoState(t *testing.T) {
	tests := []struct {
		name string
		repo discovery.Repo
		want string
	}{
		{"opted out", discovery.Repo{Enabled: false, Onboarded: true}, "opted out"},
		{"not onboarded", discovery.Repo{Enabled: true}, "not onboarded"},
		{"issues", discovery.Repo{Enabled: true, Onboarded: true, Issues: []discovery.Issue{{}, {}}}, "2 issue(s)"},
		{"ok", discovery.Repo{Enabled: true, Onboarded: true}, "ok"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, repoState(&tt.repo), "repoState")
		})
	}
}

func TestWriteDoctor(t *testing.T) {
	ws := &wsfile.Workspace{Root: "/ws"}
	clean := []*discovery.Repo{{Name: "a", Enabled: true, Onboarded: true}}
	var out bytes.Buffer
	if !testutils.NoError(t, writeDoctor(&out, ws, clean), "clean workspace returned error") {
		return
	}
	testutils.ContainsString(t, out.String(), "No manifest issues.", "output: %q", out.String())

	broken := []*discovery.Repo{{
		Name: "b", Enabled: true, Onboarded: true,
		Issues: []discovery.Issue{{Repo: "b", Path: "x.yaml", Message: "bad"}},
	}}
	out.Reset()
	err := writeDoctor(&out, ws, broken)
	if !testutils.ErrorIs(t, err, Error, "want wrapped Error") {
		return
	}
	testutils.ContainsString(t, out.String(), "b: x.yaml: bad", "output: %q", out.String())
	testutils.ContainsString(t, out.String(), "1 issue(s) found.", "output: %q", out.String())
}
