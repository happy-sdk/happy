//go:build unix

package discovery

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestLoadRepoProjectFileFIFO: a .happy.yaml that is not a regular file must
// be reported, not opened (opening a FIFO blocks forever).
func TestLoadRepoProjectFileFIFO(t *testing.T) {
	_, dir := repoFixture(t, "r", nil)
	if err := syscall.Mkfifo(filepath.Join(dir, ".happy.yaml"), 0o600); err != nil {
		t.Skip(err)
	}

	done := make(chan *Repo, 1)
	go func() { done <- LoadRepo(dir) }()
	select {
	case r := <-done:
		if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
			return
		}
		testutils.ContainsString(t, r.Issues[0].String(), "regular file")
	case <-time.After(5 * time.Second):
		t.Fatal("LoadRepo blocked on a FIFO .happy.yaml")
	}
}
