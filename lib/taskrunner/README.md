# taskrunner

Runs tasks in order with a progress bar and a result per task. Works in a
terminal, and without one (CI, pipes, cron).

```go
package main

import (
	"fmt"
	"os"

	"github.com/happy-sdk/happy/lib/taskrunner"
)

func main() {
	tr := taskrunner.New("build")

	prepare := tr.Add("prepare", func(ex *taskrunner.Executor) taskrunner.Result {
		ex.Println("preparing") // not fmt.Println, see below
		return taskrunner.Success("ready")
	})

	// runs unless prepare failed
	tr.AddD(prepare, "compile", func(ex *taskrunner.Executor) taskrunner.Result {
		ex.Subtask("link", func(ex *taskrunner.Executor) taskrunner.Result {
			return taskrunner.Success("linked")
		})
		return taskrunner.Success("compiled")
	})

	if err := tr.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

## Behaviour

- `New(name)` always adds a root task named `name` (default `taskrunner`),
  which runs first.
- While `Run` is active `os.Stdout` is redirected into the runner's output.
  Inside actions use `ex.Println` or write to `ex.Stdout()`, the original
  stdout.
- `Run` works without a TTY: input is disabled without an input terminal, and
  the renderer is disabled without an output terminal.
- A nil action, or one that panics, becomes a `Failure` result.
- `Run` returns an error wrapping `ErrCompletedWithFailures` if any task
  failed, and `ErrInterrupted` if the user quit early. When the user quits, no new task starts and `Run` waits for the action in flight before it returns.
- `Run` may be called again: each call runs every task anew and starts with no
  failures or durations from earlier calls.
- A task depending (`AddD`, `SubtaskD`) on a failed task is skipped, and so is one
  depending on a task that was itself skipped because its own dependency or parent
  failed. A task that returns `Skip` on its own did not fail and does not block
  its dependents.
- States are ordered `SUCCESS < SKIPPED < INFO < NOTICE < WARNING < FAILURE`.
  `SKIPPED` ranks above `SUCCESS`, so a skipped subtask elevates its parent's
  state: a parent takes the worst state of its subtasks when any is not
  `SUCCESS`.

---

> **License:** Apache-2.0  
> **Created:** 01.03.2025  
> **Copyright:** 2025 The Happy Authors  
