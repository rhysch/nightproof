#!/bin/sh
set -eu
cd "$(dirname "$0")"
test -d node_modules/@future-agi/omega-core || { echo 'Run npm ci first.'; exit 1; }
bin=$(mktemp)
trap 'rm -f "$bin"' EXIT
go build -buildvcs=false -o "$bin" .
"$bin" -crash-test
dir=runs/$(cat runs/latest)
test "$(cat "$dir/interrupted")" = SIGKILL
before=$(git hash-object "$dir/inspect.json")
"$bin" -resume
test "$before" = "$(git hash-object "$dir/inspect.json")"
test "$(grep -c '"stage":"inspect"' "$dir/events.jsonl")" = 1
grep '"event":"resumed"' "$dir/events.jsonl"
grep -q '"Fixed":1' "$dir/handover.json"
target=$(mktemp -d)
trap 'rm -f "$bin"; rm -rf "$target"' EXIT
cp -R sample/. "$target/"
patch="$PWD/$dir/README.patch"
(cd "$target"; git apply --check "$patch"; git apply "$patch"; go test ./...; go build -buildvcs=false ./cmd/changelog)
echo "Recovery and patch verified in $dir"
