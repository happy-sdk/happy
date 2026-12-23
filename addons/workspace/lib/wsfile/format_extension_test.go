// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func extFormat(t *testing.T) Format {
	t.Helper()
	reg, err := NewRegistry(Reserved(CoreKeys()), ext("acme"))
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return Format{Marker: customMarker, Registry: reg}
}

func writeMarkerFile(t *testing.T, root, body string) {
	t.Helper()
	err := os.WriteFile(filepath.Join(root, customMarker), []byte(body), 0o600)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
}

func TestLoadExtensionSection(t *testing.T) {
	root := t.TempDir()
	writeMarkerFile(t, root, "version: \"1\"\nacme:\n  name: widgets\n  retries: 7\n")
	ws, err := extFormat(t).Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	got, err := SectionOf(ws, ext("acme"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "widgets", got.Name.String())
	testutils.Equal(t, 7, int(got.Retries))
	testutils.Assert(t, got.Wait > 0, "default wait") // default
}

func TestLoadAbsentSectionGivesDefaults(t *testing.T) {
	root := t.TempDir()
	writeMarkerFile(t, root, "version: \"1\"\n")
	ws, err := extFormat(t).Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	got, err := SectionOf(ws, ext("acme"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "acme", got.Name.String())
}

func TestLoadUnknownTopLevelKey(t *testing.T) {
	root := t.TempDir()
	writeMarkerFile(t, root, "version: \"1\"\nmystery: 1\n")
	for name, f := range map[string]Format{"with registry": extFormat(t), "without": {Marker: customMarker}} {
		t.Run(name, func(t *testing.T) {
			_, err := f.Load(root)
			if testutils.Error(t, err) {
				testutils.ContainsString(t, err.Error(), `"mystery"`)
				testutils.ContainsString(t, err.Error(), "version")
			}
		})
	}
	_, err := extFormat(t).Load(root)
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "acme")
	}
	// The key is known to the format that has it as an extension only.
	writeMarkerFile(t, root, "version: \"1\"\nacme: {}\n")
	_, err = Format{Marker: customMarker}.Load(root)
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), `"acme"`)
	}
}

func TestLoadExtensionSectionErrors(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"unknown inner key": {"acme:\n  nope: 1\n", "nope"},
		"wrong type":        {"acme:\n  retries: many\n", "retries"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeMarkerFile(t, root, "version: \"1\"\n"+tc.body)
			_, err := extFormat(t).Load(root)
			if testutils.Error(t, err) {
				testutils.ContainsString(t, err.Error(), "acme")
				testutils.ContainsString(t, err.Error(), tc.want)
			}
		})
	}
}

func TestSaveKeepsExtensionSection(t *testing.T) {
	root := t.TempDir()
	body := "version: \"1\"\n# the team section\nacme:\n  # how often\n  retries: 7 # seven\n  name: widgets\norg:\n  name: acme\nlayout:\n  repos: src\n"
	writeMarkerFile(t, root, body)
	f := extFormat(t)
	ws, err := f.Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	ws.Config.Org.Name = "other"
	if !testutils.NoError(t, ws.Save()) {
		return
	}
	data, err := os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	want := "version: \"1\"\n# the team section\nacme:\n  # how often\n  retries: 7 # seven\n  name: widgets\norg:\n  name: other\nlayout:\n  repos: src\n"
	testutils.Equal(t, want, string(data))
}

func TestSetSectionOfWritesInPlace(t *testing.T) {
	root := t.TempDir()
	writeMarkerFile(t, root, "version: \"1\"\nacme:\n  # how often\n  retries: 7 # seven\nlayout:\n  repos: src\n")
	ws, err := extFormat(t).Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	e, err := SectionOf(ws, ext("acme"))
	if !testutils.NoError(t, err) {
		return
	}
	// Unchanged: the file stays as it is.
	testutils.NoError(t, SetSectionOf(ws, e))
	e.Retries = 9
	e.Strict = true
	testutils.NoError(t, SetSectionOf(ws, e))
	testutils.NoError(t, ws.Save())
	data, err := os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "version: \"1\"\nacme:\n  # how often\n  retries: 9 # seven\n  strict: true\nlayout:\n  repos: src\n", string(data))
	testutils.Error(t, SetSectionOf(ws, ext("unregistered")))
}

func TestCreateWritesExtensionDefaults(t *testing.T) {
	root := t.TempDir()
	f := extFormat(t)
	ws, err := f.Create(root, Default())
	if !testutils.NoError(t, err) {
		return
	}
	data, err := os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	for _, want := range []string{"acme:", "name: acme", "retries: 3", "strict: false", "wait: 2s", "http_port: \"80\""} {
		testutils.ContainsString(t, string(data), want)
	}
	got, err := f.Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	e, err := SectionOf(got, ext("acme"))
	if testutils.NoError(t, err) {
		testutils.Equal(t, 3, int(e.Retries))
	}
}

func TestFormatRejectsExtensionWithCoreKey(t *testing.T) {
	reg, err := NewRegistry(nil, ext("org"))
	if !testutils.NoError(t, err) {
		return
	}
	_, err = Format{Registry: reg}.Create(t.TempDir(), Default())
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), `"org"`)
	}
}
