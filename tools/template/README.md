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
| `__REPO__` | Repository name and last element of the module path | `ocppj-ws` |
| `__PACKAGE__` | Go package name of the root package | `ocppjws` |
| `__SUMMARY__` | One sentence that starts with a verb and says what the piece is. It follows "Package `<package>`" in `doc.go` and "`<repo>`" in the README and AGENTS.md | `serves OCPP-J over WebSocket on the CSMS side.` |

Wrap the first line of `doc.go` at 80 characters if the summary is long.

Generated code (sqlc, buf) goes in a `gen/` folder, such as
`postgres/gen/`: `make test` leaves every path with `/gen/` out of the
coverage profile.

## Fill in by hand

Each line marked `TEMPLATE` needs a decision of the repository:

| File | What to fill in |
| --- | --- |
| `README.md` | Overview, the "does / never does" table, Usage, Dependencies |
| `AGENTS.md` | What belongs here and what belongs to another piece, Terminology |
| `doc.go` | The package overview |
| `golangci.yml` | `depguard` allow list (evcorehq pieces and outside modules the plan allows); `exhaustruct` allowed empty types, if any |
| `.github/workflows/ci.yml` | The "PostgreSQL 19 tests" job: change `if: false` to `if: true` when the repository has tests with the `postgres` build tag |
| `Dockerfile` | Only with `WITH_DOCKERFILE=1`, for a repository with `./cmd/<repo>`. The tracks that build a binary (core, gateway, reference CSMS) use it |

Everything else stays the same in every repository. Change a shared file
here first, then in every repository, in the same way.

## What is in it

| Path | What it does |
| --- | --- |
| `Makefile` | `build`, `test` (race detector and coverage), `test-postgres`, `test-example`, `test-fuzz`, `test-bench` (both skip when the suite is missing), `lint`, `lint-md`, `format`, `api-diff`, `release-check` |
| `golangci.yml` | golangci-lint v2, every linter on; `depguard` holds the standard-library-first rule |
| `.github/workflows/ci.yml` | Module hygiene, tests with the race detector on oldstable and stable Go, PostgreSQL 19 job (off by default), golangci-lint v2.15.0, go vet (also 386), docs smoke and Markdown lint, API diff, and one "Required checks" job |
| `.github/workflows/weekly.yml` | Tests on Linux, macOS and Windows; fuzz and bench suites if present |
| `.github/workflows/weekly-security.yml` | govulncheck and `go mod verify` |
| `.github/workflows/dependency-review.yml` | Dependency Review on each pull request; needs the dependency graph on |
| `.github/workflows/release.yml` | On a `v*` tag: checks the tag is annotated and signed by a GPG key of `https://github.com/aasanchez.gpg`, then publishes the release notes from `CHANGELOG.md` |
| `.github/workflows/goreportcard.yml` | Refreshes Go Report Card on a tag |
| `.github/dependabot.yml`, `pull_request_template.md`, `ISSUE_TEMPLATE/` | Dependency updates, PR checklist, issue forms |
| `scripts/release.sh` | Signed, annotated release tag from `main`; the name comes from `go.mod` |
| `scripts/release-notes.sh` | Prints the `CHANGELOG.md` section of a version |
| `scripts/annotate-go-diagnostics.sh` | Turns lint and vet output into GitHub annotations |
| `docs/` | `docs/README.md` index and `docs/adr/` with the ADR template |
| `AGENTS.md`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md` | Repository docs with placeholders |
| `LICENSE`, `CLA.md`, `CODE_OF_CONDUCT.md`, `CODEOWNERS` | MIT and CLA, holder Alexis Sánchez |
| `.editorconfig`, `.gitattributes`, `.gitignore`, `.markdownlint.json`, `.vscode/settings.json` | Editor and lint files |
| `go.mod`, `doc.go` | Module `github.com/evcorehq/<repo>`, Go 1.26; root package comment |
| `Dockerfile` | Optional, static binary on distroless |

## What changed from ocpp21j

- `make test` runs the race detector, so CI has no separate race job.
- New `make build` and `make test-postgres`, and the `postgres` build tag in
  lint and vet.
- New "PostgreSQL 19 tests" CI job, off by default.
- The API diff job and `release.sh` read the module path from `go.mod`.
- `test-fuzz` and `test-bench` skip when the suite is missing.
- Removed: Codecov upload and `codecov.yml`,
  the codec generator rules, the `exhaustruct` and `depguard` lists of
  ocpp21j, and the `testdata` ignore rule.
- `wrapcheck` skips the errors of all six OCPP primitive libraries.
