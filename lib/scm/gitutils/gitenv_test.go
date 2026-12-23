package gitutils

import (
	"os"
	"testing"
)

// isolatedGitEnv returns the process environment with git's global and system
// configuration pointed at the platform's null device, so a test never reads
// the machine's identity, signing or hook settings.
func isolatedGitEnv() []string {
	return append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
}

// isolateGitConfig applies isolatedGitEnv's settings to the test process.
func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
}
