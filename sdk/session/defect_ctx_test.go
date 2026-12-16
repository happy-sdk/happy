// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package session

import (
	"errors"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestInitWithoutSharedContextCanBeDestroyed(t *testing.T) {
	cfg, _, _ := newConfig(t)
	cfg.Context, cfg.CancelFunc = nil, nil
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	notPanics(t, func() { sess.Destroy(nil) })
	testutils.Assert(t, errors.Is(sess.Err(), ErrExitSuccess), "err: %v", sess.Err())
}
