// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

//go:build linux

package fsutils

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/sys/unix"
)

func TestStatxFileInfoBtime(t *testing.T) {
	mk := func(mask uint32) *unix.Statx_t {
		return &unix.Statx_t{
			Mask:  mask,
			Btime: unix.StatxTimestamp{Sec: 100},
			Mtime: unix.StatxTimestamp{Sec: 2000},
			Ctime: unix.StatxTimestamp{Sec: 1500},
		}
	}
	info := statxFileInfo("a", mk(unix.STATX_BTIME))
	testutils.Equal(t, int64(100), info.Btime.Unix(), "btime used when in mask")

	info = statxFileInfo("a", mk(0))
	testutils.Equal(t, int64(1500), info.Btime.Unix(), "oldest of ctime/mtime is ctime")

	x := mk(0)
	x.Mtime.Sec = 1000
	info = statxFileInfo("a", x)
	testutils.Equal(t, int64(1000), info.Btime.Unix(), "oldest of ctime/mtime is mtime")
}
