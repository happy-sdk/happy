package l10n

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestIsDependencyKeyNestedModule(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/x/mono/cmd/app",
		"github.com/x/mono v1.0.0",
		"github.com/x/mono/pkg/lib v1.0.0",
	)
	defer cleanup()

	tests := []struct {
		key  string
		want bool
	}{
		{"com.github.x.mono.cmd.app.k", false},
		{"com.github.x.mono.cmd.app", false},
		{"com.github.x.mono.pkg.lib.k", true},
		{"com.github.x.mono.other.k", true},
		{"com.github.x.mono.cmd.apple.k", true},
	}
	for _, tt := range tests {
		got, err := isDependencyKey(sess, tt.key)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, tt.want, got, tt.key)

		deps, err := getDependencyIdentifiers(sess)
		if !testutils.NoError(t, err) {
			return
		}
		got, err = isDependencyKeyForEntry(tt.key, deps)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, tt.want, got, tt.key)
	}
}
