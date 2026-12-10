module github.com/happy-sdk/happy

go 1.27rc2

require (
	github.com/happy-sdk/happy/pkg/branding v1.100.0
	github.com/happy-sdk/happy/pkg/bytesize v1.100.0
	github.com/happy-sdk/happy/pkg/devel/goutils v1.100.2
	github.com/happy-sdk/happy/pkg/devel/testutils v1.100.0
	github.com/happy-sdk/happy/pkg/fsutils v1.100.2
	github.com/happy-sdk/happy/pkg/i18n v1.200.3
	github.com/happy-sdk/happy/pkg/logging v1.100.1
	github.com/happy-sdk/happy/pkg/networking v1.100.0
	github.com/happy-sdk/happy/pkg/options v1.100.3
	github.com/happy-sdk/happy/pkg/scheduling/cron v1.100.0
	github.com/happy-sdk/happy/pkg/settings v1.100.5
	github.com/happy-sdk/happy/pkg/strings/slug v1.100.0
	github.com/happy-sdk/happy/pkg/strings/textfmt v1.100.0
	github.com/happy-sdk/happy/pkg/tui v1.100.0
	github.com/happy-sdk/happy/pkg/vars v1.200.3
	github.com/happy-sdk/happy/pkg/version v1.100.2
	golang.org/x/term v0.49.0
	golang.org/x/text v0.45.0
)

require (
	github.com/happy-sdk/happy/pkg/bitutils v1.100.0 // indirect
	github.com/happy-sdk/happy/pkg/strings/bexp v1.100.0 // indirect
	github.com/happy-sdk/happy/tools/happyvet v1.100.2 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
)

tool github.com/happy-sdk/happy/tools/happyvet/cmd/happyvet
