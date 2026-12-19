// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"bytes"
	"encoding/gob"
	"os"
	"reflect"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
	"golang.org/x/text/language"
)

type tagSettings struct {
	Plain   String `key:"plain" default:"x"`
	Req     String `key:"req" required:"true"`
	Opt     String `key:"opt" required:"false"`
	Once    String `key:"once" mutation:"once"`
	Mut     String `key:"mut" mutation:"mutable"`
	Sec     String `key:"sec" secret:"true"`
	NotSec  String `key:"notsec" secret:"false"`
	Desc    String `key:"desc" desc:"hello"`
	I18n    String `key:"i18n" i18n:"true"`
	I18nSet String `key:"i18nset" default:"my.key" i18n:"true"`
	Saved   String `key:"saved,save"`
}

func (s *tagSettings) Blueprint() (*Blueprint, error) { return New(s) }

func TestSettingSpecFromField_Tags(t *testing.T) {
	b, err := New(&tagSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	get := func(key string) SettingSpec {
		t.Helper()
		spec, err := b.GetSpec(key)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return spec
	}

	// required: only an explicit empty or "true" tag is required.
	testutils.Assert(t, !get("plain").Required, "absent required tag means not required")
	testutils.Assert(t, get("req").Required)
	testutils.Assert(t, !get("opt").Required, "required:false")

	// mutation
	testutils.Equal(t, SettingImmutable, get("plain").Mutability)
	testutils.Assert(t, get("plain").IsSet)
	testutils.Equal(t, SettingOnce, get("once").Mutability)
	testutils.Equal(t, SettingMutable, get("mut").Mutability)
	testutils.Equal(t, SettingOnce, get("saved").Mutability)
	testutils.Assert(t, get("saved").Persistent)

	// secret
	testutils.Assert(t, get("sec").Secret)
	testutils.Assert(t, !get("notsec").Secret)

	// desc
	testutils.Equal(t, "hello", get("desc").i18n[language.English])
	testutils.Assert(t, get("plain").i18n == nil)

	// i18n
	testutils.Assert(t, get("i18n").isI18n)
	testutils.Equal(t, "i18n", get("i18n").i18nKey)
	testutils.Equal(t, "my.key", get("i18nset").i18nKey)
	testutils.Assert(t, !get("plain").isI18n)
}

type boolDefaultTrue struct {
	Flag Bool `key:"flag" default:"true"`
}

func (s *boolDefaultTrue) Blueprint() (*Blueprint, error) { return New(s) }

type boolDefaultFalse struct {
	Flag Bool `key:"flag" default:"false"`
}

func (s *boolDefaultFalse) Blueprint() (*Blueprint, error) { return New(s) }

// noMarshal implements Setting-kind detection (SettingKind) but not Marshaller.
type noMarshal struct{ v string }

func (n *noMarshal) UnmarshalSetting(b []byte) error { n.v = string(b); return nil }
func (n noMarshal) String() string                   { return n.v }
func (n noMarshal) SettingKind() Kind                { return KindString }

type missingMarshaller struct {
	F noMarshal `key:"f"`
}

func (s *missingMarshaller) Blueprint() (*Blueprint, error) { return New(s) }

type notASetting struct {
	F int `key:"f"`
}

func (s *notASetting) Blueprint() (*Blueprint, error) { return New(s) }

func TestSettingSpecFromField_Errors(t *testing.T) {
	_, err := New(&boolDefaultTrue{})
	testutils.Error(t, err, "bool default true must be rejected")
	if err != nil {
		testutils.ContainsString(t, err.Error(), "only false")
	}

	_, err = New(&boolDefaultFalse{})
	testutils.NoError(t, err)

	_, err = New(&missingMarshaller{})
	testutils.Error(t, err, "missing Marshaller must be rejected")

	_, err = New(&notASetting{})
	testutils.Error(t, err, "plain int field must be rejected")
}

func newGroupBlueprint(t *testing.T) *Blueprint {
	t.Helper()
	b := &Blueprint{}
	if !testutils.NoError(t, b.AddSpec(SettingSpec{Key: "g.k", Kind: KindString, Mutability: SettingMutable, Value: "v", Default: "v"})) {
		t.FailNow()
	}
	if !testutils.NoError(t, b.AddSpec(SettingSpec{Key: "top", Kind: KindString, Mutability: SettingMutable})) {
		t.FailNow()
	}
	return b
}

func TestBlueprint_AddValidator_GroupAndUnknown(t *testing.T) {
	b := newGroupBlueprint(t)
	called := false
	b.AddValidator("g.k", "", func(Setting) error { called = true; return nil })
	spec, err := b.GetSpec("g.k")
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, 1, len(spec.validators)) {
		return
	}
	testutils.Equal(t, "k validator", spec.validators[0].desc)
	_ = spec.validators[0].fn(Setting{})
	testutils.Assert(t, called)

	b.AddValidator("top", "custom", func(Setting) error { return nil })
	spec, _ = b.GetSpec("top")
	testutils.Equal(t, "custom", spec.validators[0].desc)

	_, err = b.Schema("m", version.Version("v1.0.0"))
	testutils.NoError(t, err)

	b.AddValidator("nope", "d", func(Setting) error { return nil })
	_, err = b.Schema("m", version.Version("v1.0.0"))
	testutils.ErrorIs(t, err, ErrBlueprint)

	b2 := newGroupBlueprint(t)
	b2.AddValidator("g.nope", "d", func(Setting) error { return nil })
	_, err = b2.Schema("m", version.Version("v1.0.0"))
	testutils.Error(t, err, "unknown key inside group")

	b3 := newGroupBlueprint(t)
	b3.AddValidator("nogroup.k", "d", func(Setting) error { return nil })
	_, err = b3.Schema("m", version.Version("v1.0.0"))
	testutils.Error(t, err, "unknown group")
}

func TestBlueprint_Describe_GroupDuplicateUnknown(t *testing.T) {
	b := newGroupBlueprint(t)
	b.Describe("top", language.English, "top desc")
	b.Describe("g.k", language.German, "gruppe")
	b.Describe("g.k", language.English, "group desc")

	spec, err := b.GetSpec("top")
	testutils.NoError(t, err)
	testutils.Equal(t, "top desc", spec.i18n[language.English])
	spec, err = b.GetSpec("g.k")
	testutils.NoError(t, err)
	testutils.Equal(t, "gruppe", spec.i18n[language.German])
	testutils.Equal(t, "group desc", spec.i18n[language.English])

	_, err = b.Schema("m", version.Version("v1.0.0"))
	testutils.NoError(t, err)

	// same language twice errors, first description kept
	b.Describe("top", language.English, "again")
	spec, _ = b.GetSpec("top")
	testutils.Equal(t, "top desc", spec.i18n[language.English])
	_, err = b.Schema("m", version.Version("v1.0.0"))
	testutils.ErrorIs(t, err, ErrBlueprint)

	// same through a group key
	b2 := newGroupBlueprint(t)
	b2.Describe("g.k", language.English, "a")
	b2.Describe("g.k", language.English, "b")
	_, err = b2.Schema("m", version.Version("v1.0.0"))
	testutils.Error(t, err)

	// unknown key / group
	for _, key := range []string{"nope", "g.nope", "nogroup.k"} {
		b3 := newGroupBlueprint(t)
		b3.Describe(key, language.English, "x")
		_, err = b3.Schema("m", version.Version("v1.0.0"))
		testutils.Error(t, err, key)
	}
}

func TestBlueprint_Describe_BlueprintDescribe(t *testing.T) {
	testutils.Equal(t, "settings blueprint", (&Blueprint{}).describe())
	testutils.Equal(t, "n", (&Blueprint{name: "n"}).describe())
	testutils.Equal(t, "S", (&Blueprint{pkgSettingsStructName: "S"}).describe())
	testutils.Equal(t, "n (S)", (&Blueprint{name: "n", pkgSettingsStructName: "S"}).describe())
}

func TestPreferences_Gob_RoundTrip(t *testing.T) {
	p := NewPreferences(version.Version("v1.2.3"))
	p.Set("a", "1")
	p.Set("g.b", "two words")
	data, err := p.GobEncode()
	if !testutils.NoError(t, err) {
		return
	}
	var q Preferences
	if !testutils.NoError(t, q.GobDecode(data)) {
		return
	}
	testutils.Equal(t, version.Version("v1.2.3"), q.SchemaVersion())
	testutils.Equal(t, 2, len(q.data))
	testutils.Equal(t, "1", strOf(q.data, "a"))
	testutils.Equal(t, "two words", strOf(q.data, "g.b"))
	_, hasVersion := q.data["version"]
	testutils.Assert(t, !hasVersion, "version must not leak into data")

	// through a real gob encoder
	var buf bytes.Buffer
	testutils.NoError(t, gob.NewEncoder(&buf).Encode(p))
	var r Preferences
	testutils.NoError(t, gob.NewDecoder(&buf).Decode(&r))
	testutils.Equal(t, "1", strOf(r.data, "a"))
}

func TestPreferences_GobDecode_Errors(t *testing.T) {
	// empty data yields empty prefs with default version
	q := Preferences{data: map[string]Tree{"x": TreeString("y")}}
	testutils.NoError(t, q.GobDecode(nil))
	testutils.Equal(t, 0, len(q.data))
	testutils.Equal(t, version.Version("v1.0.0"), q.SchemaVersion())

	// garbage
	err := (&Preferences{}).GobDecode([]byte("not gob at all"))
	testutils.ErrorIs(t, err, ErrPreferences)

	encode := func(v any) []byte {
		var buf bytes.Buffer
		testutils.NoError(t, gob.NewEncoder(&buf).Encode(v))
		return buf.Bytes()
	}

	// bad version
	err = (&Preferences{}).GobDecode(encode([]string{"version=not-a-version"}))
	testutils.Error(t, err, "bad version")

	// missing version falls back to default
	var m Preferences
	testutils.NoError(t, m.GobDecode(encode([]string{"a=b"})))
	testutils.Equal(t, version.Version("v1.0.0"), m.SchemaVersion())
	testutils.Equal(t, "b", strOf(m.data, "a"))
}

func TestPreferences_GobEncode_Errors(t *testing.T) {
	p := NewPreferences(version.Version("v1.0.0"))
	p.Set("", "x")
	_, err := p.GobEncode()
	testutils.Error(t, err, "empty key cannot be stored")
}

type secretSettings struct {
	S String `key:"s" secret:"true"`
	N String `key:"n"`
}

func (s *secretSettings) Blueprint() (*Blueprint, error) { return New(s) }

func TestSetting_IsSecret(t *testing.T) {
	b, err := New(&secretSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	schema, err := b.Schema("m", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		return
	}
	prof, err := schema.Profile("default", nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, prof.Get("s").IsSecret())
	testutils.Assert(t, !prof.Get("n").IsSecret())
	testutils.Assert(t, !Setting{}.IsSecret())
}

func TestExecutionMode_RoundTrip(t *testing.T) {
	for _, m := range []ExecutionMode{ModeProduction, ModeDevel, ModeTesting, ModeUnknown} {
		text, err := m.MarshalText()
		testutils.NoError(t, err)
		var got ExecutionMode
		testutils.NoError(t, got.UnmarshalText(text))
		testutils.Equal(t, m, got, m.String())
	}
}

func TestGetExecutionMode(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	os.Args = []string{"/usr/bin/app", "-test.v"}
	testutils.Equal(t, ModeTesting, getExecutionMode())

	os.Args = []string{"/usr/bin/app", "run"}
	testutils.Equal(t, ModeProduction, getExecutionMode())

	os.Args = []string{"/tmp/go-build123/b001/exe/app"}
	testutils.Equal(t, ModeDevel, getExecutionMode())

	os.Args = []string{os.TempDir() + "/some-long-name-here"}
	testutils.Equal(t, ModeDevel, getExecutionMode())

	os.Args = []string{`C:\Users\x\AppData\Local\Temp\app.exe`}
	testutils.Equal(t, ModeDevel, getExecutionMode())
}

func TestIsFieldSet_InvalidValue(t *testing.T) {
	testutils.Assert(t, !isFieldSet(reflect.Value{}))
	testutils.Assert(t, isFieldSet(reflect.ValueOf(String("x"))))
	testutils.Assert(t, !isFieldSet(reflect.ValueOf(String(""))))
}
