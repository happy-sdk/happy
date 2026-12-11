// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings_test

import (
	"fmt"

	"github.com/happy-sdk/happy/pkg/settings"
)

type exampleSettings struct {
	Name   settings.String `key:"app.name" default:"demo" desc:"Application name"`
	Token  settings.String `key:"app.token,save" mutation:"mutable" secret:"true" desc:"API token"`
	Retry  settings.Int    `key:"app.retry" default:"3" mutation:"once"`
	Fields settings.Bool
}

func (s *exampleSettings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// Example_structTags shows how struct tags become setting specs.
func Example_structTags() {
	b, err := (&exampleSettings{}).Blueprint()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, key := range []string{"app.name", "app.token", "app.retry"} {
		spec, err := b.GetSpec(key)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(key, spec.Kind, spec.Default, spec.Mutability, spec.Persistent, spec.Secret)
	}
	// Output:
	// app.name string demo immutable false false
	// app.token string  mutable true true
	// app.retry int 3 once false false
}
