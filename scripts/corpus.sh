#!/usr/bin/env bash
# Runs adr-instructions against local clones of real ADR repositories and
# prints diagnostic statistics, to find robustness problems and to compare
# releases. Nothing is downloaded and no repository is modified.
#
# Usage: scripts/corpus.sh path/to/adr-instructions ROOT[@SOURCE]... [-- extra flags]
#   ROOT    repository root (a clone, for example of JabRef)
#   SOURCE  ADR directory relative to ROOT (default: docs/decisions)
#   extra flags are passed to every validate run, for example --view planning
#
# Example:
#   git clone --depth 1 --filter=blob:none --sparse https://github.com/JabRef/jabref.git /tmp/jabref
#   git -C /tmp/jabref sparse-checkout set docs/decisions
#   scripts/corpus.sh ./adr-instructions /tmp/jabref > jabref.stats
#   scripts/corpus.sh ./adr-instructions /tmp/jabref | diff jabref.stats -   # compare later
#
# Output per repository: exit code, number of ADRs, projected Markdown lines,
# then "<count> <severity> <code>" per diagnostic code, sorted. Requires bash,
# grep, sed, sort, uniq and wc.
set -euo pipefail

[ $# -ge 2 ] || { sed -n '2,20p' "$0" >&2; exit 1; }
bin="$1"; shift
repos=()
while [ $# -gt 0 ] && [ "$1" != "--" ]; do repos+=("$1"); shift; done
[ "${1:-}" = "--" ] && shift
extra=("$@")

for spec in "${repos[@]}"; do
  root="${spec%%@*}"
  source="docs/decisions"
  [ "$spec" != "$root" ] && source="${spec#*@}"
  echo "== $(basename "$root") ($source)"

  set +e
  diags="$("$bin" --diagnostics-format json validate --root "$root" --source "$source" "${extra[@]}" 2>&1 >/dev/null)"
  code=$?
  lines="$("$bin" generate --root "$root" --source "$source" --output - "${extra[@]}" 2>/dev/null | wc -l)"
  set -e

  echo "exit $code"
  echo "adrs $(printf '%s\n' "$diags" | sed -n 's/^Validated \([0-9]*\) ADR.*/\1/p')"
  echo "generated-lines $((lines))"
  printf '%s\n' "$diags" | grep -v -e '^{' -e '^Validated ' -e '^$' | sed 's/^/message: /' || true
  printf '%s\n' "$diags" \
    | sed -n 's/^{"severity":"\([a-z]*\)","code":"\([a-z0-9-]*\)".*/\1 \2/p' \
    | sort | uniq -c | sed 's/^ *//' | sort -k3
done
