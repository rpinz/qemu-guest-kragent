#!/usr/bin/env bash
# Refuse to release unless the tag is vX.Y.Z[-pre], its commit is on main, and
# the CI run for that push to main succeeded. Waits while CI is still running.
#
# Needs a full-history checkout and gh with `actions: read` (GH_TOKEN).
# Usage: check-release-preconditions.sh TAG
set -euo pipefail

tag="${1:-}"
main_ref="${MAIN_REF:-origin/main}"
wait_seconds="${CI_WAIT_SECONDS:-1800}"
appear_seconds="${CI_APPEAR_SECONDS:-120}"
poll_seconds="${CI_POLL_SECONDS:-15}"

fail() {
  echo "release preconditions: $*" >&2
  exit 1
}

[[ "${tag}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] ||
  fail "tag '${tag}' is not vX.Y.Z"
sha="$(git rev-parse --verify --quiet "refs/tags/${tag}^{commit}")" ||
  fail "tag '${tag}' does not exist"
git merge-base --is-ancestor "${sha}" "${main_ref}" ||
  fail "${tag} (${sha}) is not on ${main_ref}"

start="${SECONDS}"
while true; do
  # Newest run first; a re-run updates the same entry.
  state="$(gh run list --workflow ci.yml --commit "${sha}" --event push --branch main \
    --limit 1 --json status,conclusion --jq '.[0] // empty | "\(.status) \(.conclusion)"')" ||
    fail "cannot query CI runs"
  elapsed=$((SECONDS - start))

  case "${state}" in
    "completed success")
      echo "release preconditions: CI passed for ${sha}"
      exit 0
      ;;
    completed*)
      fail "CI did not pass for ${sha}: ${state#completed }"
      ;;
    "")
      ((elapsed < appear_seconds)) || fail "no CI run for ${sha} on main"
      ;;
    *)
      ((elapsed < wait_seconds)) || fail "CI for ${sha} still unfinished after ${wait_seconds}s"
      ;;
  esac

  echo "release preconditions: waiting for CI (${state:-no run yet})"
  sleep "${poll_seconds}"
done
