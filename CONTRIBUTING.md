# Contributing

## Build and check

See [Build from source](README.md#build-from-source) for what to install. Before you open a pull request, run:

```sh
make test
```

`make test` checks formatting, runs `go vet` for macOS or Linux and for Windows, the Go tests with the race detector and the C tests with AddressSanitizer, and builds `native` for Windows. A pull request is merged only when it passes, and CI runs the same command.

## Rules for changes

- The library reads and writes files only. It starts no game, talks to no process and knows no install location; callers pass paths.
- `archive` and `native` read the same `.fat` layout; a change to how one reads Watch Dogs 2's index goes into both.
- `archive` packs byte for byte what disrupt-bigfile packs; the files in `archive/testdata/golden` are its output, not ours. Regenerate them with disrupt-bigfile only, as `archive/pack_test.go` describes.
- A fact about a format names how it is known: the reference implementation it follows, or the game files it was measured on.
- A fixed bug comes with the test that fails without the fix.
- Comments state facts: a constraint, an ordering, the reason a branch exists. They do not restate the code.

## Commits and pull requests

Commit messages and pull request titles follow [Conventional Commits](https://www.conventionalcommits.org): `feat: ...`, `fix: ...`, `docs: ...`.
Keep one logical change per pull request.

## Reporting bugs

Open an [issue](https://github.com/wrenchcore/disrupt/issues/new/choose) naming the game, its platform and the file that fails. Report vulnerabilities privately as [SECURITY.md](SECURITY.md) describes.
