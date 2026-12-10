// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Command signalled is the program TestStopBySignal signals. It reports on
// stderr which hooks ran. SIGNALLED_APP=waiting offers to be cancelled by the
// user; any other value works without having offered that.
package main

import (
	"os"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

func main() {
	app := happy.New(nil)
	app.Do(func(sess *session.Context, args action.Args) error {
		done := sess.Done()
		if os.Getenv("SIGNALLED_APP") == "waiting" {
			done = sess.Wait(false)
		}
		println("ready")
		<-done
		return nil
	})
	app.AfterSuccess(func(*session.Context) error {
		println("hook: success")
		return nil
	})
	app.AfterFailure(func(_ *session.Context, err error) error {
		if err == nil {
			println("hook: failure without an error")
			return nil
		}
		println("hook: failure")
		return nil
	})
	app.Run()
}
