#!/bin/sh
# Tests ci-already-passed.sh against recorded API answers. A mistake there would
# skip tests without a word, so each reason not to trust a record has a case.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
TEST_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/collo-ci-test.XXXXXX")

cleanup() {
  rm -rf "$TEST_ROOT"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

mkdir -p "$TEST_ROOT/bin" "$TEST_ROOT/repo"

# gh api PATH --jq FILTER, answered from files; a missing file is a failed call.
cat > "$TEST_ROOT/bin/gh" <<'MOCK'
#!/bin/sh
set -eu
[ "$1" = api ] && [ "$3" = --jq ] || exit 2
printf '%s\n' "$2" >> "$ANSWERS/calls"
case "$2" in
  "repos/owner/name/actions/artifacts?name=ci-passed-$TREE&per_page=100") file=$ANSWERS/artifacts ;;
  repos/owner/name/actions/runs/*) file=$ANSWERS/run-${2##*/} ;;
  *) exit 2 ;;
esac
[ -f "$file" ] || exit 1
jq -r "$4" "$file"
MOCK
chmod 0755 "$TEST_ROOT/bin/gh"

cd "$TEST_ROOT/repo"
git init -q .
printf 'one\n' > file
git add file
git -c user.name=test -c user.email=test@example.invalid commit -q -m one
TREE=$(git rev-parse 'HEAD^{tree}')
export TREE

record() { # run, head repository, expired
  printf '{"expired":%s,"workflow_run":{"id":%s,"repository_id":7,"head_repository_id":%s}}' "$3" "$1" "$2"
}
artifacts() {
  joined=$(printf '%s,' "$@")
  printf '{"artifacts":[%s]}\n' "${joined%,}" > "$ANSWERS/artifacts"
}
run() { # run, conclusion, workflow path
  printf '{"conclusion":%s,"path":"%s","html_url":"https://example.invalid/%s"}\n' "$2" "$3" "$1" > "$ANSWERS/run-$1"
}

count=0
begin() {
  count=$((count + 1))
  ANSWERS=$TEST_ROOT/answers-$count
  export ANSWERS
  mkdir "$ANSWERS"
}
expect() { # name, passed, attempt
  got=$(PATH="$TEST_ROOT/bin:$PATH" GITHUB_REPOSITORY=owner/name GITHUB_RUN_ATTEMPT="${3:-1}" \
    GITHUB_STEP_SUMMARY="$ANSWERS/summary" sh "$ROOT/scripts/ci-already-passed.sh" 2>/dev/null) || got="exit $?"
  want=$(printf 'tree=%s\npassed=%s' "$TREE" "$2")
  if [ "$got" != "$want" ]; then
    printf 'FAIL: %s\nwant:\n%s\ngot:\n%s\n' "$1" "$want" "$got" >&2
    exit 1
  fi
  [ -s "$ANSWERS/summary" ] || { printf 'FAIL: %s: no reason was given\n' "$1" >&2; exit 1; }
}

ci=.github/workflows/ci.yml

begin; artifacts "$(record 1 7 false)"; run 1 '"success"' "$ci"
expect "the same files passed" true

begin; artifacts "$(record 1 7 false)"; run 1 '"success"' "$ci@refs/heads/main"
expect "the workflow path names a ref" true

begin; artifacts "$(record 1 7 false)" "$(record 2 7 false)"; run 1 '"failure"' "$ci"; run 2 '"success"' "$ci"
expect "a later record is good" true

begin; printf '{"artifacts":[]}\n' > "$ANSWERS/artifacts"
expect "nothing was recorded" false

begin
expect "the lookup fails" false

begin; artifacts "$(record 1 7 false)"
expect "the run cannot be read" false

begin; artifacts "$(record 1 7 true)"; run 1 '"success"' "$ci"
expect "the record has expired" false

begin; artifacts "$(record 1 8 false)"; run 1 '"success"' "$ci"
expect "the record came from a fork" false

begin; printf '{"artifacts":[{"expired":false,"workflow_run":{"id":1}}]}\n' > "$ANSWERS/artifacts"; run 1 '"success"' "$ci"
expect "the record does not say where it came from" false

begin; artifacts "$(record 1 7 false)"; run 1 '"failure"' "$ci"
expect "the run failed when it was tried again" false

begin; artifacts "$(record 1 7 false)"; run 1 null "$ci"
expect "the run has not finished" false

begin; artifacts "$(record 1 7 false)"; run 1 '"success"' .github/workflows/other.yml
expect "another workflow left the record" false

begin; artifacts "$(record 1 7 false)"; run 1 '"success"' "$ci"
expect "the run was started again by hand" false 2
[ ! -e "$ANSWERS/calls" ] || { printf 'FAIL: a run started by hand looked for a record\n' >&2; exit 1; }

# A new commit with the same files is the same code; a changed file is not.
begin; artifacts "$(record 1 7 false)"; run 1 '"success"' "$ci"
git -c user.name=test -c user.email=test@example.invalid commit -q --allow-empty -m same
expect "a new commit holds the same files" true
recorded=$TREE
printf 'two\n' > file
git -c user.name=test -c user.email=test@example.invalid commit -q -a -m two
[ "$(git rev-parse 'HEAD^{tree}')" != "$recorded" ] || exit 1
got=$(PATH="$TEST_ROOT/bin:$PATH" GITHUB_REPOSITORY=owner/name sh "$ROOT/scripts/ci-already-passed.sh" 2>/dev/null)
case $got in
  *passed=false) ;;
  *) printf 'FAIL: a changed file was taken as tested\n' >&2; exit 1 ;;
esac

printf 'CI record tests passed\n'
