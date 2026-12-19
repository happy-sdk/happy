// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config_test

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/cli/cmd/config"
	"github.com/happy-sdk/happy/sdk/session"
)

// withRules adds two rules to the loaded profile before the command runs.
func withRules() hooks {
	return hooks{pre: func(sess *session.Context) error {
		if err := sess.Settings().AddItem("cfg.rules", map[string]any{"name": "acme/x", "version": "1.2", "token": "s3cr3t-x"}); err != nil {
			return err
		}
		return sess.Settings().AddItem("cfg.rules", map[string]any{"name": "acme/y"})
	}}
}

func TestLsListIsSummarized(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "ls")
	testutils.Equal(t, 0, res.code, res.log)
	line := row(res.out, "cfg.rules")
	assertContains(t, line, "list")
	assertContains(t, line, "[2] acme/x, acme/y")
	assertNotContains(t, res.out, "s3cr3t-x")
}

func TestLsEmptyList(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "ls")
	testutils.Equal(t, 0, res.code, res.log)
	assertContains(t, row(res.out, "cfg.rules"), "[0]")
}

func TestLsDescribeIncludesItemFields(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "ls", "--describe")
	testutils.Equal(t, 0, res.code, res.log)
	assertContains(t, row(res.out, "cfg.rules"), "dependency rules")
	assertContains(t, row(res.out, "cfg.rules[].name"), "rule name")
	assertContains(t, row(res.out, "cfg.rules[].version"), "rule version")
	assertContains(t, row(res.out, "cfg.rules[].token"), "access token")
}

func TestGetListShowsTable(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules")
	testutils.Equal(t, 0, res.code, res.log)
	assertContains(t, res.out, "name")
	assertContains(t, res.out, "version")
	assertContains(t, row(res.out, "acme/x"), "1.2")
	assertContains(t, row(res.out, "acme/y"), "latest")
	// all values come from one source, so no source column
	assertNotContains(t, res.out, "SOURCE")
}

func TestGetListSecretFieldMasked(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules")
	testutils.Equal(t, 0, res.code, res.log)
	assertNotContains(t, res.out, "s3cr3t-x")
	assertContains(t, row(res.out, "acme/x"), "<redacted>")
}

func TestGetItemShowsFields(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules[acme/x]")
	testutils.Equal(t, 0, res.code, res.log)
	assertContains(t, res.out, "name: acme/x\n")
	assertContains(t, res.out, "version: 1.2\n")
	assertNotContains(t, res.out, "s3cr3t-x")
	assertContains(t, res.out, "token: <redacted>")
}

func TestGetFieldPrintsValue(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules[acme/x].version")
	testutils.Equal(t, 0, res.code, res.log)
	testutils.Equal(t, "1.2\n", res.out)
}

func TestGetSecretFieldMaskedAndRevealed(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules[acme/x].token")
	testutils.Equal(t, 0, res.code, res.log)
	testutils.Equal(t, "<redacted>\n", res.out)

	res = newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules[acme/x].token", "--secret")
	testutils.Equal(t, 0, res.code, res.log)
	testutils.Equal(t, "s3cr3t-x\n", res.out)

	res = newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", "cfg.rules[acme/x]", "--secret")
	testutils.Equal(t, 0, res.code, res.log)
	assertContains(t, res.out, "token: s3cr3t-x")
}

func TestGetListSecretKeyMasked(t *testing.T) {
	cnf := config.DefaultCommandConfig()
	cnf.Secrets = []string{"cfg.rules"}
	res := newEnv(t).run(cnf, withRules(), "config", "get", "cfg.rules[acme/y]")
	testutils.Equal(t, 0, res.code, res.log)
	testutils.Equal(t, "<redacted>\n", res.out)
	res = newEnv(t).run(cnf, withRules(), "config", "get", "cfg.rules")
	testutils.Equal(t, "<redacted>\n", res.out)
}

func TestGetUnknownSelectorNamesTheKey(t *testing.T) {
	for _, tt := range []struct{ sel, want string }{
		{"cfg.rules[nope]", `list "cfg.rules" has no item "nope"`},
		{"cfg.rules[acme/x].nope", `item "acme/x" of list "cfg.rules" has no field "nope"`},
		{"cfg.rules[acme/x", `key "cfg.rules" has an unterminated`},
		{"cfg.name[a]", `key "cfg.name" is not a list`},
	} {
		res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "get", tt.sel)
		// the log holds the message JSON-escaped
		failed(t, res, strings.ReplaceAll(tt.want, `"`, `\"`))
	}
}

func TestGetSelectorOfUnknownKey(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "get", "cfg.nope[a]")
	failed(t, res, "cfg.nope")
}
