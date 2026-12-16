// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package app_test

import (
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/branding"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestConcurrentConfigurationAllMethods(t *testing.T) {
	m, tr := newApp(t, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.WithBrand(&branding.Builder{})
			m.WithOptions(options.NewOption("a", "b"))
			m.WithFlags(varflag.BoolFunc("f", false, ""))
			m.SetOptions(*options.NewArg("a", "b"))
		}()
	}
	wg.Wait()
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.Run()
	testutils.Equal(t, 0, tr.exitCode())
}
