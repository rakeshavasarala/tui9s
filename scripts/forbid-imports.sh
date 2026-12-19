#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
if grep -R --include='*.go' -E 'github.com/jfrog|github.com/Azure|github.com/AzureAD|github.com/rakeshavasarala/jf9s|github.com/rakeshavasarala/az9s' "$root"; then
  echo "tui9s must not import JFrog, Azure, jf9s, or az9s packages" >&2
  exit 1
fi
echo "no forbidden imports"
