#!/bin/sh
# Runs the tests that read the documents. CI runs only these when a change
# touches nothing but documents. A new test that reads a document belongs in
# cmd/collo, or has to be added here.
set -eu
cd "$(dirname -- "$0")/.."
go test -count=1 ./cmd/collo
go test -count=1 -run '^TestGuidance' ./internal/eval
