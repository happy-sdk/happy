// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"fmt"
	"github.com/happy-sdk/happy/addons/devel/project"
	"io"
	"os"
	"unicode/utf8"

	"github.com/happy-sdk/happy/pkg/strings/textfmt"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

func (s *state) cmdProjectInfo() *command.Command {
	return command.New("info",
		command.Config{
			Description: "Print info about current project",
			Category:    "project",
		}).
		Disable(s.disableInfo).
		Do(s.runInfo)
}

func (s *state) disableInfo(sess *session.Context) error {
	return s.disableUnlessProject()
}

func (s *state) runInfo(sess *session.Context, args action.Args) error {
	return s.doInfo(os.Stdout)
}

func (s *state) doInfo(w io.Writer) error {
	prj, err := s.Project()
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
func infoTable(prj *project.Project) (string, error) {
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
	infotbl.AddRow("KEY", "VALUE", "KIND", "IS SET", "DEFAULT")
	infotbl.AddDivider()
	for c := range cnf.All() {
		infotbl.AddRow(configRow(fmt.Sprintf("config.%s", c.Key()), c.Value(), c.Kind(), c.IsSet(), c.Default())...)
	}

	return infotbl.String(), nil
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
