#!/usr/bin/env bash
# Run before every commit. CI runs the same thing.
set -euo pipefail
cd "$(dirname "$0")/.."
fail=0
bad() { echo "✗ $*"; fail=1; }

# Files git has or is about to have. Ignored files don't count.
files=()
while IFS= read -r -d '' f; do [ -f "$f" ] && files+=("$f"); done < <(git ls-files -z --cached --others --exclude-standard)

# 1. Nothing that could hold someone's data.
for f in "${files[@]}"; do
  case "$f" in *.db | *.db-* | *.env | .env* | */.env*) bad "$f should not be in the repo" ;; esac
done

# 2. Nothing that looks like a key or a personal path. Prints file names, never the match.
pattern='sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}|AKIA[A-Z0-9]{16}|LTAI[A-Za-z0-9]{16,}|eyJ[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{15,}\.|-----BEGIN [A-Z ]*PRIVATE KEY-----|/Users/[a-z]+/|/home/[a-z]+/'
for f in "${files[@]}"; do
  [ "$f" = scripts/check.sh ] && continue
  if grep -qIE -e "$pattern" -- "$f"; then bad "$f has something that looks like a key or a personal path"; fi
done

# 3. Chinese and English text match.
node scripts/check-text.mjs || fail=1

awk '/^## / { if (v != "" && !zh) print v; v = $0; zh = 0 } /^### 中文$/ { zh = 1 } END { if (v != "" && !zh) print v }' CHANGELOG.md |
  grep . && bad "CHANGELOG.md needs these in Chinese, too, under ### 中文"

# 4. Go, once there is some.
if [ -f go.mod ]; then
  unformatted=$(gofmt -l . || true)
  [ -z "$unformatted" ] || bad "run gofmt on: $unformatted"
  go vet ./... || fail=1
fi

# 5. The window, if its packages are installed.
if [ -d app/frontend/node_modules ]; then
  (cd app/frontend && pnpm exec vue-tsc --noEmit && pnpm exec vitest run --silent >/dev/null) || bad "the window's types or tests"
fi

[ "$fail" -eq 0 ] && echo "✓ all good"
exit "$fail"
