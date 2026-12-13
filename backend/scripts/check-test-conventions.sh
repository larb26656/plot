#!/usr/bin/env bash

set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

failures=0

while IFS= read -r file; do
  base="$(basename "$file")"

  if [[ "$base" == *_integration_test.go ]]; then
    echo "FAIL: rename to *_it_test.go -> $file"
    failures=1
  fi

  if [[ "$base" == *_it_test.go ]]; then
    if ! grep -qE '^//go:build integration$' "$file"; then
      echo "FAIL: missing //go:build integration -> $file"
      failures=1
    fi
    if ! grep -qE '^// \+build integration$' "$file"; then
      echo "FAIL: missing // +build integration -> $file"
      failures=1
    fi
  fi

  if grep -qE '^//go:build integration$' "$file"; then
    if [[ "$base" != *_it_test.go ]]; then
      echo "FAIL: integration-tagged test must end with _it_test.go -> $file"
      failures=1
    fi
  fi
done < <(git ls-files '**/*_test.go')

if [[ "$failures" -ne 0 ]]; then
  echo
  echo "Test convention checks failed."
  exit 1
fi

echo "Test convention checks passed."
