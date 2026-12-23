// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"fmt"
	"log"
	"os"

	"github.com/happy-sdk/happy/pkg/settings"
)

// Team is the "team" section of the marker of an example binary.
type Team struct {
	Name    settings.String `key:"name" default:"acme" mutation:"mutable"`
	Channel settings.String `key:"channel" default:"general" mutation:"mutable"`
}

func (*Team) Key() string                               { return "team" }
func (t *Team) Blueprint() (*settings.Blueprint, error) { return settings.New(t) }

func newFormat() Format {
	reg, err := NewRegistry(Reserved(CoreKeys()), &Team{})
	if err != nil {
		log.Fatal(err)
	}
	return Format{Marker: ".acme-workspace.yaml", Registry: reg}
}

func ExampleFormat_Create() {
	root, err := os.MkdirTemp("", "ws")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(root) }()

	cnf := Default()
	cnf.Org.Name = "acme"
	cnf.Layout.Scratch = "" // no scratch directory
	ws, err := newFormat().Create(root, cnf)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ws.MarkerName())

	data, err := os.ReadFile(ws.MarkerPath())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(data))
	// Output:
	// .acme-workspace.yaml
	// version: "1"
	// org:
	//   name: acme
	// layout:
	//   repos: src
	// team:
	//   name: acme
	//   channel: general
}

func ExampleFormat_Load() {
	root, err := os.MkdirTemp("", "ws")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(root) }()

	f := newFormat()
	if _, err := f.Create(root, Default()); err != nil {
		log.Fatal(err)
	}
	ws, err := f.Load(root)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(ws.Config.Layout.Repos)

	// A format with another marker name does not see the workspace.
	_, err = Format{}.Load(root)
	fmt.Println(err != nil)
	// Output:
	// src
	// true
}

func ExampleSectionOf() {
	root, err := os.MkdirTemp("", "ws")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(root) }()

	f := newFormat()
	ws, err := f.Create(root, Default())
	if err != nil {
		log.Fatal(err)
	}

	team, err := SectionOf(ws, &Team{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(team.Name, team.Channel)

	// Change a value and write the file back; the rest of it stays.
	team.Channel = "dev"
	if err := SetSectionOf(ws, team); err != nil {
		log.Fatal(err)
	}
	if err := ws.Save(); err != nil {
		log.Fatal(err)
	}
	ws, err = f.Load(root)
	if err != nil {
		log.Fatal(err)
	}
	team, err = SectionOf(ws, &Team{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(team.Name, team.Channel)
	// Output:
	// acme general
	// acme dev
}

func ExampleNewRegistry() {
	// An extension cannot take a key of the file itself.
	_, err := NewRegistry(Reserved(CoreKeys()), &clash{})
	fmt.Println(err != nil)
	// Output: true
}

type clash struct{}

func (*clash) Key() string                               { return "layout" }
func (c *clash) Blueprint() (*settings.Blueprint, error) { return settings.New(c) }
