// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

//go:build linux

package cli_test

import (
	"os"
	"syscall"
	"testing"
	"unsafe"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/cli"
	"golang.org/x/term"
)

// openPty returns the master and slave sides of a new pseudo terminal.
func openPty(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo terminal available: %v", err)
	}
	var unlock int32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); e != 0 {
		_ = master.Close()
		t.Skipf("cannot unlock pseudo terminal: %v", e)
	}
	var n uint32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); e != 0 {
		_ = master.Close()
		t.Skipf("cannot get pseudo terminal number: %v", e)
	}
	slave, err = os.OpenFile("/dev/pts/"+itoa(n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = master.Close()
		t.Skipf("cannot open pseudo terminal slave: %v", err)
	}
	t.Cleanup(func() { _ = slave.Close(); _ = master.Close() })
	return master, slave
}

func itoa(n uint32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func askSecret(t *testing.T, input string) string {
	t.Helper()
	master, slave := openPty(t)
	// Put the terminal in raw mode first so the line discipline passes every
	// byte through (no echo, no line editing, no signals) and the queued
	// input is readable without a newline.
	if _, err := term.MakeRaw(int(slave.Fd())); !testutils.NoError(t, err) {
		t.FailNow()
	}
	if _, err := master.WriteString(input); !testutils.NoError(t, err) {
		t.FailNow()
	}
	orig := os.Stdin
	os.Stdin = slave
	defer func() { os.Stdin = orig }()
	return cli.AskForSecret("secret?")
}

func TestAskForSecretReadsUntilEnter(t *testing.T) {
	testutils.Equal(t, "abc", askSecret(t, "abc\r"))
}

func TestAskForSecretBackspace(t *testing.T) {
	testutils.Equal(t, "ac", askSecret(t, "ab\x7fc\r"))
}

func TestAskForSecretBackspaceOnEmpty(t *testing.T) {
	testutils.Equal(t, "x", askSecret(t, "\x08x\r"))
}

func TestAskForSecretCtrlC(t *testing.T) {
	testutils.Equal(t, "", askSecret(t, "ab\x03"))
}

func TestAskForSecretIgnoresControlBytes(t *testing.T) {
	testutils.Equal(t, "ab", askSecret(t, "a\x01b\r"))
}

func TestAskForSecretEOF(t *testing.T) {
	master, slave := openPty(t)
	orig := os.Stdin
	os.Stdin = slave
	defer func() { os.Stdin = orig }()
	_ = master.Close() // hang up: reads fail with EIO
	testutils.Equal(t, "", cli.AskForSecret("secret?"))
}
