// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package vars_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func TestMapToBytesNotClobbered(t *testing.T) {
	m1 := vars.NewMap()
	testutils.NoError(t, m1.Store("aaa", "1111"))
	m2 := vars.NewMap()
	testutils.NoError(t, m2.Store("bbb", "2222"))

	b1 := m1.ToBytes()
	b2 := m2.ToBytes()
	testutils.Equal(t, "aaa=1111\n", string(b1))
	testutils.Equal(t, "bbb=2222\n", string(b2))
}

func TestReadOnlyMapToBytesNotClobbered(t *testing.T) {
	m1 := vars.NewMap()
	testutils.NoError(t, m1.Store("aaa", "1111"))
	m2 := vars.NewMap()
	testutils.NoError(t, m2.Store("bbb", "2222"))
	r1, err := vars.ReadOnlyMapFrom(m1)
	if !testutils.NoError(t, err) {
		return
	}
	r2, err := vars.ReadOnlyMapFrom(m2)
	if !testutils.NoError(t, err) {
		return
	}

	b1 := r1.ToBytes()
	b2 := r2.ToBytes()
	testutils.Equal(t, "aaa=1111\n", string(b1))
	testutils.Equal(t, "bbb=2222\n", string(b2))
}

func TestMapToBytesConcurrent(t *testing.T) {
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]string, workers)
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := vars.NewMap()
			val := fmt.Sprintf("v%d", i)
			if err := m.Store("key", val); err != nil {
				errs[i] = err.Error()
				return
			}
			want := "key=" + val + "\n"
			var got [][]byte
			for range 200 {
				got = append(got, m.ToBytes())
			}
			for _, b := range got {
				if string(b) != want {
					errs[i] = fmt.Sprintf("want %q, got %q", want, b)
					return
				}
			}
		}()
	}
	wg.Wait()
	for _, e := range errs {
		testutils.Equal(t, "", e)
	}
}
