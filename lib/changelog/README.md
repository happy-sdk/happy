# changelog

Builds release notes from Conventional Commits and renders them as Markdown,
HTML, JSON or PDF. The semver bump a release implies is derived from the same
data.

## Reading git history

`ParseGitLog` expects `git log` output in exactly this format:

```sh
git log '--pretty=format::COMMIT_START:%nSHORT:%h%nLONG:%H%nAUTHOR:%an%nMESSAGE:%B:COMMIT_END:'
```

Field markers (`SHORT:`, `LONG:`, `AUTHOR:`) are recognised only before
`MESSAGE:`; once the message starts, every line belongs to it until the next
`:COMMIT_END:` or `:COMMIT_START:` line. A commit cut off before its
`:COMMIT_END:` (truncated output, or a missing marker before the next
`:COMMIT_START:`) is still kept, so a breaking change in it is not lost. No
error is returned for this. Commits can also be built by hand with `NewCommit`
and classified with `FromCommits`.

## Usage

```go
release, err := changelog.ParseGitLog(out)
if err != nil {
	return err
}

doc := changelog.NewDocument("Changelog").AddSection("v1.2.0", release)
md, err := doc.Render(changelog.FormatMarkdown)
```

Formats: `FormatMarkdown`, `FormatHTML`, `FormatJSON`, `FormatPDF`. Use
`changelog.WithTemplate` to replace the default Markdown or HTML template.

## Commit type to semver bump

| Commit | Bump |
|--------|------|
| `type!:` header, or a `BREAKING CHANGE:` / `BREAKING-CHANGE:` footer | major |
| `feat` | minor |
| `fix`, `docs`, `deps`, `style`, `refactor`, `perf`, `test`, `chore`, `revert`, `build`, `ci`, `devops`, `dev`, `wip` | patch |

Other types are skipped. Query the result with `Release.HasMajorUpdate`,
`HasMinorUpdate` and `HasPatchUpdate`.
