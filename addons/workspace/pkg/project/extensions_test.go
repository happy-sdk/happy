// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package project

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
)

// acmeSection is a test extension: a section "acme" with a default that a
// project file may change.
type acmeSection struct {
	Region settings.String      `key:"region,save" default:"north"`
	Tags   settings.StringSlice `key:"tags,save"`
}

func (*acmeSection) Key() string { return "acme" }

func (a *acmeSection) Blueprint() (*settings.Blueprint, error) { return settings.New(a) }

var _ wsfile.Extension = (*acmeSection)(nil)

func TestOpenRefusesSectionsOfExtensionsNotRegistered(t *testing.T) {
	sess := testSession(t)
	for _, key := range []string{"releaser", "linter", "tests", "changelog", "deps", "l10n", "acme"} {
		t.Run(key, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, DefaultFileName), "version: \"1\"\n"+key+":\n  enabled: true\n")
			prj, err := Open(sess, dir)
			if !testutils.Error(t, err) {
				return
			}
			testutils.Nil(t, prj)
			testutils.Assert(t, strings.Contains(err.Error(), key), "error %q must name %q", err, key)
		})
	}
}

func TestOpenReadsSectionsOfExtensions(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, DefaultFileName), "version: \"1\"\nacme:\n  region: south\n  tags: [a, b]\n")
	ext := &acmeSection{}
	prj, err := Open(sess, dir, Options{Extensions: []wsfile.Extension{ext}})
	if !testutils.NoError(t, err) {
		return
	}
	cnf := prj.Config()
	testutils.Equal(t, "south", cnf.Get("acme.region").String())
	testutils.Equal(t, "a,b", strings.Join(cnf.Get("acme.tags").Value().Fields(), ","))
	testutils.Equal(t, settings.String(""), ext.Region, "the registered value is not changed by Open")
}

func TestOpenExtensionDefaultsAndErrors(t *testing.T) {
	sess := testSession(t)
	exts := Options{Extensions: []wsfile.Extension{&acmeSection{}}}

	dir := t.TempDir()
	writeConfig(t, dir)
	prj, err := Open(sess, dir, exts)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "north", prj.Config().Get("acme.region").String())

	for name, tt := range map[string]struct{ content, key string }{
		"unknown key in section": {"version: \"1\"\nacme:\n  nope: 1\n", "acme.nope"},
		"wrong type":             {"version: \"1\"\nacme:\n  tags:\n    - a: b\n", "acme.tags"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, DefaultFileName), tt.content)
			_, err := Open(sess, dir, exts)
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, strings.Contains(err.Error(), tt.key), "error %q must name %q", err, tt.key)
		})
	}
}

func TestOpenRefusesAnExtensionOfACoreKey(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)
	for _, key := range []string{"agent", "git", "ignore", "version"} {
		_, err := Open(sess, dir, Options{Extensions: []wsfile.Extension{keyed{key}}})
		if testutils.Error(t, err, key) {
			testutils.Assert(t, strings.Contains(err.Error(), key), "error %q must name %q", err, key)
		}
	}
}

type keyed struct{ key string }

func (k keyed) Key() string { return k.key }

func (k keyed) Blueprint() (*settings.Blueprint, error) { return settings.New(emptySection{}) }

type emptySection struct{}

func (e emptySection) Blueprint() (*settings.Blueprint, error) { return settings.New(e) }
