#!/usr/bin/env bash
# cashtop: a terminal dashboard for CashStratum and CKPool mining pools.
# https://github.com/cashstratum/cashtop | https://cashstratum.com
#
# Copyright 2026 Shirleyson Kaisser
#
# This program is free software; you can redistribute it and/or modify it
# under the terms of the GNU General Public License as published by the Free
# Software Foundation; either version 3 of the License, or (at your option)
# any later version.  See LICENSE for more details.

# Lists every .go/.sh/.yml/.yaml file (outside testdata/) that lacks the
# copyright line, and exits 1 if there are any.
set -u
cd "$(dirname "$0")/.." || exit 2
missing=0
while IFS= read -r f; do
  [ -f "$f" ] || continue
  case "$f" in testdata/*|*/testdata/*|vendor/*) continue ;; esac
  if ! grep -q "Copyright 2026 Shirleyson Kaisser" "$f"; then
    echo "missing header: $f"
    missing=1
  fi
done < <({ git ls-files; git ls-files --others --exclude-standard; } | sort -u | grep -E '\.(go|sh|yml|yaml)$')
exit $missing
