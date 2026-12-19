// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/strings/textfmt"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

const i18np = "com.github.happy-sdk.happy.sdk.cli.cmd.config"

type CommandConfig struct {
	Name                 string
	Category             string
	Description          string
	Info                 string
	HideDefaultUsage     bool
	WithoutLsCommand     bool
	WithoutGetCommand    bool
	WithoutSetCommand    bool
	WithoutAddCommand    bool
	WithoutRemoveCommand bool
	WithoutOptsCommand   bool
	WithoutResetCommand  bool
	// Hide keys from listing. Hidden keys can still be interacted with other commands.
	HideKeys []string
	// Disable keys from any interactions, also hides the key from listing.
	DisableKeys []string
	// Secrets these values will be redacted in output
	// Config cmd get also will retrun redacted
	Secrets []string
	// SecretsPassword is the password used to display redacted secret value with config get
	SecretsPassword string
}

func DefaultCommandConfig() CommandConfig {
	return CommandConfig{
		Name:                 "config",
		Category:             i18np + ".category",
		Description:          i18np + ".description",
		Info:                 i18np + ".info",
		HideDefaultUsage:     false,
		WithoutLsCommand:     false,
		WithoutGetCommand:    false,
		WithoutSetCommand:    false,
		WithoutAddCommand:    false,
		WithoutRemoveCommand: false,
		WithoutResetCommand:  false,
	}
}

func Command(cnf CommandConfig) *command.Command {

	cmd := command.New(cnf.Name,
		command.Config{
			Category:         settings.String(cnf.Category),
			Description:      settings.String(cnf.Description),
			Immediate:        true,
			SkipSharedBefore: true,
		})

	// Translate info on-the-fly when displaying, so store i18n key
	cmd.AddInfo(cnf.Info)

	var subcmds []*command.Command
	if !cnf.WithoutLsCommand {
		subcmds = append(subcmds, configLs(cnf.HideKeys, cnf.DisableKeys, cnf.Secrets))
	}
	if !cnf.WithoutGetCommand {
		subcmds = append(subcmds, configGet(cnf.DisableKeys, cnf.Secrets, cnf.SecretsPassword))
	}
	if !cnf.WithoutSetCommand {
		subcmds = append(subcmds, configSet(cnf.DisableKeys))
	}
	if !cnf.WithoutAddCommand {
		subcmds = append(subcmds, configAdd(cnf.DisableKeys))
	}
	if !cnf.WithoutRemoveCommand {
		subcmds = append(subcmds, configRemove(cnf.DisableKeys))
	}
	if !cnf.WithoutResetCommand {
		subcmds = append(subcmds, configReset())
	}

	cmd.WithSubCommands(subcmds...)

	return cmd
}

func configLs(hiddenKeys, disabledKeys, secrets []string) *command.Command {
	cmd := command.New("ls",
		command.Config{
			Description: settings.String(i18np + ".ls.description"),
			Usage:       i18np + ".ls.usage_flags",
		})

	cmd.AddUsage(i18np + ".ls.usage")

	cmd.WithFlags(
		varflag.BoolFunc("all", false, i18np+".ls.flag_all", "a"),
		varflag.BoolFunc("describe", false, i18np+".ls.flag_describe", "d"),
		varflag.StringFunc("prefix", "", i18np+".ls.flag_prefix", "p"),
	)

	cmd.Do(func(sess *session.Context, args action.Args) error {
		type appConfigRow struct {
			Key,
			Value,
			Default,
			Desc,
			Kind,
			Mutability,
			IsSet string
			// Fields are the descriptions of the item fields of a list.
			Fields [][2]string
		}
		var (
			appConfig      []appConfigRow
			profileConfig  []appConfigRow
			onlyWithPrefix = args.Flag("prefix").Present()
			withPrefix     = args.Flag("prefix").String()
		)

		describeFlagTrue := args.Flag("describe").Var().Bool()
		for s := range sess.Settings().All() {
			if (slices.Contains(disabledKeys, s.Key())) ||
				(!describeFlagTrue && slices.Contains(hiddenKeys, s.Key()) ||
					onlyWithPrefix && !strings.HasPrefix(s.Key(), withPrefix)) {
				continue
			}

			var (
				defval string
				value  = s.Display() // Use Display() to get translated value
			)
			if s.Kind() == settings.KindList {
				value = listSummary(s)
			} else if s.Default().String() != s.Value().String() {
				defval = s.Default().Display() // Use Display() for default too
			}
			if slices.Contains(secrets, s.Key()) || s.IsSecret() {
				defval = ""
				value = i18n.T(i18np + ".get.redacted")
			}

			row := appConfigRow{
				Key:        s.Key(),
				Value:      value,
				Default:    defval,
				Desc:       sess.Describe(s.Key()),
				Kind:       s.Kind().String(),
				IsSet:      fmt.Sprint(s.IsSet()),
				Mutability: s.Mutability().String(),
			}
			if s.Kind() == settings.KindList {
				row.Fields = describeRows(s.Key()+"[].", s.ItemSchema())
			}

			if s.Persistent() {
				profileConfig = append(profileConfig, row)
				continue
			}
			appConfig = append(appConfig, row)
		}

		sess.Opts().Range(func(opt options.Option) bool {
			if slices.Contains(hiddenKeys, opt.Key()) ||
				slices.Contains(disabledKeys, opt.Key()) ||
				(onlyWithPrefix && !strings.HasPrefix(opt.Key(), withPrefix)) {
				return true
			}

			value := opt.Value().String()
			if slices.Contains(secrets, opt.Key()) {
				value = "<redacted>"
			}
			row := appConfigRow{
				Key:   opt.Key(),
				Kind:  opt.Default().Kind().String(),
				Value: value,
				Desc:  opt.Description(),
			}
			appConfig = append(appConfig, row)
			return true
		})

		sort.Slice(appConfig, func(i, j int) bool {
			return appConfig[i].Key < appConfig[j].Key
		})

		// Descriptions
		if describeFlagTrue {
			desctable := textfmt.NewTable(
				textfmt.TableTitle(i18n.T(i18np+".ls.table_settings_descriptions")),
				textfmt.TableWithHeader(),
			)
			desctable.AddRow(
				i18n.T(i18np+".ls.header_key"),
				i18n.T(i18np+".ls.header_description"),
			)

			descbatch := textfmt.NewTableBatchOp()
			for _, c := range profileConfig {
				descbatch.AddRow(c.Key, c.Desc)
				for _, f := range c.Fields {
					descbatch.AddRow(f[0], f[1])
				}
			}
			if args.Flag("all").Var().Bool() {
				for _, c := range appConfig {
					descbatch.AddRow(c.Key, c.Desc)
				}
			}
			desctable.Batch(descbatch)

			fmt.Println(desctable.String())
			return nil
		}

		appNameSetting := sess.Settings().Get("app.name")
		appName := appNameSetting.Display()
		configTable := textfmt.NewTable(
			textfmt.TableTitle(i18n.T(i18np+".ls.table_configuration_of", "app_name", appName)),
		)
		// Profile settings

		profileTable := textfmt.NewTable(
			textfmt.TableTitle(i18n.T(i18np+".ls.table_settings_for_profile", "profile", sess.Settings().Name())),
			textfmt.TableWithHeader(),
		)
		profileTable.AddRow(
			i18n.T(i18np+".ls.header_key"),
			i18n.T(i18np+".ls.header_kind"),
			i18n.T(i18np+".ls.header_is_set"),
			i18n.T(i18np+".ls.header_mutability"),
			i18n.T(i18np+".ls.header_value"),
			i18n.T(i18np+".ls.header_default"),
		)
		profileBatch := textfmt.NewTableBatchOp()
		for _, c := range profileConfig {
			if c.Kind == "slice" && c.Value != "" {
				setting := sess.Settings().Get(c.Key)
				for _, v := range setting.Value().Fields() {
					profileBatch.AddRow(c.Key+"[]", c.Kind+"(string)", c.IsSet, c.Mutability, v, c.Default)
				}
				continue
			}
			profileBatch.AddRow(c.Key, c.Kind, c.IsSet, c.Mutability, c.Value, c.Default)
		}
		profileTable.Batch(profileBatch)

		// App settings
		if !args.Flag("all").Var().Bool() {
			configTable.Append(profileTable)
			fmt.Println(configTable.String())
			return nil
		}

		appTable := textfmt.NewTable(
			textfmt.TableTitle(i18n.T(i18np+".ls.table_application_config")),
			textfmt.TableWithHeader(),
		)
		appTable.AddRow(
			i18n.T(i18np+".ls.header_key"),
			i18n.T(i18np+".ls.header_kind"),
			i18n.T(i18np+".ls.header_value"),
		)
		appBatch := textfmt.NewTableBatchOp()
		for _, c := range appConfig {
			appBatch.AddRow(c.Key, c.Kind, c.Value)
		}
		appTable.Batch(appBatch)

		configTable.Append(appTable)
		configTable.Append(profileTable)

		fmt.Println(configTable.String())

		return nil
	})

	return cmd
}

func configSet(disabledKeys []string) *command.Command {
	cmd := command.New("set",
		command.Config{
			Description: settings.String(i18np + ".set.description"),
			MinArgs:     2,
		})

	cmd.AddUsage(i18np + ".set.usage")

	cmd.Do(func(sess *session.Context, args action.Args) error {
		arg := args.Arg(0).String()
		if strings.Contains(arg, "[") {
			return setItemField(sess, disabledKeys, arg, args.Arg(1).String())
		}
		key := arg
		if slices.Contains(disabledKeys, key) || !sess.Settings().Has(key) {
			return errors.New(i18n.T(i18np+".set.error_not_exists", "key", key))
		}
		value := args.Arg(1).String()

		if err := sess.Settings().ValidatePreference(key, value); err != nil {
			return err
		}

		if sess.Settings().Get(key).Kind() == settings.KindList {
			// a list is kept as its value tree, with the item defaults applied
			if err := sess.Settings().Set(key, value); err != nil {
				return err
			}
			prefs := sess.Settings().Preferences()
			if err := prefs.SetValue(key, sess.Settings().Get(key).Tree()); err != nil {
				return err
			}
			return savePreferences(sess, prefs)
		}

		prefs := sess.Settings().Preferences()
		prefs.Set(key, value)

		return savePreferences(sess, prefs)
	})

	return cmd
}

// setItemField sets one field of the list item addressed by arg
// (key[id].field). The item must exist; adding items is done by add.
func setItemField(sess *session.Context, disabledKeys []string, arg, value string) error {
	sel, err := parseSelector(arg)
	if err != nil {
		return err
	}
	key := sel.Key
	if slices.Contains(disabledKeys, key) || !sess.Settings().Has(key) {
		return errors.New(i18n.T(i18np+".set.error_not_exists", "key", key))
	}
	setting := sess.Settings().Get(key)
	if setting.Kind() != settings.KindList {
		return fmt.Errorf("unknown selector %q: key %q is not a list", sel, key)
	}
	if sel.Field == "" {
		return fmt.Errorf("unknown selector %q: item %q of list %q needs a field to set (key[id].field)", sel, sel.ID, key)
	}
	if _, ok := setting.Item(sel.ID); !ok {
		return fmt.Errorf("unknown selector %q: list %q has no item %q (use add to add an item)", sel, key, sel.ID)
	}
	if err := sess.Settings().SetItemField(key, sel.ID, sel.Field, value); err != nil {
		return err
	}
	return savePreferences(sess, sess.Settings().Preferences())
}

func configAdd(disabledKeys []string) *command.Command {
	cmd := command.New("add",
		command.Config{
			Description: settings.String(i18np + ".add.description"),
			MinArgs:     2,
			MaxArgs:     64, // key and the field=value pairs of an item
		})

	cmd.AddUsage(i18np + ".add.usage")

	cmd.Do(func(sess *session.Context, args action.Args) error {
		key := args.Arg(0).String()
		if slices.Contains(disabledKeys, key) || !sess.Settings().Has(key) {
			return errors.New(i18n.T(i18np+".add.error_not_exists", "key", key))
		}
		if sess.Settings().Get(key).Kind() == settings.KindList {
			return addListItem(sess, key, args)
		}
		if args.Argn() > 2 {
			return fmt.Errorf("add %q: want one value, got %d", key, args.Argn()-1)
		}
		value := args.Arg(1).String()

		if err := sess.Settings().ValidatePreference(key, value); err != nil {
			return err
		}

		curr := sess.Settings().Get(key)
		if curr.Kind() != settings.KindStringSlice {
			return errors.New(i18n.T(i18np+".add.error_not_slice", "key", key))
		}
		values := curr.Value().Fields()
		if slices.Contains(values, value) {
			return errors.New(i18n.T(i18np+".add.error_already_exists", "key", key, "value", value))
		}
		values = append(values, value)

		prefs := sess.Settings().Preferences()
		prefs.Set(key, strings.Join(values, "\x1f"))

		return savePreferences(sess, prefs)
	})

	return cmd
}

// addListItem adds an item to the list setting key. Arguments after the key
// are field=value pairs for a list of objects, or one bare id (the item takes
// every default); a list of plain values takes the value itself.
func addListItem(sess *session.Context, key string, args action.Args) error {
	setting := sess.Settings().Get(key)
	rest := args.Args()[1:]
	var item any
	if setting.ItemSchema().IsScalar() {
		if len(rest) != 1 {
			return fmt.Errorf("add %q: want one value, got %d", key, len(rest))
		}
		value := rest[0].String()
		if _, ok := setting.Item(value); ok {
			return fmt.Errorf("key %q: value %q already exists", key, value)
		}
		item = value
	} else if len(rest) == 1 && !strings.Contains(rest[0].String(), "=") {
		id := rest[0].String()
		if _, ok := setting.Item(id); ok {
			return fmt.Errorf("key %q: item %q already exists", key, id)
		}
		item = id
	} else {
		fields := make(map[string]any, len(rest))
		for _, a := range rest {
			f, v, ok := strings.Cut(a.String(), "=")
			if !ok || f == "" {
				return fmt.Errorf("add %q: argument %q is not field=value", key, a.String())
			}
			if _, dup := fields[f]; dup {
				return fmt.Errorf("add %q: field %q given twice", key, f)
			}
			fields[f] = v
		}
		if idf, ok := setting.ItemSchema().IDField(); ok {
			if id, ok := fields[idf.Key].(string); ok {
				if _, exists := setting.Item(id); exists {
					return fmt.Errorf("key %q: item %q already exists", key, id)
				}
			}
		}
		item = fields
	}
	if err := sess.Settings().AddItem(key, item); err != nil {
		return err
	}
	return savePreferences(sess, sess.Settings().Preferences())
}

// removeListItem removes the item key[id] (or, for a list of plain values,
// the value given as second argument).
func removeListItem(sess *session.Context, sel selector, args action.Args) error {
	setting := sess.Settings().Get(sel.Key)
	id := sel.ID
	switch {
	case sel.Field != "":
		return fmt.Errorf("remove %q: only a whole item can be removed", sel)
	case setting.ItemSchema().IsScalar() && !sel.HasID && args.Argn() == 2:
		id = args.Arg(1).String()
	case !sel.HasID:
		return fmt.Errorf("remove %q: name the item as key[id]", sel.Key)
	}
	if err := sess.Settings().RemoveItem(sel.Key, id); err != nil {
		return err
	}
	return savePreferences(sess, sess.Settings().Preferences())
}

func configRemove(disabledKeys []string) *command.Command {
	cmd := command.New("remove",
		command.Config{
			Description: settings.String(i18np + ".remove.description"),
			MinArgs:     1,
			MaxArgs:     2,
		})

	cmd.AddUsage(i18np + ".remove.usage")

	cmd.Do(func(sess *session.Context, args action.Args) error {
		arg := args.Arg(0).String()
		sel := selector{Key: arg}
		if strings.Contains(arg, "[") {
			var err error
			if sel, err = parseSelector(arg); err != nil {
				return err
			}
		}
		key := sel.Key
		if slices.Contains(disabledKeys, key) || !sess.Settings().Has(key) {
			return errors.New(i18n.T(i18np+".remove.error_not_exists", "key", key))
		}
		if sess.Settings().Get(key).Kind() == settings.KindList {
			return removeListItem(sess, sel, args)
		}
		if args.Argn() < 2 {
			return fmt.Errorf("remove %q: missing the value to remove", key)
		}
		value := args.Arg(1).String()

		curr := sess.Settings().Get(key)
		if curr.Kind() != settings.KindStringSlice {
			return errors.New(i18n.T(i18np+".remove.error_not_slice", "key", key))
		}
		oldValues := curr.Value().Fields()
		if !slices.Contains(oldValues, value) {
			return errors.New(i18n.T(i18np+".remove.error_value_not_exists", "key", key, "value", value))
		}
		values := slices.DeleteFunc(oldValues, func(v string) bool {
			return v == value
		})

		prefs := sess.Settings().Preferences()
		prefs.Set(key, strings.Join(values, "\x1f"))

		return savePreferences(sess, prefs)
	})

	return cmd
}

func configGet(disabledKeys, secrets []string, secretsPassword string) *command.Command {
	cmd := command.New("get",
		command.Config{
			Description: settings.String(i18np + ".get.description"),
			MinArgs:     1,
		})

	cmd.AddUsage(i18np + ".get.usage")

	cmd.WithFlags(
		cli.NewBoolFlag("secret", false, i18np+".get.flag_secret"),
	)
	cmd.Do(func(sess *session.Context, args action.Args) error {
		arg := args.Arg(0).String()
		sel := selector{Key: arg}
		if strings.Contains(arg, "[") {
			var err error
			if sel, err = parseSelector(arg); err != nil {
				return err
			}
		}
		key := sel.Key
		if slices.Contains(disabledKeys, key) || !sess.Has(key) {
			return errors.New(i18n.T(i18np+".get.error_not_exists", "key", key))
		}
		// Determine if the key should be treated as secret either via explicit Secrets list
		// or via the settings schema using the secret:\"true\" struct tag.
		settingIsSecret := false
		if sess.Settings().Has(key) {
			setting := sess.Settings().Get(key)
			settingIsSecret = setting.IsSecret()
		}
		isSecret := slices.Contains(secrets, key) || settingIsSecret

		if sel.HasID && (!sess.Settings().Has(key) || sess.Settings().Get(key).Kind() != settings.KindList) {
			return fmt.Errorf("unknown selector %q: key %q is not a list", sel, key)
		}
		if sess.Settings().Has(key) && sess.Settings().Get(key).Kind() == settings.KindList {
			return getStructured(sess, args, sel, isSecret, secretsPassword)
		}

		if !isSecret {
			// Use Display() to get translated value if i18n is enabled
			if sess.Settings().Has(key) {
				setting := sess.Settings().Get(key)
				fmt.Println(setting.Display())
			} else {
				fmt.Println(sess.Get(key).String())
			}
			return nil
		}
		canshow, err := canShowSecret(args, secretsPassword)
		if err != nil {
			return err
		}
		if !canshow {
			fmt.Println(i18n.T(i18np + ".get.redacted"))
			return nil
		}
		if sess.Settings().Has(key) {
			setting := sess.Settings().Get(key)
			fmt.Println(setting.Display())
		} else {
			fmt.Println(sess.Get(key).String())
		}
		return nil
	})

	return cmd
}

// canShowSecret reports whether --secret was given and, when the command has
// a password, the right one was entered.
func canShowSecret(args action.Args, secretsPassword string) (bool, error) {
	if !args.Flag("secret").Present() {
		return false, nil
	}
	if secretsPassword == "" {
		return true, nil
	}
	if str := cli.AskForSecret(i18n.T(i18np + ".get.prompt_secrets_password")); str != secretsPassword {
		return false, errors.New(i18n.T(i18np + ".get.error_invalid_password"))
	}
	return true, nil
}

// getStructured prints a list setting, one of its items, or one field of an
// item. A secret list or item field is masked unless --secret is given (and
// the password is right, when the command has one).
func getStructured(sess *session.Context, args action.Args, sel selector, isSecret bool, secretsPassword string) error {
	setting := sess.Settings().Get(sel.Key)
	r := newRenderer(false)
	out, err := r.selected(setting, sel)
	if err != nil {
		return err
	}
	if isSecret || r.touched {
		canshow, err := canShowSecret(args, secretsPassword)
		if err != nil {
			return err
		}
		if !canshow {
			if isSecret {
				out = r.mask
			}
			fmt.Println(out)
			return nil
		}
		r = newRenderer(true)
		if out, err = r.selected(setting, sel); err != nil {
			return err
		}
	}
	fmt.Println(out)
	return nil
}

func configReset() *command.Command {
	cmd := command.New("reset",
		command.Config{
			Description: settings.String(i18np + ".reset.description"),
			MinArgs:     1,
		})

	cmd.AddUsage(i18np + ".reset.usage")

	cmd.WithFlags(varflag.BoolFunc("all", false, i18np+".reset.flag_all", "a"))

	cmd.Do(func(sess *session.Context, args action.Args) error {
		if args.Flag("all").Present() {
			// Create empty preferences with correct version
			prefs := sess.Settings().Preferences()
			// Clear all data but keep version
			emptyPrefs := settings.NewPreferences(prefs.SchemaVersion())
			return savePreferences(sess, emptyPrefs)
		}

		key := args.Arg(0).String()
		if strings.Contains(key, "[") {
			return resetItemField(sess, key)
		}
		if !sess.Settings().Has(key) {
			return errors.New(i18n.T(i18np+".reset.error_not_exists", "key", key))
		}

		// Get current preferences and remove the key
		prefs := sess.Settings().Preferences()
		// Create new preferences with same version but without the reset key
		newPrefs := settings.NewPreferences(prefs.SchemaVersion())
		for setting := range sess.Settings().All() {
			if setting.Persistent() && setting.IsSet() {
				if setting.Key() == key {
					continue
				}
				if setting.Kind() == settings.KindList {
					// a list is kept as its value tree, not as its JSON text
					if err := newPrefs.SetValue(setting.Key(), setting.Tree()); err != nil {
						return err
					}
					continue
				}
				newPrefs.Set(setting.Key(), setting.Value().String())
			}
		}

		return savePreferences(sess, newPrefs)
	})

	return cmd
}

// resetItemField returns one field of the list item addressed by arg
// (key[id].field) to its schema default. A whole item is not reset: it is
// removed with remove.
func resetItemField(sess *session.Context, arg string) error {
	sel, err := parseSelector(arg)
	if err != nil {
		return err
	}
	key := sel.Key
	if !sess.Settings().Has(key) {
		return errors.New(i18n.T(i18np+".reset.error_not_exists", "key", key))
	}
	setting := sess.Settings().Get(key)
	if setting.Kind() != settings.KindList {
		return fmt.Errorf("unknown selector %q: key %q is not a list", sel, key)
	}
	if _, ok := setting.Item(sel.ID); !ok {
		return fmt.Errorf("unknown selector %q: list %q has no item %q", sel, key, sel.ID)
	}
	if sel.Field == "" {
		return fmt.Errorf("can not reset %q: an item has no default, use remove to remove it or key[id].field to reset a field", sel)
	}
	is := setting.ItemSchema()
	if is == nil || is.IsScalar() {
		return fmt.Errorf("unknown selector %q: items of list %q are plain values and have no fields", sel, key)
	}
	var field settings.ItemField
	fields := is.Fields()
	parts := strings.Split(sel.Field, ".")
	for n, part := range parts {
		f, ok := findField(fields, part)
		if !ok {
			return fmt.Errorf("unknown selector %q: item %q of list %q has no field %q (fields: %s)", sel, sel.ID, key, strings.Join(parts[:n+1], "."), fieldKeys(fields))
		}
		field = f
		if n < len(parts)-1 {
			if f.Item == nil || f.Kind != settings.KindObject {
				return fmt.Errorf("unknown selector %q: field %q of item %q of list %q is not an object", sel, strings.Join(parts[:n+1], "."), sel.ID, key)
			}
			fields = f.Item.Fields()
		}
		if f.ID {
			return fmt.Errorf("can not reset %q: the id of an item can not be changed", sel)
		}
		if f.Mutability != settings.SettingMutable {
			return fmt.Errorf("can not reset %q: the field is not mutable", sel)
		}
	}
	if field.Kind == settings.KindList || field.Kind == settings.KindObject {
		return fmt.Errorf("can not reset %q: reset its fields one by one", sel)
	}
	if err := sess.Settings().SetItemField(key, sel.ID, sel.Field, field.Default); err != nil {
		return err
	}
	return savePreferences(sess, sess.Settings().Preferences())
}

func savePreferences(sess *session.Context, prefs *settings.Preferences) error {
	profileFilePath := filepath.Join(sess.Get("app.fs.path.profile.config").String(), "profile.preferences")

	// Use GobEncode() method directly to ensure proper encoding
	prefData, err := prefs.GobEncode()
	if err != nil {
		return fmt.Errorf("failed to encode preferences: %w", err)
	}

	// Ensure directory exists
	dir := filepath.Dir(profileFilePath)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("failed to create preferences directory: %w", err)
	}

	sess.Log().Log(sess.Context(), logging.LevelHappy.Level(),
		"profile.save",
		slog.String("profile", sess.Get("app.profile.name").String()),
		slog.String("file", profileFilePath),
		slog.Int("data_size", len(prefData)),
	)

	// Write file atomically: write to temp file, then rename
	tempFile := profileFilePath + ".tmp"
	if err := os.WriteFile(tempFile, prefData, 0600); err != nil {
		return fmt.Errorf("failed to write preferences file: %w", err)
	}

	// Atomic rename
	if err := os.Rename(tempFile, profileFilePath); err != nil {
		_ = os.Remove(tempFile) // Clean up temp file on error
		return fmt.Errorf("failed to rename preferences file: %w", err)
	}

	sess.Log().Log(sess.Context(), logging.LevelHappy.Level(),
		"saved profile",
		slog.String("profile", sess.Get("app.profile.name").String()),
		slog.String("file", profileFilePath),
	)
	return nil
}
