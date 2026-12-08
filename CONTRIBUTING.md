# Contributing

Issues and pull requests are welcome.

- Keep to the standard library; inkwell has no dependencies, including its
  Markdown renderer, and should stay that way.
- Run `go test -race ./...` and `golangci-lint run` before opening a pull
  request.
- A Markdown construct that renders wrongly is a bug even if it is rare:
  add the smallest input that shows it to
  `internal/markdown/markdown_test.go` with the HTML you expect.
- The renderer never passes raw HTML through. Keep it that way: a wiki is
  written by many hands.
- The panel is plain HTML, CSS and JavaScript under `internal/server/ui`.
  The content security policy forbids inline scripts and styles.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/).
