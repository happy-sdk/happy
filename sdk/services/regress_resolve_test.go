// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/services"
)

func TestResolveAddress(t *testing.T) {
	h := newHarness(t)
	got, err := services.ResolveAddress(h.sess, "db")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "happy://test.local/svc/service/db", got)

	_, err = services.ResolveAddress(h.sess, "happy://other.host/svc/service/db")
	testutils.Error(t, err)
}
