/*
 * cashtop: a terminal dashboard for CashStratum and CKPool mining pools.
 * https://github.com/cashstratum/cashtop | https://cashstratum.com
 *
 * Copyright 2026 Shirleyson Kaisser
 *
 * This program is free software; you can redistribute it and/or modify it
 * under the terms of the GNU General Public License as published by the Free
 * Software Foundation; either version 3 of the License, or (at your option)
 * any later version.  See LICENSE for more details.
 */

package events

import (
	"io"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
)

// SeedLuck sets the newest known per-user luck, keyed by payout address with
// or without its network prefix, as remembered from the log before the
// engine's start offset. Later User lines replace it.
func (e *Engine) SeedLuck(lucks map[string]float64) {
	for k, v := range lucks {
		e.lucks[poolfmt.NormalizeAddress(k)] = v
	}
}

// Heights is a SeenSource over a fixed list.
type Heights []int64

// SeenHeights implements SeenSource.
func (h Heights) SeenHeights() []int64 { return h }

// SolvedHeightsSource reads a solved-heights.idx stream. A torn or empty read
// yields no heights.
func SolvedHeightsSource(r io.Reader) SeenSource {
	h, err := poolfmt.ParseSolvedHeights(r)
	if err != nil {
		return Heights(nil)
	}
	return Heights(h)
}

// SolvesIndexSource reads a solves INDEX.tsv stream.
func SolvesIndexSource(r io.Reader) SeenSource {
	entries, err := poolfmt.ParseSolvesIndex(r)
	if err != nil {
		return Heights(nil)
	}
	out := make(Heights, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Height)
	}
	return out
}
