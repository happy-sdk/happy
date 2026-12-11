// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package branding

import "github.com/happy-sdk/happy/pkg/tui/ansicolor"

// Builder assembles a Brand. Obtain one from New to seed it with Info; the
// zero value is also ready to use and behaves like New(Info{}): it starts
// with an empty Info, no palette and the default ANSI theme. A Builder must
// not be copied after first use and is not safe for concurrent use.
type Builder struct {
	brand *Brand
}

// init lazily creates the underlying Brand, with the same defaults as New.
func (b *Builder) init() *Brand {
	if b.brand == nil {
		b.brand = &Brand{ansi: ansicolor.New()}
	}
	return b.brand
}

// Build returns a non-nil copy of the configured Brand, so later Builder calls do not
// affect Brands already built. The error return exists for forward
// compatibility (e.g. future validation); it is currently always nil. An
// empty Info (no name, no slug) is accepted, since some bootstrap paths
// (e.g. under testing.Testing()) construct a Brand before a name or slug
// has been resolved.
func (b *Builder) Build() (*Brand, error) {
	c := *b.init()
	return &c, nil
}

// WithANSI sets the terminal color theme of the Brand, replacing the default
// theme (ansicolor.New()) as a whole; it returns b for chaining. It is safe to
// call on a zero-value Builder.
func (b *Builder) WithANSI(ansi ansicolor.Theme) *Builder {
	b.init().ansi = ansi
	return b
}

// WithPalette sets the color palette of the Brand, replacing any previous one
// as a whole; it returns b for chaining. It is safe to call on a zero-value
// Builder.
func (b *Builder) WithPalette(palette ColorPalette) *Builder {
	b.init().colors = palette
	return b
}
