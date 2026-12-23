# tail

Tail files and readers like `tail -f`, as Go iterators (`iter.Seq` /
`iter.Seq2`), with rotation handling and context cancellation.

```go
for line, err := range tail.TailFile(ctx, "app.log", 10) {
	if err != nil {
		return err
	}
	if strings.Contains(line, "ERROR") {
		alert(line)
	}
}
```

## API

| Function | Returns | Description |
|---|---|---|
| `TailFile(ctx, path, n)` | `iter.Seq2[string, error]` | Last `n` lines of a file, then lines appended later. Follows rotation and truncation. |
| `TailLines(ctx, path, n)` | `iter.Seq[string]` | Same, but iteration stops silently at the first error. |
| `TailReader(ctx, r, n)` | `iter.Seq2[string, error]` | Same for an `io.Reader`. An `io.ReadSeeker` is seeked; a plain reader is buffered, and with `n >= 0` its lines are yielded only once it reaches EOF. |
| `TailReaderLines(ctx, r, n)` | `iter.Seq[string]` | `TailReader` without errors; stops at the first one. |
| `ReadLastLines(rs, n)` | `iter.Seq2[string, error]` | Last `n` lines of an `io.ReadSeeker`, no streaming, no context. `n <= 0` yields nothing. |
| `SetBufferSizes(buf, max)` / `BufferSizes()` | | Set / read the initial scan buffer (default 8 KiB) and the maximum line length (default 1 MiB). Both are clamped to `math.MaxInt`. |

## The `n` parameter

- `n > 0`: yield the last `n` lines, then stream new ones.
- `n == 0`: same as `n == 10` (`DefaultInitialLines`).
- `n < 0` (use `-1`): yield no existing lines; stream only data written
  afterwards. A static `io.ReadSeeker` such as `strings.Reader` therefore
  yields nothing; a plain `io.Reader` cannot be seeked, so all its lines are
  streamed.

`ReadLastLines` differs: `n == 0` yields nothing.

## Behaviour

- Only newline-terminated lines are yielded while streaming; a partial last
  line is held back until its newline arrives.
- Rapid writes are debounced (10ms) with a trailing read, so nothing is left
  unread.
- A line longer than the maximum buffer size ends streaming with
  `bufio.ErrTooLong`.
- Rotation relies on fsnotify Rename and Remove events. The old file is
  drained, then the path is awaited and the new file read from its start. On
  Linux, removing a still-open file yields only a Chmod event; `TailFile`
  checks whether the path still refers to the open file and treats a missing
  or different file as rotation.
- A truncated file is read again from its start.
- Cancelling `ctx` ends iteration without an error, including for readers
  blocked in `Read` (the blocked read itself stays until the reader is closed).
