// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

// Package slug generates URL-safe, hyphen-separated slugs from arbitrary
// input strings.
package slug

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	// separatorRunRe collapses any run of hyphens/underscores -- including
	// mixed runs like "-_" -- into a single hyphen.
	separatorRunRe = regexp.MustCompile(`[-_]+`)
	// invalidCharsRe strips anything that isn't a lowercase ASCII letter,
	// digit, or hyphen.
	invalidCharsRe = regexp.MustCompile(`[^a-z0-9-]+`)
)

// foldDiacritics maps Latin letters with diacritical marks to their plain
// ASCII equivalent, so e.g. "héllo" becomes "hello" instead of being
// silently dropped by the ASCII-only filter applied afterwards. It covers
// the Latin-1 Supplement, Latin Extended-A and the Romanian letters of Latin
// Extended-B. Further Latin letters (the rest of Latin Extended-B and -C,
// Latin Extended Additional including Vietnamese, long s, capital eszett,
// ligatures and fullwidth Latin) are listed in foldExtra. Scripts with no
// Latin transliteration (e.g. CJK, Cyrillic, Arabic) are not covered, and
// their characters are dropped -- consistent with most lightweight slug
// generators, which don't attempt full romanization.
var foldDiacritics = map[rune]string{
	'À': "a", 'Á': "a", 'Â': "a", 'Ã': "a", 'Ä': "a", 'Å': "a", 'Ā': "a", 'Ă': "a", 'Ą': "a",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'Æ': "ae", 'æ': "ae",
	'Ç': "c", 'Ć': "c", 'Č': "c", 'ç': "c", 'ć': "c", 'č': "c",
	'Ð': "d", 'Ď': "d", 'Đ': "d", 'ð': "d", 'ď': "d", 'đ': "d",
	'È': "e", 'É': "e", 'Ê': "e", 'Ë': "e", 'Ē': "e", 'Ė': "e", 'Ę': "e", 'Ě': "e",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'Ì': "i", 'Í': "i", 'Î': "i", 'Ï': "i", 'Ī': "i", 'Į': "i",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'į': "i",
	'Ł': "l", 'Ĺ': "l", 'ł': "l", 'ĺ': "l",
	'Ñ': "n", 'Ń': "n", 'Ň': "n", 'ñ': "n", 'ń': "n", 'ň': "n",
	'Ò': "o", 'Ó': "o", 'Ô': "o", 'Õ': "o", 'Ö': "o", 'Ø': "o", 'Ō': "o",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o",
	'Œ': "oe", 'œ': "oe",
	'Ŕ': "r", 'Ř': "r", 'ŕ': "r", 'ř': "r",
	'Š': "s", 'Ś': "s", 'š': "s", 'ś': "s",
	'ß': "ss",
	// Latin Extended-A and -B letters used by Turkish, Hungarian, Romanian,
	// Maltese, Welsh, Latvian, Lithuanian, Sami and others.
	'Ĉ': "c", 'Ċ': "c", 'ĉ': "c", 'ċ': "c",
	'Ĕ': "e", 'ĕ': "e",
	'Ĝ': "g", 'Ğ': "g", 'Ġ': "g", 'Ģ': "g", 'ĝ': "g", 'ğ': "g", 'ġ': "g", 'ģ': "g",
	'Ĥ': "h", 'Ħ': "h", 'ĥ': "h", 'ħ': "h",
	'Ĩ': "i", 'Ĭ': "i", 'İ': "i", 'ĩ': "i", 'ĭ': "i", 'ı': "i",
	'Ĳ': "ij", 'ĳ': "ij",
	'Ĵ': "j", 'ĵ': "j",
	'Ķ': "k", 'ķ': "k", 'ĸ': "k",
	'Ļ': "l", 'Ľ': "l", 'Ŀ': "l", 'ļ': "l", 'ľ': "l", 'ŀ': "l",
	'Ņ': "n", 'Ŋ': "n", 'ņ': "n", 'ŉ': "n", 'ŋ': "n",
	'Ŏ': "o", 'Ő': "o", 'ŏ': "o", 'ő': "o",
	'Ŗ': "r", 'ŗ': "r",
	'Ŝ': "s", 'Ş': "s", 'Ș': "s", 'ŝ': "s", 'ş': "s", 'ș': "s",
	'Ţ': "t", 'Ŧ': "t", 'Ț': "t", 'ţ': "t", 'ŧ': "t", 'ț': "t",
	'Ũ': "u", 'Ŭ': "u", 'Ű': "u", 'Ų': "u", 'ũ': "u", 'ŭ': "u", 'ű': "u", 'ų': "u",
	'Ŵ': "w", 'ŵ': "w",
	'Ŷ': "y", 'ŷ': "y",
	'Ť': "t", 'ť': "t",
	'Þ': "th", 'þ': "th",
	'Ù': "u", 'Ú': "u", 'Û': "u", 'Ü': "u", 'Ū': "u", 'Ů': "u",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ū': "u", 'ů': "u",
	'Ý': "y", 'Ÿ': "y", 'ý': "y", 'ÿ': "y",
	'Ž': "z", 'Ź': "z", 'Ż': "z", 'ž': "z", 'ź': "z", 'ż': "z",
}

// Create generates a URL-safe, hyphen-separated slug from the provided
// string: it lowercases the input, transliterates Latin letters with
// diacritics (e.g. "é" -> "e", "ệ" -> "e"), the ligatures ﬀ–ﬆ, long s, ẞ
// and fullwidth Latin letters and digits to ASCII (see foldDiacritics and
// foldExtra for the exact set), drops combining marks, folds whitespace and any run of hyphens or
// underscores into a single hyphen, strips any remaining character that
// isn't a lowercase ASCII letter, digit, or hyphen, and trims leading or
// trailing hyphens.
//
// Characters whose NFKC decomposition is ASCII letters or digits are
// folded to that text rather than dropped (see foldCompat): superscript and
// subscript digits ("m²" -> "m2"), circled digits ("Room ①" -> "room-1"),
// circled letters, Roman numeral characters U+2160–U+217F ("Ⅷ" -> "viii"),
// and the ordinal indicators ª and º ("1ª" -> "1a"). The angstrom sign
// U+212B folds to "a", Ǣ ǣ Ǽ ǽ to "ae" and Ǿ ǿ to "o". The
// Latin turned e ǝ folds to "e" like Ə and ə.
//
// Letters outside the folded set, such as characters from scripts with no
// Latin transliteration (e.g. CJK, Cyrillic, Arabic), are dropped; if input consists entirely of such
// characters, Create returns "".
func Create(input string) string {
	var b strings.Builder
	for _, r := range input {
		// Go's regexp \s is ASCII-only, so detect Unicode whitespace (NBSP,
		// em space, ideographic space, ...) here; separatorRunRe folds the
		// resulting hyphens into a single one.
		if unicode.IsSpace(r) {
			b.WriteByte('-')
			continue
		}
		if folded, ok := foldDiacritics[r]; ok {
			b.WriteString(folded)
			continue
		}
		if folded, ok := foldExtra[r]; ok {
			b.WriteString(folded)
			continue
		}
		if folded, ok := foldCompat[r]; ok {
			b.WriteString(folded)
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}

	str := b.String()
	// Collapse separator runs (including mixed "-_" runs) to a single
	// hyphen before stripping invalid characters, since the strip step
	// doesn't treat "_" as valid on its own.
	str = separatorRunRe.ReplaceAllString(str, "-")
	str = invalidCharsRe.ReplaceAllString(str, "")
	// Stripping invalid characters can join two separators that were
	// previously apart only by now-removed characters (e.g. "a-!-b"
	// becomes "a--b"), so collapse separator runs once more.
	str = separatorRunRe.ReplaceAllString(str, "-")
	return strings.Trim(str, "-")
}

// IsValid reports whether slug is a valid slug as produced by Create: a
// non-empty, lowercase ASCII string of letters, digits, and single
// (non-repeated) hyphens, with no leading or trailing hyphen.
func IsValid(slug string) bool {
	if slug == "" || strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") || strings.Contains(slug, "--") {
		return false
	}
	return !invalidCharsRe.MatchString(slug)
}
