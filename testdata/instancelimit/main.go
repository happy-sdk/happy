// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Command instancelimit is the program TestInstanceMaxImmediateCommands runs.
// It sets app.instance.max=1. The root command is the long-running instance.
// "status" is immediate and "work" is not. Both print one line on stdout.
package main

import (
	"fmt"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

type probeSettings struct {
	Greeting settings.String `key:"greeting" default:"hello"`
}

func (s probeSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type probeAPI struct {
	api.Provider
}

func (*probeAPI) Answer() string { return "api-ok" }

func main() {
	probe := addon.New("probe").
		WithConfig(addon.Config{Slug: "probe"}).
		WithSettings(probeSettings{}).
		ProvideAPI(&probeAPI{})

	app := happy.New(&happy.Settings{
		Name:     "Instance limit",
		Slug:     "instancelimit",
		Instance: happy.InstanceSettings{Max: 1},
	})
	app.WithAddon(probe)
	app.WithCommands(
		command.New("status", command.Config{Immediate: true}).
			Do(func(sess *session.Context, args action.Args) error {
				p, err := happy.API[*probeAPI](sess)
				if err != nil {
					return err
				}
				fmt.Printf("status name=%s greeting=%s api=%s\n",
					sess.Get("app.name"), sess.Settings().Get("probe.greeting"), p.Answer())
				return nil
			}),
		command.New("work", command.Config{}).
			Do(func(sess *session.Context, args action.Args) error {
				fmt.Println("work done")
				return nil
			}),
	)
	app.Do(func(sess *session.Context, args action.Args) error {
		println("ready")
		<-sess.Done()
		return nil
	})
	app.Run()
}
