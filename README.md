# markdown

Fast, composable Markdown CLI in Go.

## Why this shape

- Unix-first by default: read from stdin or a file, write HTML to stdout.
- Explicit preview mode: `markdown preview ...` runs a local web server.
- No GitHub extension dependency.

This project is inspired by `gh-markdown-preview` behavior, but built as a standalone CLI.

## Install

```bash
go install github.com/revrost/markdown/cmd/markdown@latest
go build -o markdown ./cmd/markdown
```

## Usage

### 1) Render mode (composable)

```bash
cat file.md | markdown
markdown file.md > file.html
markdown render file.md > file.html
```

### 2) Preview mode (local web server)

```bash
cat file.md | markdown preview --open
markdown preview --open file.md
markdown preview --open --watch file.md
markdown preview --open --daemon --watch file.md
markdown stop
```

By default, preview binds `127.0.0.1:0` (random free port).

## Lifecycle and cleanup

Preview server shutdown is explicit and configurable:

- `--lifecycle idle` (default): auto-shutdown after no requests for `--idle-timeout` (default `2m`).
- `--lifecycle once`: shutdown shortly after first request (`--once-grace`, default `3s`).
- `--lifecycle manual`: keep running until Ctrl-C / SIGTERM.

Examples:

```bash
markdown preview --open --lifecycle idle --idle-timeout 45s < file.md
markdown preview --open --lifecycle once < file.md
markdown preview --open --lifecycle manual file.md
```

For daemon mode (`markdown preview --daemon ...`), default lifecycle is promoted to `manual` so it stays alive until `markdown stop`.

## Live reload (`--watch`)

Use `--watch <file>` to re-render on file save and trigger browser reload automatically via SSE:

```bash
markdown preview --open --watch notes.md
```

`--watch` requires a file path (stdin cannot be watched).

## Daemon mode (`--daemon` + `stop`)

Start a persistent background preview server:

```bash
markdown preview --open --daemon --watch notes.md
```

Stop it later:

```bash
markdown stop
```

## Browser behavior

- `--browser chrome` (default for preview `--open`) opens Google Chrome.
- `--new-window` defaults to `true` and asks Chrome for a new window.
- Use `--browser default` to use system default browser.

## Neovim integration

```vim
command! MdPreview execute '!markdown preview --open --daemon --watch ' . shellescape(expand('%:p'))
command! MdPreviewStop execute '!markdown stop'
```

## Performance notes

- Uses `goldmark` (GFM extension) for fast Markdown parsing.
- In preview mode, markdown is rendered once and served from memory.
- In watch mode, only changed content is re-rendered and atomically swapped.
- HTTP server is minimal (`net/http`) with low overhead.

## Flags

Render:

```bash
markdown --help
markdown render --help
```

Preview:

```bash
markdown preview --help
```
