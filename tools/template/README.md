# evcore Go tooling template

One tooling template for every Go repository of the evcore engine, so all
repositories look and behave the same. It comes from `evcorehq/ocpp21j`, with
the codec-only parts taken out.

## Use it

```sh
tools/template/apply.sh <target-dir> <repo> <package> "<summary>"
```

For example, from a clone of `evcorehq/ocpp`:

```sh
tools/template/apply.sh ../ocppcore ocppcore ocppcore \
  "holds the OCPP-J session mechanics: pending CALLs, timeouts and queues."
```

The script copies every file, drops the `.tmpl` suffix and fills in the
placeholders. It overwrites existing files, so review the result with
`git diff`. Then fill in the lines marked `TEMPLATE`, and run `make lint`,
`make lint-md` and `make test`.

## Placeholders

`apply.sh` fills in these three. Each repository fills them the same way.

| Placeholder | What it is | Example |
| --- | --- | --- |
| `__REPO__` | Repository name and last element of the module path | `ocppws` |
| `__PACKAGE__` | Go package name of the root package | `ocppjws` |
| `__SUMMARY__` | One sentence that starts with a verb and says what the piece is. It follows "Package `<package>`" in `doc.go` and "`<repo>`" in the README and AGENTS.md | `serves OCPP-J over WebSocket on the CSMS side.` |

Wrap the first line of `doc.go` at 80 characters if the summary is long.

Generated code (sqlc, buf) goes in a `gen/` folder, such as
`postgres/gen/`: `make test-coverage` holds no path with `/gen/` to a
coverage floor.

## Fill in by hand

Each line marked `TEMPLATE` needs a decision of the repository:

| File | What to fill in |
| --- | --- |
| `README.md` | Overview, the "does / never does" table, Usage, Dependencies |
| `AGENTS.md` | What belongs here and what belongs to another piece, Terminology |
| `doc.go` | The package overview |
| `golangci.yml` | `depguard` allow list (evcorehq pieces and outside modules the plan allows); `exhaustruct` allowed empty types, if any |
| `docs/testing.md` | The "This repository" section: category and coverage floor, the levels it has, its functional, integration and end-to-end files and why, fuzz targets, benchmarks, race tests, exceptions |
| `Dockerfile` | Only with `WITH_DOCKERFILE=1`, for a repository with `./cmd/<repo>`. The tracks that build a binary (core, gateway, tcsms) use it |

Everything else stays the same in every repository. Change a shared file
here first, then in every repository, in the same way.

## What is in it

| Path | What it does |
| --- | --- |
| `Makefile` | `build`, `test`, `check`, one target per test level (`test-unit`, `test-functional`, `test-integration`), `test-race`, `test-coverage` (every level under `-race`, each package held to its floor), `test-example`, `test-fuzz`, `test-bench`, `lint` (with the test-levels check), `lint-levels`, `lint-md`, `format`, `api-diff`, `release-check` |
| `golangci.yml` | golangci-lint v2, every linter on; `depguard` holds the standard-library-first rule |
| `.github/workflows/ci.yml` | Module hygiene, every test level under the race detector with the coverage floors on the latest stable Go (integration tests on PostgreSQL 19 in Testcontainers), golangci-lint v2.15.0, go vet (also 386) and the test-levels check, docs smoke and Markdown lint, API diff and govulncheck; the short checks share one job. On `main` the jobs skip their work when a pull request passed with the same files |
| `.github/workflows/full-tests.yml` | On Sundays and on `release/` branches: tests on Linux, macOS and Windows; fuzz targets and benchmarks if present |
| `.github/workflows/strict.yml` | On each pull request: the strictness suite of `ocpp-conformance` against the engine with the change |
| `.github/actions/setup-go/` | Installs Go and restores the Go cache of the job |
| `.github/workflows/security.yml` | On Sundays: govulncheck and `go mod verify` |
| `.github/workflows/release.yml` | On a `v*` tag: checks the tag is annotated and signed by a GPG key of `https://github.com/aasanchez.gpg`, then publishes the release notes from `CHANGELOG.md` |
| `.github/workflows/goreportcard.yml` | Refreshes Go Report Card on a tag |
| `.github/dependabot.yml`, `pull_request_template.md`, `ISSUE_TEMPLATE/` | Dependency updates, PR checklist, issue forms |
| `scripts/release.sh` | Signed, annotated release tag from `main`; the name comes from `go.mod` |
| `scripts/release-notes.sh` | Prints the `CHANGELOG.md` section of a version |
| `scripts/tested-run.sh` | Finds a pull request that CI passed with the files of `HEAD` |
| `scripts/annotate-go-diagnostics.sh` | Turns lint and vet output into GitHub annotations |
| `docs/` | `docs/README.md` index, `docs/testing.md` (the testing policy) and `docs/adr/` with the ADR template |
| `AGENTS.md`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md` | Repository docs with placeholders |
| `LICENSE`, `CLA.md`, `CODE_OF_CONDUCT.md`, `CODEOWNERS` | MIT and CLA, holder Alexis Sánchez |
| `.editorconfig`, `.gitattributes`, `.gitignore`, `.markdownlint.json` | Editor and lint files |
| `go.mod`, `doc.go` | Module `github.com/evcorehq/<repo>`, Go 1.26; root package comment |
| `Dockerfile` | Optional, static binary on distroless |

## What changed from ocpp21j

- The testing policy ([docs/testing.md](docs/testing.md)): one target per
  test level, every level under the race detector with per-package coverage
  floors (`make test-coverage`), so CI has no separate race job, and
  integration tests on PostgreSQL 19 in Testcontainers through
  `github.com/evcorehq/testkit/testdb`. No build tags for fuzz, bench, race
  or PostgreSQL tests.
- New `make build`.
- The API diff and `release.sh` read the module path from `go.mod`.
- `test-fuzz` and `test-bench` do nothing when the repository has no fuzz
  target or benchmark.
- Removed: Codecov upload and `codecov.yml`,
  the codec generator rules, the `exhaustruct` and `depguard` lists of
  ocpp21j, and the `testdata` ignore rule.
- `wrapcheck` skips the errors of all six OCPP primitive libraries.
