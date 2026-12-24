#!/bin/sh
# Tests ci-already-passed.sh against recorded API answers. A mistake there would
# skip tests without a word, so each reason not to trust a record has a case.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
TEST_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/collo-ci-test.XXXXXX")

cleanup() {
  rm -rf "${TEST_ROOT:?}"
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
  "repos/owner/name/actions/artifacts?name=ci-passed-tree-$TREE&per_page=100") file=$ANSWERS/tree ;;
  "repos/owner/name/actions/artifacts?name=ci-passed-code-$CODE&per_page=100") file=$ANSWERS/code ;;
  "repos/owner/name/actions/artifacts?name=ci-passed-"*) file=$ANSWERS/nothing ;;
  repos/owner/name/actions/runs/*) file=$ANSWERS/run-${2##*/} ;;
  *) exit 2 ;;
esac
[ -f "$file" ] || exit 1
jq -r "$4" "$file"
MOCK
chmod 0755 "$TEST_ROOT/bin/gh"

fail() {
  printf 'FAIL: %s\n' "$1" >&2
  exit 1
}

commit() {
  git add -A
  git -c user.name=test -c user.email=test@example.invalid commit -q --allow-empty -m "$1"
}

look() { # attempt
  PATH="$TEST_ROOT/bin:$PATH" GITHUB_REPOSITORY=owner/name GITHUB_RUN_ATTEMPT="$1" \
    GITHUB_STEP_SUMMARY="$ANSWERS/summary" sh "$ROOT/scripts/ci-already-passed.sh" 2>/dev/null
}

record() { # run, head repository, expired
  printf '{"expired":%s,"workflow_run":{"id":%s,"repository_id":7,"head_repository_id":%s}}' "$3" "$1" "$2"
}

records() { # tree, code or nothing; then the records
  file=$ANSWERS/$1
  shift
  joined=$(printf '%s,' "$@")
  printf '{"artifacts":[%s]}\n' "${joined%,}" > "$file"
}

run() { # run, conclusion, workflow path
  printf '{"conclusion":%s,"path":"%s","html_url":"https://example.invalid/%s"}\n' "$2" "$3" "$1" > "$ANSWERS/run-$1"
}

count=0
begin() { # every lookup works and finds nothing, until a case says otherwise
  count=$((count + 1))
  ANSWERS=$TEST_ROOT/answers-$count
  export ANSWERS
  mkdir "$ANSWERS"
  records tree
  records code
  records nothing
}

expect() { # name, tests, documents, attempt
  got=$(look "${4:-1}" | grep -v '^tree=\|^code=' | tr '\n' ' ') || got="no answer"
  want="tests=$2 documents=$3 "
  [ "$got" = "$want" ] || fail "$1: want $want, got $got"
  [ -s "$ANSWERS/summary" ] || fail "$1: no reason was given"
}

cd "$TEST_ROOT/repo"
git init -q .
mkdir -p docs internal/prompts
printf 'code\n' > main.go
printf 'read me\n' > README.md
printf 'guide\n' > docs/GUIDE.md
printf 'picture\n' > docs/picture.png
printf 'prompt\n' > internal/prompts/system.md
commit one

TREE=none
CODE=none
export TREE CODE
begin
look 1 > "$TEST_ROOT/ids"
TREE=$(sed -n 's/^tree=//p' "$TEST_ROOT/ids")
CODE=$(sed -n 's/^code=//p' "$TEST_ROOT/ids")
[ "$TREE" = "$(git rev-parse 'HEAD^{tree}')" ] || fail "the tree is not the one checked out"
[ "${#CODE}" -eq 40 ] || fail "the code has no id"

ci=.github/workflows/ci.yml

# What a trusted record means.
begin
records tree "$(record 1 7 false)"
run 1 '"success"' "$ci"
expect "the same files passed" passed passed

begin
records code "$(record 1 7 false)"
run 1 '"success"' "$ci"
expect "the same code passed with other documents" passed needed

begin
records tree "$(record 1 7 false)"
run 1 '"success"' "$ci@refs/heads/main"
expect "the workflow path names a ref" passed passed

begin
records tree "$(record 1 7 false)" "$(record 2 7 false)"
run 1 '"failure"' "$ci"
run 2 '"success"' "$ci"
expect "a later record is good" passed passed

begin
expect "nothing was recorded" needed needed

# Why a record is not trusted. Each holds for both kinds.
for kind in tree code; do
  begin
  rm "${ANSWERS:?}/${kind:?}"
  expect "the $kind lookup fails" needed needed

  begin
  records "$kind" "$(record 1 7 false)"
  expect "the run of the $kind record cannot be read" needed needed

  begin
  records "$kind" "$(record 1 7 true)"
  run 1 '"success"' "$ci"
  expect "the $kind record has expired" needed needed

  begin
  records "$kind" "$(record 1 8 false)"
  run 1 '"success"' "$ci"
  expect "the $kind record came from a fork" needed needed

  begin
  records "$kind" '{"expired":false,"workflow_run":{"id":1}}'
  run 1 '"success"' "$ci"
  expect "the $kind record does not say where it came from" needed needed

  begin
  records "$kind" "$(record 1 7 false)"
  run 1 '"failure"' "$ci"
  expect "the run of the $kind record failed when tried again" needed needed

  begin
  records "$kind" "$(record 1 7 false)"
  run 1 null "$ci"
  expect "the run of the $kind record has not finished" needed needed

  begin
  records "$kind" "$(record 1 7 false)"
  run 1 '"success"' .github/workflows/other.yml
  expect "another workflow left the $kind record" needed needed

  begin
  records "$kind" "$(record 1 7 false)"
  run 1 '"success"' "$ci"
  expect "the run was started again by hand" needed needed 2
  [ ! -e "$ANSWERS/calls" ] || fail "a run started by hand looked for a record"
done

# Which changes count as documents. Both records exist for the first commit.
change() { # name, tests, documents
  commit "$1"
  begin
  records tree "$(record 1 7 false)"
  records code "$(record 1 7 false)"
  run 1 '"success"' "$ci"
  expect "$1" "$2" "$3"
  git reset -q --hard "$start"
}
start=$(git rev-parse HEAD)

change "a new commit with the same files" passed passed

printf 'more\n' >> README.md
change "a changed readme" passed needed

printf 'more\n' >> docs/GUIDE.md
change "a changed guide" passed needed

printf 'more\n' >> docs/picture.png
change "a changed picture" passed needed

mkdir docs/more
printf 'more\n' > docs/more/NEW.md
change "a new guide in a new folder" passed needed

git rm -q docs/GUIDE.md
change "a removed guide" passed needed

printf 'more\n' >> main.go
change "changed code" needed needed

printf 'more\n' >> main.go
printf 'more\n' >> docs/GUIDE.md
change "code and a guide" needed needed

printf 'more\n' >> internal/prompts/system.md
change "a prompt, which is compiled in" needed needed

printf 'more\n' > docs/tool.go
change "code under docs" needed needed

chmod 0755 docs/GUIDE.md
change "a guide that became a program" needed needed

ln -sf ../main.go docs/GUIDE.md
change "a guide that became a link" needed needed

printf 'CI record tests passed\n'
