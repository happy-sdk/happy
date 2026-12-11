// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package i18n

import (
	"net/http"

	"golang.org/x/text/language"
)

// I18nMiddleware determines the request's language and adds it to the
// request context (see WithLanguage), for a downstream handler to read
// back with LanguageFromContext and render with TL:
//
//	lang, _ := i18n.LanguageFromContext(r.Context())
//	fmt.Fprint(w, i18n.TL(lang, "com.example.app.greeting"))
//
// The language is the first of, in order: the "lang" query parameter, the
// "Accept-Language" header's most preferred tag that is supported (tags are
// tried in q-value order), the "language" cookie, or (if none of those
// yields a supported language) GetLanguage's process-wide current
// language. A source that is unparseable or matches no supported language
// never fails the request, it just falls through to the next source.
func I18nMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := extractLanguage(r)
		ctx := WithLanguage(r.Context(), lang)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// matchSupported resolves tag against the supported languages, reporting
// false when the matcher has no confidence in any of them.
func matchSupported(tag language.Tag) (language.Tag, bool) {
	supported := mngr.getSupported()
	if len(supported) == 0 {
		return language.Und, false
	}
	_, index, conf := language.NewMatcher(supported).Match(tag)
	if conf == language.No || index < 0 || index >= len(supported) {
		return language.Und, false
	}
	return supported[index], true
}

// parseSupported parses s and resolves it to a supported language.
func parseSupported(s string) (language.Tag, bool) {
	if s == "" {
		return language.Und, false
	}
	tag, err := language.Parse(s)
	if err != nil {
		return language.Und, false
	}
	return matchSupported(tag)
}

// extractLanguage implements I18nMiddleware's source precedence - see its
// doc comment.
func extractLanguage(r *http.Request) language.Tag {
	if lang, ok := parseSupported(r.URL.Query().Get("lang")); ok {
		return lang
	}

	if acceptLang := r.Header.Get("Accept-Language"); acceptLang != "" {
		tags, _, _ := language.ParseAcceptLanguage(acceptLang)
		for _, tag := range tags {
			if lang, ok := matchSupported(tag); ok {
				return lang
			}
		}
	}

	if cookie, err := r.Cookie("language"); err == nil {
		if lang, ok := parseSupported(cookie.Value); ok {
			return lang
		}
	}

	return getLanguage()
}
