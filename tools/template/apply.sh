#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat >&2 <<'USAGE'
usage: apply.sh <target-dir> <repo> <package> "<summary>"

Copies the evcore Go tooling template into <target-dir> and fills in the
placeholders:

  __REPO__     repository and module name, e.g. ocppcore
  __PACKAGE__  Go package name of the root package, e.g. ocppcore
  __SUMMARY__  one sentence that says what the piece is, e.g.
               "holds the OCPP-J session mechanics: pending CALLs, ..."
               It follows "Package <package>" in doc.go, so start it with
               a verb.

Files ending in .tmpl lose the suffix. Existing files are overwritten:
review the result with git diff. Set WITH_DOCKERFILE=1 to also copy the
Dockerfile, for a repository with a command under ./cmd/<repo>.
USAGE
  exit 2
}

if [[ $# -ne 4 ]]; then
  usage
fi

target="$1"
repo="$2"
package="$3"
summary="$4"
src="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [[ ! -d "${target}" ]]; then
  echo "target directory '${target}' does not exist" >&2
  exit 1
fi
# Resolve the target before the script changes into the template folder, so
# a relative target such as "." means the caller's folder.
target="$(cd "${target}" && pwd -P)"
if [[ "${target}" == "$(cd "${src}" && pwd -P)" ]]; then
  echo "target is the template folder itself; give the clone of the repository" >&2
  exit 2
fi
if [[ ! "${repo}" =~ ^[a-z0-9-]+$ ]]; then
  echo "invalid repo '${repo}': use lower case letters, digits and hyphens" >&2
  exit 2
fi
if [[ ! "${package}" =~ ^[a-z][a-z0-9]*$ ]]; then
  echo "invalid package '${package}': use lower case letters and digits" >&2
  exit 2
fi

cd "${src}"
while IFS= read -r -d '' file; do
  rel="${file#./}"
  case "${rel}" in
    README.md | apply.sh) continue ;;
    Dockerfile.tmpl)
      if [[ "${WITH_DOCKERFILE:-0}" != 1 ]]; then
        continue
      fi
      ;;
  esac
  out="${target}/${rel%.tmpl}"
  mkdir -p "$(dirname "${out}")"
  REPO="${repo}" PACKAGE="${package}" SUMMARY="${summary}" perl -pe '
    s/__REPO__/$ENV{REPO}/g;
    s/__PACKAGE__/$ENV{PACKAGE}/g;
    s/__SUMMARY__/$ENV{SUMMARY}/g;
  ' "${rel}" >"${out}"
  # The shared folder can report every file as executable, so set the modes
  # here: scripts are 755, every other file is 644.
  case "${rel}" in
    scripts/*.sh) chmod 755 "${out}" ;;
    *) chmod 644 "${out}" ;;
  esac
  echo "wrote ${rel%.tmpl}"
done < <(find . -type f -print0 | sort -z)

echo "done. Next: fill in the lines marked TEMPLATE, then run make lint," \
  "make lint-md and make test." >&2
