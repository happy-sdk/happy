// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"expvar"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestBufferedAdapterDroppedCount(t *testing.T) {
	for name, counter := range map[string]*expvar.Int{"expvar": new(expvar.Int), "nil expvar": nil} {
		t.Run(name, func(t *testing.T) {
			b := NewBufferedAdapter[Adapter](&DefaultAdapter{}, AdapterConfig{BufferSize: 2, Policy: AdapterPolicyDrop}, counter)
			// worker is not started, so the buffer cannot drain
			for i := 0; i < 2; i++ {
				if !testutils.NoError(t, b.tryToBuffer(Record{})) {
					return
				}
			}
			testutils.Equal(t, int64(0), b.Dropped())
			testutils.ErrorIs(t, b.tryToBuffer(Record{}), ErrAdapterBufferFull)
			testutils.Equal(t, int64(1), b.Dropped())
			if counter != nil {
				testutils.Equal(t, int64(1), counter.Value())
			}
		})
	}
}

// A drop is reported to the caller and counted; it must not poison the adapter
// so that records are accepted again once the buffer has drained.
func TestBufferedAdapterRecoversAfterDrop(t *testing.T) {
	b := NewBufferedAdapter[Adapter](&DefaultAdapter{}, AdapterConfig{BufferSize: 2, Policy: AdapterPolicyDrop}, nil)
	// keep the worker from starting so the buffer only drains when we say so
	b.workerStart.Do(func() {})

	for range 2 {
		if !testutils.NoError(t, b.RecordHandle(Record{})) {
			return
		}
	}
	testutils.ErrorIs(t, b.RecordHandle(Record{}), ErrAdapterBufferFull)
	testutils.NoError(t, b.Err(), "a drop must not set a sticky error")

	b.records.TakeBatch(2) // drain
	testutils.NoError(t, b.RecordHandle(Record{}), "record after drain must be accepted")
	testutils.Equal(t, int64(1), b.Dropped())
}
