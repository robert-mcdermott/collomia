#!/bin/sh
# Says what CI has already passed for the files checked out here, so that a
# workflow can leave out tests that would only repeat an earlier run.
#
# Prints four lines for $GITHUB_OUTPUT:
#   tree=<id>                 all files
#   code=<id>                 all files except the documents
#   tests=passed|needed       the suites, which depend on the code
#   documents=passed|needed   the tests that read the documents
#
# Files are compared by content, not by commit. Merging a pull request makes a
# new commit that usually holds the files the pull request was tested with, and
# a release tag names that same commit. A successful CI run leaves artifacts
# named ci-passed-tree-<id> and ci-passed-code-<id>, uploaded by its last job.
#
# The documents are the Markdown files at the top and the Markdown and PNG files
# under docs/. Markdown elsewhere is code: the prompts are compiled in.
#
# Every doubt answers "needed", which runs the tests:
#   - the lookup failed, or the record has expired;
#   - the record came from a fork, whose workflow file anyone can edit;
#   - the run that left it is not this repository's CI workflow, or its latest
#     attempt did not succeed;
#   - somebody pressed "Re-run all jobs", which asks for the tests again.
set -eu

CI_WORKFLOW=.github/workflows/ci.yml
TAB=$(printf '\t')
DOCUMENTS="^100644 blob [0-9a-f]+$TAB([^/\"]+\.md|docs/[^\"]+\.(md|png))\$"

answer() { # tests, documents, reason
  printf 'tests=%s\ndocuments=%s\n' "$1" "$2"
  printf '%s\n' "$3" >&2
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    printf '%s\n' "$3" >> "$GITHUB_STEP_SUMMARY"
  fi
  exit 0
}

# Prints the address of a run that passed and left the named record, if any.
find_pass() {
  runs=$(gh api "repos/$GITHUB_REPOSITORY/actions/artifacts?name=$1&per_page=100" \
    --jq '.artifacts[]
      | select(.expired == false)
      | .workflow_run
      | select(.repository_id != null and .head_repository_id == .repository_id)
      | .id') || return 1
  for run in $runs; do
    url=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run" \
      --jq "select(.conclusion == \"success\" and (.path | split(\"@\")[0]) == \"$CI_WORKFLOW\") | .html_url") ||
      continue
    if [ -n "$url" ]; then
      printf '%s\n' "$url"
      return 0
    fi
  done
}

tree=$(git rev-parse --verify 'HEAD^{tree}')
files=$(git ls-tree -r --full-tree HEAD)
code=$(printf '%s\n' "$files" | grep -Ev "$DOCUMENTS" | git hash-object --stdin)
printf 'tree=%s\ncode=%s\n' "$tree" "$code"

if [ "${GITHUB_RUN_ATTEMPT:-1}" != 1 ]; then
  answer needed needed "This run was started again by hand, so everything is tested."
fi

failed="Earlier runs could not be looked up, so everything is tested."
url=$(find_pass "ci-passed-tree-$tree") || answer needed needed "$failed"
if [ -n "$url" ]; then
  answer passed passed "These exact files already passed CI, so nothing is tested again: $url"
fi
url=$(find_pass "ci-passed-code-$code") || answer needed needed "$failed"
if [ -n "$url" ]; then
  answer passed needed "Only documents differ from files that passed CI, so only the tests that read them run: $url"
fi
answer needed needed "CI has not passed on this code yet, so everything is tested."
