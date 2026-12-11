// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package branding

import (
	"github.com/happy-sdk/happy/pkg/tui/ansicolor"
)

// Brand is an application's identity: its Info, terminal color theme, and
// color palette. Construct one via New(...).Build().
type Brand struct {
	info   Info
	ansi   ansicolor.Theme
	colors ColorPalette
}

// Info identifies an application: its display name, version, slug (a
// URL/filesystem-safe identifier, see pkg/strings/slug), and a short
// description.
type Info struct {
	Name        string
	Version     string
	Slug        string
	Description string
}

// Info returns the brand's Info.
func (b *Brand) Info() Info {
	return b.info
}

// ANSI returns the brand's terminal color theme, used to render colored CLI
// output (help text, banners, etc).
func (b *Brand) ANSI() ansicolor.Theme {
	return b.ansi
}

// Colors returns the brand's color palette.
func (b *Brand) Colors() ColorPalette {
	return b.colors
}

// ColorPalette is a set of named brand colors, each given as a string.
//
// The values are not validated and are stored exactly as given. As of this
// writing nothing in this repository consumes Brand.Colors(); the format is
// therefore whatever the consuming application chooses, for example an ANSI
// 256-color index or a hex color:
//
//	palette := ColorPalette{Primary: "21", Secondary: "#0000ff"}
//
// It is independent of Brand.ANSI(): the terminal output of the framework
// (e.g. help text) is rendered from the ansicolor.Theme, not from this palette.
type ColorPalette struct {
	Primary   string
	Secondary string
	Accent    string
	Highlight string
	Info      string
	Success   string
	Warning   string
	Danger    string
}
