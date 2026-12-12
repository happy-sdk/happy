// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"math"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestBufferSizeOutOfRangeFallsBack(t *testing.T) {
	for _, size := range []int{-5, 0, math.MinInt, math.MaxInt} {
		c := DefaultConfig()
		c.Adapter.BufferSize = size
		buf := NewBuffer()
		logger := New(c, NewBufferedTextAdapter(buf, nil))
		logger.Info("hello")
		if !testutils.NoError(t, logger.Flush()) {
			return
		}
		testutils.Assert(t, strings.Contains(buf.String(), "hello"), "size %d: record not written", size)
		_ = logger.Dispose()

		q := NewQueueLogger(size)
		q.Info("x")
		_ = q.Dispose()
	}
}

func TestNormalizeBufferSize(t *testing.T) {
	testutils.Equal(t, DefaultAdapterBufferSize, normalizeBufferSize(-5))
	testutils.Equal(t, DefaultAdapterBufferSize, normalizeBufferSize(0))
	testutils.Equal(t, 1024, normalizeBufferSize(1000))
	testutils.Equal(t, maxAdapterBufferSize, normalizeBufferSize(math.MaxInt))
}
