// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package migration_test

import (
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/migration"
)

func TestNewManager(t *testing.T) {
	m := migration.NewManager()
	if !testutils.NotNil(t, m, "NewManager must return a manager") {
		return
	}
	testutils.Equal(t, migration.Manager{}, *m, "a new manager has no state")
}

func TestNewManagerConcurrent(t *testing.T) {
	const n = 32
	managers := make([]*migration.Manager, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			managers[i] = migration.NewManager()
		}()
	}
	wg.Wait()
	for _, m := range managers {
		if !testutils.NotNil(t, m, "NewManager must never return nil") {
			return
		}
	}
}
