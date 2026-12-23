package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestCloneRepoRejectsUnsafeNames(t *testing.T) {
	ws := &wsfile.Workspace{Root: t.TempDir()}
	ws.Config.Org.Remote = "git@x/{repo}.git"
	for _, repo := range []wsfile.Repo{
		{Name: ""},
		{Name: "../../etc/x"},
		{Name: "/etc/x"},
		{Name: "a/b"},
		{Name: "--upload-pack=x"},
		{Name: "ok", Dir: "../x"},
		{Name: "ok", Dir: "-x"},
	} {
		err := cloneRepo(nil, ws, repo, true)
		testutils.Error(t, err, repo.Name+"|"+repo.Dir)
		testutils.Equal(t, 0, len(ws.Config.Repos), "nothing may be declared")
	}
}

func TestCheckEmptyDir(t *testing.T) {
	testutils.NoError(t, checkEmptyDir(filepath.Join(t.TempDir(), "missing")))
	testutils.NoError(t, checkEmptyDir(t.TempDir()))

	dir := t.TempDir()
	for _, n := range []string{".a", "b", "c", "d", "e", "f", "g"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); !testutils.NoError(t, err) {
			t.FailNow()
		}
	}
	err := checkEmptyDir(dir)
	if !testutils.Error(t, err) {
		return
	}
	testutils.ContainsString(t, err.Error(), dir)
	testutils.ContainsString(t, err.Error(), ".a, b, c, d, e")
	testutils.ContainsString(t, err.Error(), "2 more")
}
