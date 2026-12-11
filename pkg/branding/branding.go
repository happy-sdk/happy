// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

// Package branding provides a builder for an application's identity
// (Brand): its name, version, slug, description, terminal color theme, and
// color palette.
//
// Usage:
//
//	brand, err := branding.New(branding.Info{Name: "My App", Slug: "my-app"}).
//		WithPalette(branding.ColorPalette{Primary: "21"}).
//		Build()
package branding

import "github.com/happy-sdk/happy/pkg/tui/ansicolor"

// New returns a new Brand Builder seeded with the given Info. Call Build to
// obtain the resulting *Brand.
func New(info Info) *Builder {
	return &Builder{
		brand: &Brand{
			info: info,
			ansi: ansicolor.New(),
		},
	}
}
