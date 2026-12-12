// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package branding

import (
	"fmt"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/tui/ansicolor"
)

func fullTheme() ansicolor.Theme {
	n := uint8(0)
	c := func() ansicolor.Color {
		n++
		return ansicolor.RGB(n, n+1, n+2)
	}
	return ansicolor.Theme{
		Primary: c(), Secondary: c(), Accent: c(), Success: c(), Info: c(),
		Warning: c(), Error: c(), Debug: c(), Notice: c(), NotImplemented: c(),
		Deprecated: c(), BUG: c(), Light: c(), Dark: c(), Muted: c(),
	}
}

func fullPalette() ColorPalette {
	return ColorPalette{
		Primary: "#000001", Secondary: "#000002", Accent: "#000003",
		Highlight: "#000004", Info: "#000005", Success: "#000006",
		Warning: "#000007", Danger: "#000008",
	}
}

func TestBuildInfoRoundTrip(t *testing.T) {
	info := Info{
		Name:        "Test App",
		Version:     "1.0.0",
		Slug:        "test-app",
		Description: "a test application",
	}
	brand, err := New(info).Build()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, info, brand.Info(), "Info() must round-trip every field")
}

// TestBuildEmptyInfoSucceeds documents that Build deliberately accepts an
// empty Info: some bootstrap paths (e.g. under testing.Testing(), see
// sdk/app/internal/initializer) construct a Brand before a name or slug
// has been resolved, and Build erroring on that case breaks them.
func TestBuildEmptyInfoSucceeds(t *testing.T) {
	brand, err := New(Info{}).Build()
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NotNil(t, brand) {
		return
	}
	testutils.Equal(t, Info{}, brand.Info())
}

func TestBuildPartialInfoSucceeds(t *testing.T) {
	for _, info := range []Info{{Name: "Test"}, {Slug: "test"}} {
		brand, err := New(info).Build()
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, info, brand.Info())
	}
}

func TestZeroValues(t *testing.T) {
	var brand Brand
	testutils.Equal(t, Info{}, brand.Info())
	testutils.Equal(t, ColorPalette{}, brand.Colors())
	testutils.EqualAny(t, ansicolor.Theme{}, brand.ANSI())

	built, err := New(Info{}).Build()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, ColorPalette{}, built.Colors(), "palette defaults to zero value")
}

func TestBuilderWithANSI(t *testing.T) {
	theme := fullTheme()
	brand, err := New(Info{Name: "Test"}).WithANSI(theme).Build()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.EqualAny(t, theme, brand.ANSI(), "ANSI() must equal the whole theme set via WithANSI")
}

func TestBuilderWithPalette(t *testing.T) {
	palette := fullPalette()
	brand, err := New(Info{Name: "Test"}).WithPalette(palette).Build()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, palette, brand.Colors(), "Colors() must equal the whole palette")
}

func TestBuilderOrderIndependent(t *testing.T) {
	info, theme, palette := Info{Name: "Test", Version: "2"}, fullTheme(), fullPalette()
	a, err := New(info).WithANSI(theme).WithPalette(palette).Build()
	if !testutils.NoError(t, err) {
		return
	}
	b, err := New(info).WithPalette(palette).WithANSI(theme).Build()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.EqualAny(t, *a, *b, "With* chaining order must not matter")
	testutils.EqualAny(t, theme, b.ANSI())
	testutils.Equal(t, palette, b.Colors())
}

func TestDefaultANSITheme(t *testing.T) {
	brand, err := New(Info{Name: "Test"}).Build()
	if !testutils.NoError(t, err) {
		return
	}
	// New() seeds the builder with the default theme even if WithANSI is
	// never called.
	testutils.EqualAny(t, ansicolor.New(), brand.ANSI())
	testutils.Assert(t, brand.ANSI().Primary.Valid())
}

func TestBuildReturnsIndependentCopy(t *testing.T) {
	b := New(Info{Name: "a"})
	first, err := b.Build()
	if !testutils.NoError(t, err) {
		return
	}
	theme := first.ANSI()

	b.WithPalette(ColorPalette{Primary: "x"})
	b.WithANSI(ansicolor.Theme{})
	testutils.Equal(t, "", first.Colors().Primary, "earlier Brand palette mutated")
	testutils.EqualAny(t, theme, first.ANSI(), "earlier Brand ANSI theme mutated")

	second, err := b.Build()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NotEqual(t, first, second, "two Builds returned the same pointer")

	b.WithPalette(ColorPalette{Primary: "y"})
	testutils.Equal(t, "x", second.Colors().Primary, "second Brand mutated")
	testutils.Equal(t, "", first.Colors().Primary, "first Brand affected")
}

func TestZeroValueBuilder(t *testing.T) {
	var z Builder
	pal := fullPalette()
	theme := fullTheme()
	if !testutils.Equal(t, &z, z.WithPalette(pal)) {
		return
	}
	z.WithANSI(theme)
	b, err := z.Build()
	if !testutils.NoError(t, err) || !testutils.Assert(t, b != nil, "Build returned nil Brand") {
		return
	}
	testutils.Equal(t, pal, b.Colors())
	testutils.EqualAny(t, theme, b.ANSI())
	testutils.Equal(t, Info{}, b.Info())
}

func TestZeroValueBuilderBuildDefaults(t *testing.T) {
	var z Builder
	b, err := z.Build()
	if !testutils.NoError(t, err) || !testutils.Assert(t, b != nil, "Build returned nil Brand") {
		return
	}
	testutils.EqualAny(t, ansicolor.New(), b.ANSI())
	testutils.Equal(t, ColorPalette{}, b.Colors())
}

func ExampleNew() {
	brand, err := New(Info{Name: "My App", Slug: "my-app"}).
		WithPalette(ColorPalette{Primary: "21", Secondary: "#0000ff"}).
		Build()
	if err != nil {
		panic(err)
	}
	fmt.Println(brand.Info().Name, brand.Colors().Primary, brand.Colors().Secondary)
	// Output: My App 21 #0000ff
}
