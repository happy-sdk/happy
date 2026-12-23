package cmd

import (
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
