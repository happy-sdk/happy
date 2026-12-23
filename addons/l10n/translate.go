// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"bufio"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/text/language"
)

func l10nTranslate() *command.Command {
	cmd := command.New("translate",
		command.Config{
			Description: settings.String(l10np + ".translate.description"),
			Immediate:   true,
			// translate [key [value]]: at most a key and a value.
			MaxArgs:    2,
			MaxArgsErr: "invalid arguments: expected 0, 1, or 2 positional arguments",
		})

	cmd.WithFlags(
		varflag.StringFunc("lang", "", l10np+".translate.flag_lang", "l"),
		// By default, prompt only for application translations. Use --with-deps to include dependency keys.
		varflag.BoolFunc("with-deps", false, l10np+".translate.flag_with_deps"),
	)

	cmd.Do(func(sess *session.Context, args action.Args) error {
		langFlag := args.Flag("lang").String()
		includeDeps := args.Flag("with-deps").Var().Bool()
		positionalArgs := args.Args()

		// Non-interactive mode: both i18n_key and value provided with --lang flag
		// Usage: translate --lang=et com.github.happy-sdk.happy.sdk.cli.flags.debug "Luba debug-taseme logimine"
		if len(positionalArgs) >= 2 && langFlag != "" {
			i18nKey := positionalArgs[0].String()
			value := positionalArgs[1].String()
			lang, err := language.Parse(langFlag)
			if err != nil {
				return fmt.Errorf("invalid language: %w", err)
			}
			if err := checkLangSupported(sess, lang, langFlag); err != nil {
				return err
			}
			return setTranslation(sess, lang, i18nKey, value)
		}

		if len(positionalArgs) >= 2 {
			return fmt.Errorf("invalid arguments: translating a key and a value requires --lang")
		}

		// Interactive mode: no arguments provided, loop through all missing translations
		if len(positionalArgs) == 0 {
			if langFlag != "" {
				lang, err := language.Parse(langFlag)
				if err != nil {
					return fmt.Errorf("invalid language: %w", err)
				}
				if err := checkLangSupported(sess, lang, langFlag); err != nil {
					return err
				}
				return interactiveModeForLanguages(sess, includeDeps, []language.Tag{lang})
			}
			return interactiveMode(sess, includeDeps)
		}

		// Single key mode: translate specific key for missing languages
		if len(positionalArgs) == 1 {
			i18nKey := positionalArgs[0].String()
			if langFlag != "" {
				// Translate specific key for specific language (interactive prompt)
				lang, err := language.Parse(langFlag)
				if err != nil {
					return fmt.Errorf("invalid language: %w", err)
				}
				if err := checkLangSupported(sess, lang, langFlag); err != nil {
					return err
				}
				return translateSpecificKeyForLang(sess, lang, i18nKey)
			}
			// Translate specific key for all missing languages (interactive prompts)
			return translateSpecificKeyInteractive(sess, i18nKey)
		}

		return fmt.Errorf("invalid arguments: expected 0, 1, or 2 positional arguments")
	})

	return cmd
}

// setTranslation is the non-interactive "translate --lang <l> <key> <value>" path.
func setTranslation(sess *session.Context, lang language.Tag, key, value string) error {
	if !isRegisteredKey(key) {
		return fmt.Errorf("key %q not found", key)
	}
	return updateTranslation(sess, lang, key, value)
}

// isRegisteredKey reports whether key is a translation key known to i18n.
func isRegisteredKey(key string) bool {
	for _, entry := range i18n.GetAllTranslations() {
		if entry.Key == key {
			return true
		}
	}
	return false
}

// checkLangSupported returns an error if the application restricts its
// languages (app.i18n.supported) and lang is not among them.
func checkLangSupported(sess *session.Context, lang language.Tag, name string) error {
	supported := getAppSupportedLanguages(sess)
	if len(supported) == 0 {
		return nil
	}
	if slices.Contains(supported, lang) {
		return nil
	}
	return fmt.Errorf("language %s is not supported by this application", name)
}

func interactiveMode(sess *session.Context, includeDeps bool) error {
	return interactiveModeForLanguages(sess, includeDeps, nil)
}

// interactiveModeForLanguages prompts for the missing translations of the
// given languages. With none given it uses the application's supported
// languages, falling back to every i18n language.
func interactiveModeForLanguages(sess *session.Context, includeDeps bool, languages []language.Tag) error {
	fmt.Println("Starting interactive translation for all missing keys...")
	fallbackLang := i18n.GetFallbackLanguage()
	if len(languages) == 0 {
		appSupportedLangs := getAppSupportedLanguages(sess)
		if len(appSupportedLangs) > 0 {
			languages = appSupportedLangs
		} else {
			for _, lang := range i18n.GetLanguages() {
				if lang == fallbackLang {
					continue
				}
				languages = append(languages, lang)
			}
		}
	}

	for _, lang := range languages {
		if lang == fallbackLang {
			continue
		}
		report := i18n.GetTranslationReport(lang)

		// Filter missing entries based on whether they belong to the app or dependencies.
		deps, err := getDependencyIdentifiers(sess)
		if err != nil {
			return fmt.Errorf("failed to get dependency identifiers: %w", err)
		}

		missingEntries := make([]i18n.TranslationEntry, 0, len(report.MissingEntries))
		for _, entry := range report.MissingEntries {
			isDep, err := isDependencyKeyForEntry(entry.Key, deps)
			if err != nil {
				return err
			}
			if !includeDeps && isDep {
				continue
			}
			if includeDeps || !isDep {
				missingEntries = append(missingEntries, entry)
			}
		}

		if len(missingEntries) > 0 {
			fmt.Printf("\n--- Missing translations for %s (%d entries) ---\n", lang.String(), len(missingEntries))
			for _, entry := range missingEntries {
				fmt.Printf("Key: %q\n", entry.Key)
				fmt.Printf("Fallback (%s): %q\n", fallbackLang.String(), entry.Fallback)
				fmt.Printf("Enter translation for %q in %s (leave empty to skip): ", entry.Key, lang.String())
				input, err := readLine()
				if err != nil {
					return err
				}
				if input != "" {
					if err := updateTranslation(sess, lang, entry.Key, input); err != nil {
						return err
					}
				}
			}
		}
	}
	fmt.Println("\nInteractive translation session completed.")
	return nil
}

func translateSpecificKeyInteractive(sess *session.Context, key string) error {
	fmt.Printf("Translating key: %q\n", key)
	var targetEntry *i18n.TranslationEntry
	allEntries := i18n.GetAllTranslations()
	for i := range allEntries {
		if allEntries[i].Key == key {
			targetEntry = &allEntries[i]
			break
		}
	}
	if targetEntry == nil {
		return fmt.Errorf("key %q not found", key)
	}

	// Use app configuration for languages where possible
	appSupportedLangs := getAppSupportedLanguages(sess)
	fallbackLang := i18n.GetFallbackLanguage()
	var languages []language.Tag
	if len(appSupportedLangs) > 0 {
		languages = appSupportedLangs
	} else {
		all := i18n.GetLanguages()
		for _, lang := range all {
			if lang == fallbackLang {
				continue
			}
			languages = append(languages, lang)
		}
	}

	prompted := false
	for _, lang := range languages {
		if lang == fallbackLang {
			continue // Skip fallback language as it's the source
		}
		if _, ok := targetEntry.Translations[lang]; !ok {
			prompted = true
			fmt.Printf("Missing translation for %s (Fallback: %q):\n", lang.String(), targetEntry.Fallback)
			fmt.Printf("Enter translation for %q in %s: ", key, lang.String())
			input, err := readLine()
			if err != nil {
				return err
			}
			if input != "" {
				if err := updateTranslation(sess, lang, key, input); err != nil {
					return err
				}
			}
		}
	}
	if !prompted {
		fmt.Printf("Key %q is already fully translated.\n", key)
	}
	return nil
}

func translateSpecificKeyForLang(sess *session.Context, lang language.Tag, key string) error {
	allEntries := i18n.GetAllTranslations()
	var targetEntry *i18n.TranslationEntry
	for _, entry := range allEntries {
		if entry.Key == key {
			targetEntry = &entry
			break
		}
	}

	if targetEntry == nil {
		return fmt.Errorf("key %q not found", key)
	}

	if _, ok := targetEntry.Translations[lang]; ok {
		fmt.Printf("Key %q already has translation for %s.\n", key, lang.String())
		return nil
	}

	fmt.Printf("Enter translation for %q in %s (Fallback: %q): ", key, lang.String(), targetEntry.Fallback)
	input, err := readLine()
	if err != nil {
		return err
	}
	if input != "" {
		return updateTranslation(sess, lang, key, input)
	}
	return nil
}

var (
	stdinMu     sync.Mutex
	stdinReader *bufio.Reader
	stdinFile   *os.File
)

// readLine reads a full line from stdin, allowing empty input to be treated as "skip".
// All calls share one buffered reader: a fresh reader per call would swallow
// any buffered input beyond the first line. The reader is rebuilt if os.Stdin
// has been replaced. At EOF the remaining (possibly empty) text is returned
// without error.
func readLine() (string, error) {
	stdinMu.Lock()
	defer stdinMu.Unlock()
	if stdinReader == nil || stdinFile != os.Stdin {
		stdinFile = os.Stdin
		stdinReader = bufio.NewReader(os.Stdin)
	}
	line, err := stdinReader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// updateTranslation saves a translation to the appropriate JSON file based on whether
// the key belongs to the application or a dependency. App translations are saved to
// <lang>.json files, while dependency translations are saved to dependencies.json.
// It is a thin, CLI-facing wrapper around saveTranslation: the only thing it adds is
// the "Translation saved to ..." stdout message the interactive prompts have always
// printed. Callers that must not write to stdout (the TUI, whose alt-screen renderer
// a stray fmt.Printf would corrupt) call saveTranslation directly instead.
func updateTranslation(sess *session.Context, lang language.Tag, key, value string) error {
	path, err := saveTranslation(sess, lang, key, value)
	if err != nil {
		return err
	}
	fmt.Printf("Translation saved to %s\n", path)
	return nil
}

// saveTranslation resolves key against the current session (module root,
// dependency-vs-application ownership, and - for application keys - the
// project's configured file layout), writes the translation to the right
// JSON file on disk, and registers it with the i18n package so it's
// reflected immediately (see pkg/i18n.RegisterTranslation). It is the
// shared core of updateTranslation (the CLI prompts of `l10n translate`, the
// only place translations are edited; the TUI is read-only and never calls
// it) - unlike updateTranslation it never prints and never wraps a
// lower-level error, so a caller that must not write to stdout can turn a
// failure into its own status message.
func saveTranslation(sess *session.Context, lang language.Tag, key, value string) (path string, err error) {
	moduleRoot, err := findModuleRoot(sess)
	if err != nil {
		return "", fmt.Errorf("failed to find module root: %w", err)
	}
	l10nDir := filepath.Join(moduleRoot, "l10n")

	deps, err := getDependencyIdentifiers(sess)
	if err != nil {
		return "", fmt.Errorf("failed to check if key is dependency: %w", err)
	}
	isDep, err := isDependencyKeyForEntry(key, deps)
	if err != nil {
		return "", fmt.Errorf("failed to check if key is dependency: %w", err)
	}

	if isDep {
		// Extract the root key (package identifier) from the full translation key
		// Example: "com.github.happy-sdk.happy.sdk.cli.flags.version"
		//          -> root key: "com.github.happy-sdk.happy.sdk.cli"
		rootKey := extractRootKeyFromDeps(key, deps)
		if key == rootKey {
			return "", fmt.Errorf("key %q is a dependency root, not a translation key", key)
		}
		keyWithoutRoot := strings.TrimPrefix(key, rootKey+".")
		path, err = writeDependencyTranslation(l10nDir, rootKey, lang, keyWithoutRoot, value)
	} else {
		// Get the app's module identifier prefix to remove from the key
		prefix, perr := getAppModulePrefix(sess)
		if perr != nil {
			return "", fmt.Errorf("failed to get app module prefix: %w", perr)
		}
		// Remove the module prefix to get the relative key path
		// Example: prefix = "com.github.happy-sdk.banctl"
		//          key = "com.github.happy-sdk.banctl.help.description"
		//          jsonKey = "help.description"
		if !strings.HasPrefix(key, prefix+".") {
			return "", fmt.Errorf("key %q does not start with app module prefix %q", key, prefix)
		}
		jsonKey := strings.TrimPrefix(key, prefix+".")

		cnf, cerr := loadL10nFileConfigFrom(moduleRoot, projectFileName(sess))
		if cerr != nil {
			return "", cerr
		}
		path, err = writeAppTranslation(l10nDir, cnf, lang, jsonKey, value)
	}
	if err != nil {
		return "", err
	}

	// Register the translation in the i18n system (allows overwriting existing keys)
	if err := i18n.RegisterTranslation(lang, key, value); err != nil {
		return "", fmt.Errorf("failed to register translation: %w", err)
	}

	return path, nil
}

// writeAppTranslation persists a single application key/value pair to disk
// under l10nDir according to cnf's configured layout, and returns the path
// written to. It always reads the file's current contents before writing -
// never a blind overwrite - so that concurrent keys already saved to the
// same file survive. That matters most for layoutUnified, where every
// language shares one file: overwriting it wholesale on each save would
// clobber every other language's translations saved earlier in the same
// file. For layoutPerLang each language already has its own file, so the
// read-modify-write is mostly about preserving sibling keys within that
// one language rather than sibling languages.
func writeAppTranslation(l10nDir string, cnf l10nFileConfig, lang language.Tag, jsonKey, value string) (string, error) {
	path, err := cnf.appFilePath(l10nDir, lang)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(l10nDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create l10n directory: %w", err)
	}

	translations, err := readJSONMap(path)
	if err != nil {
		return "", err
	}

	if cnf.isUnified() {
		// Every language's keys live side by side in this one file, nested
		// one level deeper under their own language tag.
		langKey := lang.String()
		langMap, ok := translations[langKey].(map[string]any)
		if !ok {
			langMap = make(map[string]any)
		}
		if err := setNestedValue(langMap, jsonKey, value); err != nil {
			return "", err
		}
		translations[langKey] = langMap
	} else if err := setNestedValue(translations, jsonKey, value); err != nil {
		return "", err
	}

	if err := writeJSONMap(path, translations); err != nil {
		return "", err
	}
	return path, nil
}

// writeDependencyTranslation persists a single dependency key/value pair
// to l10nDir's dependencies.json, whose path and nested shape
// (rootKey -> lang -> keyWithoutRoot -> value) are fixed regardless of the
// app's own l10nFileConfig layout - dependencies.json is never split
// per-language or renamed. Like writeAppTranslation, this always
// read-modifies-writes the file so other root keys/languages already
// saved there survive.
func writeDependencyTranslation(l10nDir string, rootKey string, lang language.Tag, keyWithoutRoot, value string) (string, error) {
	if err := os.MkdirAll(l10nDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create l10n directory: %w", err)
	}
	path := filepath.Join(l10nDir, "dependencies.json")

	translations, err := readJSONMap(path)
	if err != nil {
		return "", err
	}

	// Construct the nested JSON path: rootKey.lang.keyWithoutRoot
	// This creates the structure: dependencies[rootKey][lang][keyWithoutRoot] = value
	jsonKey := rootKey + "." + lang.String() + "." + keyWithoutRoot
	if err := setNestedValue(translations, jsonKey, value); err != nil {
		return "", err
	}

	if err := writeJSONMap(path, translations); err != nil {
		return "", err
	}
	return path, nil
}

// readJSONMap reads and parses path as a JSON object, returning an empty
// map (not an error) if the file doesn't exist yet - the common case for
// the very first translation saved to a given file.
func readJSONMap(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]any), nil
		}
		return nil, fmt.Errorf("failed to read JSON file: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("failed to parse JSON file: %w", err)
	}
	return m, nil
}

// writeJSONMap marshals m as indented JSON with sorted keys and writes it to path atomically:
// the data goes to a temp file in the same directory which is then renamed
// over path, so a crash mid-write never leaves a truncated file.
func writeJSONMap(path string, m map[string]any) error {
	data, err := json.Marshal(m, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("failed to write JSON file: %w", err)
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to write JSON file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(0644); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to write JSON file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to write JSON file: %w", err)
	}
	return nil
}

// extractRootKeyFromDeps returns the root of a dependency key: the longest
// dependency identifier (see getDependencyIdentifiers) that prefixes key on a
// segment boundary. If none matches it falls back to extractRootKey.
func extractRootKeyFromDeps(key string, deps map[string]bool) string {
	best := ""
	for id, isDep := range deps {
		if isDep && (key == id || strings.HasPrefix(key, id+".")) && len(id) > len(best) {
			best = id
		}
	}
	if best == "" {
		return extractRootKey(key)
	}
	return best
}

// extractRootKey extracts the root package identifier from a full translation key.
// The root key is typically the first 5-6 dot-separated parts, with special handling
// for "pkg" and "sdk" segments which extend the root key by one part.
// Example: "com.github.happy-sdk.happy.sdk.cli.flags.version"
//
//	-> "com.github.happy-sdk.happy.sdk.cli"
func extractRootKey(key string) string {
	parts := strings.Split(key, ".")
	if len(parts) < 5 {
		// Key is too short to have a meaningful root, return as-is
		return key
	}

	// Default root key is first 5 parts
	rootKey := strings.Join(parts[:5], ".")
	// Extend root key if "pkg" or "sdk" is the 5th part (index 4)
	if len(parts) >= 6 && (parts[4] == "pkg" || parts[4] == "sdk") {
		rootKey = strings.Join(parts[:6], ".")
	}

	return rootKey
}

// setNestedValue sets a nested value in a map using a dot-separated key path.
// It creates intermediate nested maps as needed to reach the target key.
// Example: setNestedValue(m, "cmd.help.description", "value")
//
//	creates m["cmd"]["help"]["description"] = "value"
//
// It returns an error, leaving m unmodified, if an intermediate segment is
// already a non-map value (a leaf would be turned into a subtree), or if the
// final segment is already a map (a subtree would be replaced by a leaf).
func setNestedValue(m map[string]any, key string, value string) error {
	parts := strings.Split(key, ".")
	last := len(parts) - 1

	// Validate first so a conflict never leaves m partially modified.
	current := m
	for i, part := range parts {
		existing, ok := current[part]
		if !ok {
			break
		}
		next, isMap := existing.(map[string]any)
		if i == last {
			if isMap {
				return fmt.Errorf("cannot set translation key %q: %q already holds nested keys", key, strings.Join(parts[:i+1], "."))
			}
			break
		}
		if !isMap {
			return fmt.Errorf("cannot set translation key %q: %q is already a translation value, not a group", key, strings.Join(parts[:i+1], "."))
		}
		current = next
	}

	current = m
	for _, part := range parts[:last] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = make(map[string]any)
			current[part] = next
		}
		current = next
	}
	current[parts[last]] = value
	return nil
}
