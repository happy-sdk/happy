// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	tr "github.com/happy-sdk/happy/lib/taskrunner"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/session"
)

// CoverageThreshold is a test-coverage percentage threshold used to grade a
// module's coverage in testTasks below.
type CoverageThreshold float64

const (
	CoverageThresholdNone     CoverageThreshold = 0.0
	CoverageThresholdLow      CoverageThreshold = 25.0
	CoverageThresholdModerate CoverageThreshold = 50.0
	CoverageThresholdHigh     CoverageThreshold = 80.0
	CoverageThresholdFull     CoverageThreshold = 100.0
)

func (prj *Project) Test(sess *session.Context) error {

	testsuite := tr.New("test")

	tasks := prj.testTasks(sess)

	for _, t := range tasks {
		testsuite.AddTask(t)
	}

	if err := testsuite.Run(); err != nil {
		return err
	}

	return nil
}

func (prj *Project) testTasks(sess *session.Context) []tr.Task {
	var tasks []tr.Task

	if !prj.Config().Get("tests.enabled").Value().Bool() {
		tasks = append(tasks, tr.NewTask("tests", func(ex *tr.Executor) (res tr.Result) {
			return tr.Skip("tests disabled")
		}))
		return tasks
	}

	tasks = append(tasks, tr.NewTask("tests", func(ex *tr.Executor) (res tr.Result) {
		return tr.Success("tests enabled")
	}))

	gomodules, err := prj.GoModules(sess)
	if err != nil {
		tasks = append(tasks, tr.NewTask("listing go modules", func(ex *tr.Executor) (res tr.Result) {
			return tr.Failure("failed to list go modules").
				WithDesc(err.Error())
		}))
		return tasks
	}

	for _, gomodule := range gomodules {
		name := gomodule.TagPrefix
		if gomodule.TagPrefix == "" {
			name = filepath.Base(gomodule.Dir)
		}

		// Respect config ignore list (from .happy.yaml: ignore: [])
		if prj.isIgnoredModule(gomodule.Dir) {
			continue
		}

		t := tr.NewTask(name, func(ex *tr.Executor) (res tr.Result) {
			// Get packages belonging to module
			localPkgsCmd := exec.Command("go", "list", "./...")
			localPkgsCmd.Dir = gomodule.Dir
			localPkgsOut, err := cli.ExecRaw(sess, localPkgsCmd)
			if err != nil {
				return tr.Failure(err.Error()).WithDesc(gomodule.Import)
			}

			pkgList := strings.Fields(string(localPkgsOut))
			if len(pkgList) == 0 {
				// "-coverpkg ''" would make go test fail confusingly.
				return tr.Info("no packages to test").WithDesc(gomodule.Import)
			}
			localPkgs := strings.Join(pkgList, ",")

			testCmd := exec.Command("go", "test", "-race", "-coverpkg", localPkgs, "-coverprofile", "coverage.out", "-timeout", "1m", "./...")
			testCmd.Dir = gomodule.Dir

			out, err := cli.Exec(sess, testCmd)
			if err != nil {
				ex.Println(out)
				return tr.Failure(err.Error()).WithDesc(gomodule.Import)
			}

			coverageSumCmd := exec.Command("go", "tool", "cover", "-func", "coverage.out")
			coverageSumCmd.Dir = gomodule.Dir

			coverageSumOut, err := cli.Exec(sess, coverageSumCmd)
			if err != nil {
				ex.Println(coverageSumOut)
				return tr.Failure(err.Error()).WithDesc(gomodule.Import)
			}

			lines := strings.Split(strings.TrimSpace(string(coverageSumOut)), "\n")
			var coverage vars.Value
			if len(lines) > 0 {
				lastLine := lines[len(lines)-1]
				sess.Log().Debug("detect test coverage", "module", gomodule.Import, "coverage", lastLine)

				cov, err := testutils.ExtractTotalCoverage(lastLine)
				if err != nil {
					return tr.Failure(err.Error()).WithDesc(gomodule.Import)
				}
				coverage, _ = vars.NewValue(strings.TrimSuffix(cov, "%"))
			}
			cf, _ := coverage.Float64()
			return gradeCoverage(cf).WithDesc(gomodule.Import)
		})

		tasks = append(tasks, t)
	}

	return tasks
}

// gradeCoverage turns a total statement coverage percentage into the task
// result for it: full (100), high (>= 80), moderate (>= 50), low (>= 25),
// very-low (> 0) or none.
func gradeCoverage(cov float64) tr.Result {
	c := CoverageThreshold(cov)
	label := fmt.Sprintf("coverage[ %-8s]: ", fmt.Sprintf("%.2f%%", cov))
	switch {
	case c == CoverageThresholdFull:
		return tr.Success(label + "full")
	case c >= CoverageThresholdHigh:
		return tr.Success(label + "high")
	case c >= CoverageThresholdModerate:
		return tr.Info(label + "moderate")
	case c >= CoverageThresholdLow:
		return tr.Notice(label + "low")
	case c > CoverageThresholdNone:
		return tr.Warn(label + "very-low")
	default:
		return tr.Warn("coverage[ 0%      ]: no coverage")
	}
}
