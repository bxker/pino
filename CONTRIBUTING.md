# Contributing

Ideas and bugs go in [issues](https://github.com/bxker/vesta/issues); security problems go
[here](SECURITY.md) instead. For anything bigger than a small fix, open an issue first, so nobody
builds something that doesn't fit.

## Work on it

You need Go (the version in `go.mod` or newer), and Node only to check that the browser code parses.

```sh
make run     # http://localhost:8080, with web/app read from disk: reload to see changes
make test
make lint    # golangci-lint 2
```

[How Vesta is built](docs/architecture.md) says what is where.

## What fits

- Standard library only in the server, and no build step for the app. Say why in the issue if
  something really needs more.
- Tests sit next to the package they test. Whatever decides who can see what needs one, including
  for the people who must be refused.
- Plain words in the app: no jargon, and errors say what to do next.
- Never put real household data in a test, an issue or a screenshot.

## Pull requests

Commits and pull request titles start with a type, such as `feat: ` or `fix: `, because the next
version number comes from them. The [README](README.md#releases) lists the types. CI shows which
version a pull request would release.

## License

What you contribute is under the same license as Vesta, AGPL-3.0-or-later. You keep your copyright,
and by sending it you confirm that you may share it.
