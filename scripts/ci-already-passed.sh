#!/bin/sh
# Says whether CI has already passed on exactly the files checked out here, so
# that a workflow can leave out tests that would only repeat that run.
#
# Prints two lines for $GITHUB_OUTPUT: tree=<id> and passed=true|false.
#
# Files are compared by Git tree, not by commit. Merging a pull request makes a
# new commit that usually holds the files the pull request was tested with, and
# a release tag names that same commit. A successful CI run leaves an artifact
# named ci-passed-<tree>, uploaded by its last job.
#
# Every doubt answers false, which runs the tests:
#   - the lookup failed, or the record has expired;
#   - the record came from a fork, whose workflow file anyone can edit;
#   - the run that left it is not this repository's CI workflow, or its latest
#     attempt did not succeed;
#   - somebody pressed "Re-run all jobs", which asks for the tests again.
set -eu

CI_WORKFLOW=.github/workflows/ci.yml

note() {
  printf '%s\n' "$1" >&2
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    printf '%s\n' "$1" >> "$GITHUB_STEP_SUMMARY"
  fi
}

answer() {
  printf 'passed=%s\n' "$1"
  note "$2"
  exit 0
}

tree=$(git rev-parse --verify 'HEAD^{tree}')
printf 'tree=%s\n' "$tree"

if [ "${GITHUB_RUN_ATTEMPT:-1}" != 1 ]; then
  answer false "This run was started again by hand, so everything is tested."
fi

runs=$(gh api "repos/$GITHUB_REPOSITORY/actions/artifacts?name=ci-passed-$tree&per_page=100" \
  --jq '.artifacts[]
    | select(.expired == false)
    | .workflow_run
    | select(.repository_id != null and .head_repository_id == .repository_id)
    | .id') ||
  answer false "Earlier runs could not be looked up, so everything is tested."

for run in $runs; do
  url=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run" \
    --jq "select(.conclusion == \"success\" and (.path | split(\"@\")[0]) == \"$CI_WORKFLOW\") | .html_url") ||
    continue
  if [ -n "$url" ]; then
    answer true "These exact files already passed CI, so the tests are not repeated: $url"
  fi
done

answer false "CI has not passed on these exact files yet, so everything is tested."
