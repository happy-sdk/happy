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
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/mcp/discovery"
	"github.com/happy-sdk/happy/lib/workspace"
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
			if got := isDisconnect(tt.err); got != tt.want {
				t.Errorf("isDisconnect(%v) = %v, want %v", tt.err, got, tt.want)
			}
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
			if got := repoState(&tt.repo); got != tt.want {
				t.Errorf("repoState = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWriteDoctor(t *testing.T) {
	ws := &workspace.Workspace{Root: "/ws"}
	clean := []*discovery.Repo{{Name: "a", Enabled: true, Onboarded: true}}
	var out bytes.Buffer
	if err := writeDoctor(&out, ws, clean); err != nil {
		t.Fatalf("clean workspace returned error: %v", err)
	}
	if !strings.Contains(out.String(), "No manifest issues.") {
		t.Errorf("output: %q", out.String())
	}

	broken := []*discovery.Repo{{
		Name: "b", Enabled: true, Onboarded: true,
		Issues: []discovery.Issue{{Repo: "b", Path: "x.yaml", Message: "bad"}},
	}}
	out.Reset()
	err := writeDoctor(&out, ws, broken)
	if err == nil || !errors.Is(err, Error) {
		t.Fatalf("want wrapped Error, got %v", err)
	}
	if !strings.Contains(out.String(), "b: x.yaml: bad") || !strings.Contains(out.String(), "1 issue(s) found.") {
		t.Errorf("output: %q", out.String())
	}
}
