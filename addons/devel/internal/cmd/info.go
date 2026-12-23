// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/strings/textfmt"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// Source is the project of the current directory, as the commands need it.
// *state.State implements it.
type Source interface {
	// Project returns the project, or an error wrapping
	// pipeline.ErrOpeningProject.
	Project() (*pipeline.Project, error)
	// DisableUnlessProject returns the reason there is no project to work on.
	DisableUnlessProject() error
}

// Info returns the info command. It is disabled, with the cause in the
// message, when there is no project or it cannot be opened.
func Info(src Source) *command.Command {
	return command.New("info",
		command.Config{
			Description: "Print info about current project",
			Category:    "project",
		}).
		Disable(func(*session.Context) error { return src.DisableUnlessProject() }).
		Do(func(*session.Context, action.Args) error { return doInfo(src, os.Stdout) })
}

func doInfo(src Source, w io.Writer) error {
	prj, err := src.Project()
	if err != nil {
		return err
	}
	out, err := infoTable(prj)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, out)
	return err
}

// infoTable renders the project directory and configuration summary.
func infoTable(prj *pipeline.Project) (string, error) {
	infotbl := textfmt.NewTable(textfmt.TableWithHeader())

	dir := prj.Dir()

	infotbl.AddRow("dir.path", dir.Path)
	infotbl.AddRow("dir.has_config_file", fmt.Sprint(dir.HasConfigFile))
	infotbl.AddRow("dir.config_file", dir.ConfigFile)
	infotbl.AddRow("dir.happy_version", dir.HappyVersion.String())
	infotbl.AddRow("dir.version", dir.Version.String())
	infotbl.AddRow("dir.depends_on_happy", fmt.Sprint(dir.DependsOnHappy))
	infotbl.AddRow("dir.has_git", fmt.Sprint(dir.HasGit))

	cnf := prj.Config()

	infotbl.AddDivider()
	verstr := cnf.Version().String()
	if version.Compare(version.Version(verstr), version.Version(cnf.Get("version").String())) != 0 {
		verstr = fmt.Sprintf("file schema %s, parsed schema %s", verstr, cnf.Get("version").String())
	}
	infotbl.AddRow("CONFIG", fmt.Sprintf("Schema version: %s", verstr))
	infotbl.AddDivider()
	infotbl.AddRow("KEY", "VALUE", "KIND", "IS SET", "DEFAULT", "SOURCE")
	infotbl.AddDivider()
	for _, row := range settingRows("config.", cnf) {
		infotbl.AddRow(row...)
	}

	return infotbl.String(), nil
}

// settingRows renders every setting of the profile as table rows. A list of
// objects gets a row of its own followed by one row per item, keyed by the
// identity of the item; the SOURCE column names the layer a value came from.
func settingRows(prefix string, p *settings.Profile) [][]string {
	var rows [][]string
	for c := range p.All() {
		key := prefix + c.Key()
		schema := c.ItemSchema()
		if c.Kind() != settings.KindList || schema == nil {
			row := configRow(key, c.Value(), c.Kind(), c.IsSet(), c.Default())
			rows = append(rows, append(row, c.Source()))
			continue
		}
		items := c.Items()
		summary := fmt.Sprintf("%d items", len(items))
		if schema.IsScalar() {
			ids := make([]string, len(items))
			for i, it := range items {
				ids[i] = it.ID()
			}
			summary = strings.Join(ids, " ")
		}
		rows = append(rows, []string{key, summary, c.Kind().String(), fmt.Sprint(c.IsSet()), listDefault(c.Default()), c.Source()})
		if schema.IsScalar() {
			continue
		}
		for _, it := range items {
			rows = append(rows, []string{key + "[" + it.ID() + "]", itemFields(it), "object", "", "", it.Source()})
		}
	}
	return rows
}

// itemFields renders the fields of an item as key=value pairs.
func itemFields(it settings.Item) string {
	var parts []string
	for _, f := range it.Tree().Fields() {
		v := f.Value.String()
		if str, ok := f.Value.StringValue(); ok {
			v = str
		}
		parts = append(parts, f.Key+"="+v)
	}
	return strings.Join(parts, " ")
}

// listDefault summarises the default of a list without cutting its JSON.
func listDefault(def vars.Variable) string {
	var t settings.Tree
	if def.String() == "" {
		return "0 items"
	}
	if err := t.UnmarshalJSON([]byte(def.String())); err != nil {
		return "?"
	}
	return fmt.Sprintf("%d items", t.Len())
}

// configRow renders a config entry as table columns using human readable values.
func configRow(key string, value vars.Variable, kind fmt.Stringer, isSet bool, def vars.Variable) []string {
	return []string{key, value.Display(), kind.String(), fmt.Sprint(isSet), truncate(def.Display(), 12)}
}

// truncate shortens s to at most maxLen runes, never splitting a rune.
func truncate(s string, maxLen int) string {
	if maxLen < 0 {
		maxLen = 0
	}
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	r := []rune(s)
	if maxLen <= 3 {
		return string(r[:maxLen])
	}
	return string(r[:maxLen-3]) + "..."
}
