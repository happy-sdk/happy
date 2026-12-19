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

func TestSetItemField(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), withRules(), "config", "set", "cfg.rules[acme/x].version", "2.0")
	if !saved(t, res) {
		return
	}
	assertContains(t, res.prefs["cfg.rules"], `"version":"2.0"`)
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/y"`)
	assertContains(t, res.prefs["cfg.rules"], `"token":"s3cr3t-x"`)

	// loading what was saved, get shows the new value (the application
	// removes its profile directory on exit, so the saved list is preloaded)
	savedRules := res.prefs["cfg.rules"]
	load := hooks{pre: func(sess *session.Context) error { return sess.Settings().Set("cfg.rules", savedRules) }}
	res = env.run(config.DefaultCommandConfig(), load, "config", "get", "cfg.rules[acme/x].version")
	testutils.Equal(t, 0, res.code, res.log)
	testutils.Equal(t, "2.0\n", res.out)
}

func TestSetItemFieldTypedValue(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "set", "cfg.rules[acme/y].uses", "7")
	if !saved(t, res) {
		return
	}
	assertContains(t, res.prefs["cfg.rules"], `"uses":7`)
}

func TestSetItemFieldRejected(t *testing.T) {
	for _, tt := range []struct{ name, sel, value, want string }{
		{"wrong type", "cfg.rules[acme/x].uses", "many", `cfg.rules[acme/x].uses`},
		{"immutable field", "cfg.rules[acme/x].origin", "remote", `cfg.rules[acme/x].origin`},
		{"id field", "cfg.rules[acme/x].name", "acme/z", `cfg.rules[acme/x].name`},
		{"unknown id", "cfg.rules[nope].version", "1", `list \"cfg.rules\" has no item \"nope\"`},
		{"unknown field", "cfg.rules[acme/x].nope", "1", `cfg.rules[acme/x].nope`},
		{"no field", "cfg.rules[acme/x]", "1", `needs a field`},
		{"not a list", "cfg.name[a].b", "1", `key \"cfg.name\" is not a list`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "set", tt.sel, tt.value)
			failed(t, res, tt.want)
		})
	}
}

func TestResetKeepsSavedList(t *testing.T) {
	env := newEnv(t)
	pre := hooks{pre: func(sess *session.Context) error {
		if err := withRules().pre(sess); err != nil {
			return err
		}
		return sess.Settings().Set("cfg.name", "bob")
	}}
	res := env.run(config.DefaultCommandConfig(), pre, "config", "reset", "cfg.name")
	if !saved(t, res) {
		return
	}
	_, hasName := res.prefs["cfg.name"]
	testutils.Assert(t, !hasName, "cfg.name must be reset: %v", res.prefs)
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/x"`)
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/y"`)
	// a list, not the JSON text of a list stored as a string
	testutils.Equal(t, "list", res.prefs["kind:cfg.rules"])
}

func TestAddItemWithFields(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "add", "cfg.rules", "name=acme/x", "uses=3")
	if !saved(t, res) {
		return
	}
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/x"`)
	assertContains(t, res.prefs["cfg.rules"], `"uses":3`)
	assertContains(t, res.prefs["cfg.rules"], `"version":"latest"`)
}

func TestAddItemShorthandTakesDefaults(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "add", "cfg.rules", "acme/z")
	if !saved(t, res) {
		return
	}
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/z"`)
	assertContains(t, res.prefs["cfg.rules"], `"origin":"local"`)
}

func TestAddItemRefused(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		args       []string
	}{
		{"duplicate id", `item \"acme/x\" already exists`, []string{"cfg.rules", "name=acme/x"}},
		{"duplicate shorthand", `item \"acme/x\" already exists`, []string{"cfg.rules", "acme/x"}},
		{"missing id", `cfg.rules`, []string{"cfg.rules", "version=1", "uses=2"}},
		{"unknown field", `nope`, []string{"cfg.rules", "name=a", "nope=1"}},
		{"bad type", `uses`, []string{"cfg.rules", "name=a", "uses=many"}},
		{"not field=value", `not field=value`, []string{"cfg.rules", "name=a", "b"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"config", "add"}, tt.args...)
			failed(t, newEnv(t).run(config.DefaultCommandConfig(), withRules(), args...), tt.want)
		})
	}
}

func TestRemoveItem(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "remove", "cfg.rules[acme/x]")
	if !saved(t, res) {
		return
	}
	testutils.Assert(t, !strings.Contains(res.prefs["cfg.rules"], "acme/x"), "acme/x still saved: %s", res.prefs["cfg.rules"])
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/y"`)
}

func TestRemoveItemRefused(t *testing.T) {
	failed(t, newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "remove", "cfg.rules[nope]"), `cfg.rules[nope]`)
	failed(t, newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "remove", "cfg.rules"), `cfg.rules`)
	failed(t, newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "remove", "cfg.rules[acme/x].version"), `cfg.rules[acme/x].version`)
}

func TestAddedItemRoundTrips(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), hooks{}, "config", "add", "cfg.rules", "name=acme/x", "version=2.0")
	if !saved(t, res) {
		return
	}
	savedRules := res.prefs["cfg.rules"]
	load := hooks{pre: func(sess *session.Context) error { return sess.Settings().Set("cfg.rules", savedRules) }}
	res = env.run(config.DefaultCommandConfig(), load, "config", "get", "cfg.rules[acme/x].version")
	testutils.Equal(t, "2.0\n", res.out)
}

func TestScalarListAddRemove(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), hooks{}, "config", "add", "cfg.tags", "a")
	if !saved(t, res) {
		return
	}
	assertContains(t, res.prefs["cfg.tags"], `a`)

	pre := hooks{pre: func(sess *session.Context) error { return sess.Settings().AddItem("cfg.tags", "a") }}
	failed(t, env.run(config.DefaultCommandConfig(), pre, "config", "add", "cfg.tags", "a"), `value \"a\" already exists`)

	res = env.run(config.DefaultCommandConfig(), pre, "config", "remove", "cfg.tags", "a")
	if !saved(t, res) {
		return
	}
	testutils.Assert(t, !strings.Contains(res.prefs["cfg.tags"], "a"), "a still saved: %q", res.prefs["cfg.tags"])
	failed(t, env.run(config.DefaultCommandConfig(), pre, "config", "remove", "cfg.tags", "zz"), `zz`)
}

func TestResetItemField(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "set", "cfg.rules[acme/x].version", "2.0")
	if !saved(t, res) {
		return
	}
	res = newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "reset", "cfg.rules[acme/x].version")
	if !saved(t, res) {
		return
	}
	assertContains(t, res.prefs["cfg.rules"], `"version":"latest"`)
	assertNotContains(t, res.prefs["cfg.rules"], `"version":"1.2"`)
	assertContains(t, res.prefs["cfg.rules"], `"token":"s3cr3t-x"`)
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/y"`)
	testutils.Equal(t, "list", res.prefs["kind:cfg.rules"])
}

func TestResetItemFieldRejected(t *testing.T) {
	for _, tt := range []struct{ name, sel, want string }{
		{"immutable field", "cfg.rules[acme/x].origin", `cfg.rules[acme/x].origin`},
		{"id field", "cfg.rules[acme/x].name", `cfg.rules[acme/x].name`},
		{"unknown id", "cfg.rules[nope].version", `list \"cfg.rules\" has no item \"nope\"`},
		{"unknown field", "cfg.rules[acme/x].nope", `cfg.rules[acme/x].nope`},
		{"unknown key", "cfg.nope[a].b", `cfg.nope`},
		{"not a list", "cfg.name[a].b", `key \"cfg.name\" is not a list`},
		{"whole item", "cfg.rules[acme/x]", `use remove`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := newEnv(t).run(config.DefaultCommandConfig(), withRules(), "config", "reset", tt.sel)
			failed(t, res, tt.want)
		})
	}
}

func TestSetListKeepsTypedTree(t *testing.T) {
	env := newEnv(t)
	res := env.run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.rules", `[{"name":"acme/n"}]`)
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "list", res.prefs["kind:cfg.rules"])
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/n"`)
	assertContains(t, res.prefs["cfg.rules"], `"version":"latest"`)
	assertContains(t, res.prefs["cfg.rules"], `"origin":"local"`)

	// the application starts afresh, so the saved text is applied by a hook
	pre := hooks{pre: func(sess *session.Context) error {
		if err := sess.Settings().Set("cfg.rules", `[{"name":"acme/n"}]`); err != nil {
			return err
		}
		return sess.Settings().Set("cfg.name", "bob")
	}}
	res = env.run(config.DefaultCommandConfig(), pre, "config", "reset", "cfg.name")
	if !saved(t, res) {
		return
	}
	testutils.Equal(t, "list", res.prefs["kind:cfg.rules"])
	assertContains(t, res.prefs["cfg.rules"], `"name":"acme/n"`)
	assertContains(t, res.prefs["cfg.rules"], `"version":"latest"`)
}

func TestSetListRefused(t *testing.T) {
	res := newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.rules", `[{"name":`)
	failed(t, res, "cfg.rules")
	res = newEnv(t).run(config.DefaultCommandConfig(), hooks{}, "config", "set", "cfg.rules", `[{"uses":"many"}]`)
	failed(t, res, "cfg.rules")
}
