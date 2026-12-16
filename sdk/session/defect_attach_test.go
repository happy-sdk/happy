// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package session

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/services/service"
)

func TestAttachServiceInfoErrors(t *testing.T) {
	sess, buf, cleanup, err := CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	testutils.Error(t, AttachServiceInfo(sess, nil))
	testutils.Error(t, AttachServiceInfo(sess, service.NewInfo("x", "", nil, 0)), "invalid info")

	info := mustInfo(t, "happy://localhost/inst/service/svc")
	testutils.NoError(t, AttachServiceInfo(sess, info))
	err = AttachServiceInfo(sess, info)
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "already attached")
	}
	_ = buf
}
