# Contributing

## Getting started

1. Fork the repository and clone your fork.
2. Install Go 1.23+ and the [Claude Code CLI](https://claude.ai/code) installed.
3. Run the tests:

```bash
go test ./...
```

## Making changes

Open a pull request directly for a bug fix or small improvement. For a new feature or a large change, open an issue first so the approach is agreed before you write it.

### Code style

- Follow standard Go conventions (`gofmt`, `go vet`).
- Keep interfaces to the methods they need.
- Prefer small, well-named functions over large ones.
- Add tests for new behaviour. Use `github.com/stretchr/testify/assert` for assertions and `require` when a nil check is necessary to avoid a panic later in the test.
- Avoid mocking libraries; use stand-alone interface implementations in `_test.go` files (see `.claude/rules/go_test_rule.md`).

### Commit messages

Write commit messages in the imperative mood and explain why the change is needed as well as what changed.

### Pull requests

- Keep PRs focused: one logical change per PR.
- Update documentation (`README.md`, `docs/`) if the public API changes.
- All CI checks must pass before a PR can be merged.

## Reporting issues

An issue needs:

- Go version (`go version`)
- Claude Code CLI version (`claude --version`)
- A minimal reproduction.
- The full error output.

## Code of Conduct

Participation is governed by the [Contributor Covenant Code of Conduct](CODE_OF_CONDUCT.md).
