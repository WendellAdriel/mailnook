# CONTRIBUTING

Contributions to Mailnook are welcome, and are accepted via pull requests.
Please review these guidelines before submitting any pull requests.

For major changes, please open an issue first describing what you want to add/change.

## Process

1. Fork the project
2. Create a new branch
3. Code, test, commit and push
4. Open a pull request detailing your changes

## Guidelines

* Run `make fmt` and `make lint` to keep the coding style.
* Write commit messages following [Conventional Commits](https://www.conventionalcommits.org).
* Send a coherent commit history, making sure each individual commit in your pull request is meaningful.
* You may need to [rebase](https://git-scm.com/book/en/v2/Git-Branching-Rebasing) to avoid merge conflicts.
* Please remember that we follow [SemVer](http://semver.org/).

## Setup

Clone your fork, then install the Go version in `go.mod` and the quality tools used by `make check`:

* [golangci-lint](https://golangci-lint.run), at the version in `.golangci-lint-version`
* [gohawk](https://github.com/kojah/gohawk), at the version in `.gohawk-version`
* [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck), at the version in `.github/workflows/checks.yml`

Build and run Mailnook from your checkout:

```bash
make build
./bin/mailnook --inboxes=2
```

## Lint

Format your code and run the linters:

```bash
make fmt
make lint
make hawk
```

## Tests

Run all tests:

```bash
make test
```

Run all tests with the race detector:

```bash
make test-race
```

Run every check that CI runs:

```bash
make check
make test-race
make coverage
```

The SMTP parser and the message parser have fuzz tests. Run them for a while when you change either one:

```bash
make fuzz
```

## Documentation

The documentation lives in `docs/` and is built with [VitePress](https://vitepress.dev). Preview it locally with:

```bash
npm install
npm run docs:dev
```

## Benchmarks

When a change can affect performance, run the benchmarks against Mailpit. The script needs Go on Linux, and redraws the cards in `art/` and the docs:

```bash
./benchmarks/run.sh
```
