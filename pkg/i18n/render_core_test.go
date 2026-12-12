// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package i18n

import (
	"fmt"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

func TestFormatInto_Table(t *testing.T) {
	restoreState(t)
	prn := message.NewPrinter(language.English)
	de := message.NewPrinter(language.German)
	tests := []struct {
		name string
		verb string
		val  any
		prn  *message.Printer
		want string
	}{
		{"d int", "d", int(-42), prn, "-42"},
		{"d int8", "d", int8(-8), prn, "-8"},
		{"d int16", "d", int16(-16), prn, "-16"},
		{"d int32", "d", int32(-32), prn, "-32"},
		{"d int64", "d", int64(-64), prn, "-64"},
		{"d uint", "d", uint(1), prn, "1"},
		{"d uint8", "d", uint8(255), prn, "255"},
		{"d uint16", "d", uint16(65535), prn, "65535"},
		{"d uint32", "d", uint32(4294967295), prn, "4294967295"},
		{"d uint64", "d", uint64(18446744073709551615), prn, "18446744073709551615"},
		{"d string mismatch", "d", "x", prn, "%!d(string=x)"},
		{"s string", "s", "hi", prn, "hi"},
		{"s non-string", "s", 5, prn, "%!s(int=5)"},
		{"any string", "v", "hi", prn, "hi"},
		{"number int en", "number", 1234567, prn, "1,234,567"},
		{"number int de", "number", 1234567, de, "1.234.567"},
		{"number float en", "number", 1234.5, prn, "1,234.5"},
		{"number nil printer", "number", 12, nil, "12"},
		{"currency non-amount float", "currency", 1234.5, prn, "%!currency(float64=1234.5)"},
		{"currency string", "currency", "x", prn, "%!currency(string=x)"},
		{"currency nil printer", "currency", currency.USD.Amount(1.5), nil, "%!currency(currency.Amount=USD 1.50)"},
		{"currency amount", "currency", currency.USD.Amount(1234.5), prn, "$ 1,234.50"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := compileVerb(tt.verb)
			var dst []byte
			formatInto(&dst, language.English, v, tt.val, tt.prn)
			testutils.Equal(t, tt.want, string(dst))
		})
	}
}

func TestRender_IntegerTypesThroughVerbs(t *testing.T) {
	restoreState(t)
	Initialize(language.English)
	_ = RegisterTranslation(language.English, "test.core.d", "n={n:d}")
	_ = RegisterTranslation(language.English, "test.core.num", "n={n:number}")
	vals := []struct {
		val any
		d   string
		grp string
	}{
		{int(-1234), "n=-1234", "n=-1,234"},
		{int8(-12), "n=-12", "n=-12"},
		{int16(-1234), "n=-1234", "n=-1,234"},
		{int32(-123456), "n=-123456", "n=-123,456"},
		{int64(-1234567), "n=-1234567", "n=-1,234,567"},
		{uint(1234), "n=1234", "n=1,234"},
		{uint8(250), "n=250", "n=250"},
		{uint16(65535), "n=65535", "n=65,535"},
		{uint32(4000000000), "n=4000000000", "n=4,000,000,000"},
		{uint64(5000000000), "n=5000000000", "n=5,000,000,000"},
	}
	for _, v := range vals {
		t.Run(fmt.Sprintf("%T", v.val), func(t *testing.T) {
			testutils.Equal(t, v.d, T("test.core.d", "n", v.val))
			testutils.Equal(t, v.grp, T("test.core.num", "n", v.val))
		})
	}
}

func TestRender_CurrencyThroughT(t *testing.T) {
	restoreState(t)
	Initialize(language.English)
	_ = RegisterTranslation(language.English, "test.core.cur", "{a:currency}")
	testutils.Equal(t, "$ 1,234.50", T("test.core.cur", Any("a", currency.USD.Amount(1234.5))))
	testutils.Equal(t, "%!currency(int=7)", T("test.core.cur", Any("a", 7)))
	testutils.Equal(t, "%!currency(string=x)", T("test.core.cur", "a", "x"))
}

func TestArgList_ArrayAndExt(t *testing.T) {
	restoreState(t)
	var args []any
	for i := 0; i < 12; i++ {
		args = append(args, fmt.Sprintf("k%d", i), i)
	}
	// repeated keys: one living in the array part, one in ext.
	args = append(args, "k0", 100, "k10", 200)
	a := buildArgList(args)
	testutils.Equal(t, 8, a.n)
	testutils.Equal(t, 4, len(a.ext))
	for key, want := range map[string]int{"k0": 100, "k1": 1, "k7": 7, "k8": 8, "k10": 200, "k11": 11} {
		v, ok := a.lookup(key)
		testutils.Assert(t, ok, key)
		testutils.Equal(t, want, v.(int), key)
	}
	_, ok := a.lookup("nope")
	testutils.Assert(t, !ok)
}

func TestRender_ManyArgsLastWins(t *testing.T) {
	restoreState(t)
	Initialize(language.English)
	_ = RegisterTranslation(language.English, "test.core.many",
		"{a:d} {b:d} {c:d} {d:d} {e:d} {f:d} {g:d} {h:d} {i:d} {j:d}")
	got := T("test.core.many",
		"a", 1, "b", 2, "c", 3, "d", 4, "e", 5, "f", 6, "g", 7, "h", 8, "i", 9, "j", 10,
		"a", 11, "j", 20)
	testutils.Equal(t, "11 2 3 4 5 6 7 8 9 20", got)
}

func TestHasFmtVerb_Table(t *testing.T) {
	restoreState(t)
	tests := map[string]bool{
		"":          false,
		"plain":     false,
		"100%":      false,
		"%%":        false,
		"%%d":       false,
		"a %% b %d": true,
		"%d":        true,
		"%s":        true,
		"%5d":       true,
		"%-5s":      true,
		"%+d":       true,
		"% d":       true,
		"%#x":       true,
		"%.2f":      true,
		"%08.3f":    true,
		"% ":        false,
		"%5":        false,
		"%5!":       false,
		"%!d":       false,
		"50% off":   true,
	}
	for in, want := range tests {
		testutils.Equal(t, want, hasFmtVerb(in), "hasFmtVerb(%q)", in)
	}
}

func TestGetMessageArgTypes_Kinds(t *testing.T) {
	restoreState(t)
	Initialize(language.English)
	testutils.NoError(t, RegisterTranslation(language.English, "test.core.at.str", "{n:d} {s:s} {p:currency}"))
	testutils.NoError(t, RegisterTranslation(language.English, "test.core.at.msg", NewMessage("{n:number} items")))

	types, ok := GetMessageArgTypes(language.English, "test.core.at.str")
	if !testutils.Assert(t, ok) {
		return
	}
	testutils.Equal(t, 3, len(types))
	testutils.Equal(t, ArgTypeDecimal, types["n"])
	testutils.Equal(t, ArgTypeString, types["s"])
	testutils.Equal(t, ArgTypeCurrency, types["p"])

	types, ok = GetMessageArgTypes(language.English, "test.core.at.msg")
	if !testutils.Assert(t, ok) {
		return
	}
	testutils.Equal(t, 1, len(types))
	testutils.Equal(t, ArgTypeNumber, types["n"])

	types, ok = GetMessageArgTypes(language.English, "test.core.at.unregistered")
	testutils.Assert(t, !ok)
	testutils.Equal(t, 0, len(types))
}

func TestManager_MessageArgTypes_OtherValue(t *testing.T) {
	restoreState(t)
	m := newManager()
	m.dictionaries[language.English] = map[string]any{"k": 42}
	types, ok := m.messageArgTypes(language.English, "k")
	testutils.Assert(t, ok)
	testutils.NotNil(t, types)
	testutils.Equal(t, 0, len(types))
	_, ok = m.messageArgTypes(language.French, "k")
	testutils.Assert(t, !ok)
}

func TestManager_GetPrinterFor_Branches(t *testing.T) {
	restoreState(t)
	m := newManager()
	m.langs = []language.Tag{language.English, language.French, language.German}
	m.currentLang = language.French
	m.currentPrinter = message.NewPrinter(language.French)
	m.fallbackLang = language.English
	m.fallbackPrinter = message.NewPrinter(language.English)

	_, err := m.getPrinterFor(language.Japanese)
	testutils.ErrorIs(t, err, ErrLanguageNotSupported)

	p, err := m.getPrinterFor(language.French)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, p == m.currentPrinter, "current printer")

	p, err = m.getPrinterFor(language.English)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, p == m.fallbackPrinter, "fallback printer")

	p1, err := m.getPrinterFor(language.German)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NotNil(t, p1)
	testutils.Equal(t, "1.234", p1.Sprintf("%d", 1234))
	p2, err := m.getPrinterFor(language.German)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, p1 == p2, "cached printer reused")
}

func TestManager_GetPrinterFor_Concurrent(t *testing.T) {
	restoreState(t)
	m := newManager()
	m.langs = []language.Tag{language.English, language.French, language.German}
	m.currentLang = language.French
	m.currentPrinter = message.NewPrinter(language.French)
	m.fallbackLang = language.English
	m.fallbackPrinter = message.NewPrinter(language.English)

	const n = 8
	var wg sync.WaitGroup
	printers := make([]*message.Printer, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			printers[i], errs[i] = m.getPrinterFor(language.German)
		}(i)
	}
	close(start)
	wg.Wait()
	for i := 0; i < n; i++ {
		testutils.NoError(t, errs[i])
		testutils.Assert(t, printers[i] == printers[0], "all callers must share one cached printer")
	}
}
