#!/usr/bin/env bash
# End-to-end shell pipeline checks against a compiled adr-instructions binary.
#
# Usage: scripts/e2e.sh path/to/adr-instructions
# Requires: bash, jq, cmp, git is not required.
set -euo pipefail

bin="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
here="$(cd "$(dirname "$0")/.." && pwd)"
fixture="$here/testdata/0001.md"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "ok: $*"; }

expect_code() {
  local want="$1"; shift
  set +e
  "$@" >/dev/null 2>&1
  local got=$?
  set -e
  [ "$got" -eq "$want" ] || fail "'$*' exited $got, want $want"
}

cd "$work"

"$bin" --version >/dev/null && "$bin" --help >/dev/null && pass "help and version"

"$bin" extract "$fixture" > from-file.md 2> from-file.err
grep -q '^### Use PostgreSQL$' from-file.md || fail "file extraction"
[ ! -s from-file.err ] || fail "file extraction wrote to stderr"
pass "file extraction"

cat "$fixture" | "$bin" extract - > from-stdin.md
"$bin" extract - < "$fixture" > from-redirect.md
cmp -s from-stdin.md from-redirect.md || fail "pipe and redirect differ"
sed 's#^Source: .*##' from-file.md > a && sed 's#^Source: .*##' from-stdin.md > b
cmp -s a b || fail "file and stdin projections differ"
pass "stdin extraction"

cat "$fixture" | "$bin" extract - --format json | jq -e . >/dev/null || fail "JSON pipeline"
[ "$(cat "$fixture" | "$bin" extract - --format json | jq -r '.decision')" = "Chosen option: PostgreSQL." ] || fail "jq .decision"
pass "JSON pipeline"

"$bin" extract "$fixture" --root "$here" --format json > j1
cat "$fixture" | "$bin" extract - --root "$here" --source-name testdata/0001.md --format json > j2
cmp -s j1 j2 || fail "source equivalence"
pass "source equivalence"

mkdir -p repo/docs/decisions
cp "$fixture" repo/docs/decisions/0001-use-postgresql.md
printf -- '---\nstatus: draft\n---\n# Draft\n\n## Decision Outcome\n\nx\n' > repo/docs/decisions/0002-draft.md
cd repo

"$bin" generate --output - > ../architecture.md 2> ../gen.err
[ -z "$(ls -A | grep -v '^docs$')" ] || fail "stdout generation created files"
grep -q 'adr-instructions:start' ../architecture.md && fail "markers in stdout generation"
grep -q 'unknown-status' ../gen.err || fail "warning not on stderr"
grep -q 'unknown-status' ../architecture.md && fail "warning on stdout"
"$bin" generate --output - --format json | jq -e '.decisions | length == 1' >/dev/null || fail "JSON collection"
pass "stdout generation"

cat "$fixture" | "$bin" generate --source - --output - | grep -q '^Source: `stdin`$' || fail "stdin generation"
pass "stdin generation"

"$bin" generate --dry-run --target agents-md 2>/dev/null | grep -q 'AGENTS.md: would create' || fail "dry run report"
[ ! -e AGENTS.md ] || fail "dry run created a file"
pass "dry run"

expect_code 2 "$bin" check --target agents-md
"$bin" generate --target agents-md --target claude-code 2>/dev/null
[ -f AGENTS.md ] && [ -f CLAUDE.md ] || fail "targets not generated"
expect_code 0 "$bin" check --target agents-md --target claude-code
before="$(ls -l --time-style=full-iso AGENTS.md CLAUDE.md 2>/dev/null || ls -lT AGENTS.md CLAUDE.md)"
sleep 1
"$bin" generate --target agents-md --target claude-code 2>/dev/null
after="$(ls -l --time-style=full-iso AGENTS.md CLAUDE.md 2>/dev/null || ls -lT AGENTS.md CLAUDE.md)"
[ "$before" = "$after" ] || fail "unchanged files rewritten"
pass "generation, idempotence and check"

sed -i.bak 's/Chosen option: PostgreSQL./Chosen option: SQLite./' docs/decisions/0001-use-postgresql.md && rm -f docs/decisions/*.bak
expect_code 2 "$bin" check --target agents-md
pass "drift detection"

set +e
"$bin" check --target agents-md --target claude-code --format json --show-diff > ../report.json 2>/dev/null
code=$?
set -e
[ "$code" -eq 2 ] || fail "check --format json exited $code"
jq -e '.upToDate == false and ([.targets[].state] == ["stale", "stale"])' ../report.json >/dev/null || fail "JSON check report"
jq -r '.targets[0].diff' ../report.json | grep -q '^+Chosen option: SQLite.$' || fail "JSON check diff"
pass "JSON check report"

"$bin" validate --diagnostics-format json 2>&1 >/dev/null | grep '^{' | jq -e 'select(.code == "unknown-status") | .severity == "warning"' >/dev/null || fail "JSON diagnostics"
"$bin" validate --diagnostics-format github 2>&1 >/dev/null | grep -q '^::warning file=docs/decisions/0002-draft.md,title=unknown-status::' || fail "GitHub annotations"
pass "diagnostics formats"

printf '# Broken\n' > docs/decisions/0003-broken.md
expect_code 1 "$bin" generate --output -
[ -z "$("$bin" generate --output - 2>/dev/null || true)" ] || fail "partial output on validation failure"
expect_code 1 "$bin" validate
pass "validation failure"

# A closed downstream pipe must not produce a panic or stack trace.
rm docs/decisions/0003-broken.md
"$bin" generate --output - 2>../pipe.err | head -c 1 >/dev/null || true
grep -q 'goroutine' ../pipe.err && fail "stack trace on closed pipe"
pass "closed pipe"

# Views: the example repository derives several projections from one ADR.
cd "$work"
cp -R "$here/docs/examples/views" views
cd views
adr=docs/decisions/0001-use-postgresql.md
adr_sum="$(cksum < "$adr")"

"$bin" extract "$adr" --view implementation > impl.md
grep -q '^#### Anti-Patterns$' impl.md || fail "implementation view"
grep -q 'Considered Options' impl.md && fail "unselected section in implementation view"
"$bin" extract "$adr" --view architecture 2>/dev/null | grep -q '^#### Considered Options (background, not approved)$' || fail "architecture view"
pass "progressive disclosure with extract --view"

"$bin" views list --format json > views.json
view="$(jq -r '[.views[] | select(.sections | index("patterns") and index("agentGuidance"))][0].id' views.json | tr -d '\r')"
jq -e '.defaultView == "legacy" and .views[0].id == "legacy"' views.json >/dev/null || fail "views list JSON"
"$bin" generate --output - --view "$view" 2>/dev/null | grep -q "^View: \`$view\`$" || fail "generate with discovered view"
"$bin" extract "$adr" --view "$view" >/dev/null || fail "extract with discovered view"
mkdir no-adrs && cp .adr-instructions.yaml no-adrs/
"$bin" views list --root no-adrs --format json | cmp -s - views.json || fail "views list depends on ADRs"
pass "view discovery"

"$bin" extract "$adr" --view review --format json \
  | jq -e '.view == "review" and .selectedSections[0:3] == ["decision","consequences","constraints"] and (.sections | has("antiPatterns")) and (.sections | has("patterns") | not)' >/dev/null \
  || fail "JSON view projection"
cat "$adr" | "$bin" extract - --view review --source-name "$adr" --format json | jq -e ".source == \"$adr\"" >/dev/null || fail "stdin view"
"$bin" generate --output - --view review --format json | jq -e '.decisions[] | .view == "review"' >/dev/null || fail "collection view JSON"
"$bin" generate --output - | grep -q '^View:' && fail "default stdout output is not legacy"
pass "JSON views and stdin"

"$bin" generate --dry-run > dry.txt 2>/dev/null
grep -q 'docs/agent-context/review.md: would create' dry.txt || fail "view target dry run"
[ ! -e AGENTS.md ] || fail "dry run created a file"
"$bin" generate 2>/dev/null
grep -q '^View: `implementation`$' CLAUDE.md || fail "CLAUDE.md view"
grep -q '^View: `review`$' docs/agent-context/review.md || fail "review target view"
grep -q '^View:' AGENTS.md && fail "AGENTS.md is not legacy"
expect_code 0 "$bin" check
expect_code 2 "$bin" check --view legacy
expect_code 1 "$bin" generate --output - --view review --compat maven
[ "$(cksum < "$adr")" = "$adr_sum" ] || fail "source ADR modified"
pass "targets with different views"

# YADR input and YAML output.
cd "$work"
cp -R "$here/docs/examples/yadr" yadr
cd yadr
yadr=docs/decisions/0001-use-outbox.yaml
yadr_sum="$(cksum < "$yadr")"
"$bin" extract "$yadr" --view full --format yaml > full.yaml
grep -q '^title: "Use a `transactional` outbox"$' full.yaml || fail "YADR to YAML"
"$bin" extract "$yadr" --view full --format json | jq -e '.selectedSections | length == 13' >/dev/null || fail "full view"
cat "$yadr" | "$bin" extract - --source-name "$yadr" --view full --format yaml | cmp -s - full.yaml || fail "YADR stdin"
expect_code 2 "$bin" check --target agents-md
"$bin" generate --target agents-md 2>/dev/null
expect_code 0 "$bin" check --target agents-md
expect_code 1 "$bin" check --target agents-md --compat maven
cp "$fixture" docs/decisions/0002-use-postgresql.md
"$bin" generate --output - --input-format madr --input-format yadr --format json | jq -e '[.decisions[].source] == ["docs/decisions/0001-use-outbox.yaml","docs/decisions/0002-use-postgresql.md"]' >/dev/null || fail "mixed collection"
[ "$(cksum < "$yadr")" = "$yadr_sum" ] || fail "source YADR modified"
pass "YADR input and YAML output"

echo "All end-to-end checks passed."
