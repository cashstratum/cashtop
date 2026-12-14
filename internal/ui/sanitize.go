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

package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/cashstratum/cashtop/v2/internal/textsafe"
)

// Worker names, user agents and other strings in a snapshot may come from
// miners, so the model passes everything it receives through textsafe.Clean
// before it can reach the screen. Providers may share slices with their own
// state, so a slice is copied only when one of its rows actually changes.

// cs cleans *p and reports whether it changed.
func cs(p *string) bool {
	c := textsafe.Clean(*p)
	if c == *p {
		return false
	}
	*p = c
	return true
}

// cleanRows returns rows with clean applied to each element, copying the
// slice on the first change, and whether anything changed.
func cleanRows[T any](rows []T, clean func(*T) bool) ([]T, bool) {
	out := rows
	copied := false
	for i := range rows {
		v := rows[i]
		if !clean(&v) {
			continue
		}
		if !copied {
			out = append([]T(nil), rows...)
			copied = true
		}
		out[i] = v
	}
	return out, copied
}

func cleanWorker(w *WorkerRow) bool {
	a, b, c, d := cs(&w.Name), cs(&w.Address), cs(&w.UserAgent), cs(&w.DropReason)
	return a || b || c || d
}

func cleanBlock(b *BlockRow) bool {
	x, y, z := cs(&b.Hash), cs(&b.Finder), cs(&b.Proto)
	return x || y || z
}

func cleanFeed(f *FeedRow) bool { return cs(&f.Text) }

func cleanBest(b *BestShare) bool { return cs(&b.Worker) }

func cleanDrop(d *ShareDrop) bool { return cs(&d.Worker) }

func cleanMiner(m *RoundMiner) bool { return cs(&m.Address) }

func cleanNetBlock(n *NetBlockRow) bool {
	a, b, c := cs(&n.Hash), cs(&n.Pool), cs(&n.Tag)
	return a || b || c
}

func cleanDrillShare(s *DrillShare) bool {
	a, b, c := cs(&s.Worker), cs(&s.Agent), cs(&s.Error)
	return a || b || c
}

func cleanDrillJob(j *DrillJob) bool {
	a := cs(&j.ID)
	var b bool
	j.Shares, b = cleanRows(j.Shares, cleanDrillShare)
	return a || b
}

// Clean returns s with every string passed through textsafe.Clean.
func (s Snapshot) Clean() Snapshot {
	cs(&s.Pool.LongestSessionName)
	cs(&s.Pool.StaleReason)
	cs(&s.IndexStatus)
	s.Workers, _ = cleanRows(s.Workers, cleanWorker)
	s.Blocks, _ = cleanRows(s.Blocks, cleanBlock)
	s.Feed, _ = cleanRows(s.Feed, cleanFeed)
	cs(&s.Network.Chain)
	cs(&s.Network.TipHash)
	s.Network.Recent, _ = cleanRows(s.Network.Recent, cleanNetBlock)
	s.BestShares, _ = cleanRows(s.BestShares, cleanBest)
	s.Shares, _ = cleanRows(s.Shares, cleanDrop)
	s.Round.Miners, _ = cleanRows(s.Round.Miners, cleanMiner)
	return s
}

// Clean returns d with every string passed through textsafe.Clean.
func (d DrillDown) Clean() DrillDown {
	cs(&d.Dir)
	d.Jobs, _ = cleanRows(d.Jobs, cleanDrillJob)
	return d
}

// cleanMsg sanitises the data-carrying messages the model accepts.
func cleanMsg(msg tea.Msg) tea.Msg {
	switch m := msg.(type) {
	case SnapshotMsg:
		m.Snapshot = m.Snapshot.Clean()
		return m
	case FeedRowsMsg:
		m.Rows, _ = cleanRows(m.Rows, cleanFeed)
		return m
	case BlockFoundMsg:
		cleanBlock(&m.Block)
		return m
	case BlockUpdateMsg:
		cs(&m.Hash)
		return m
	case DrillDownMsg:
		m.Data = m.Data.Clean()
		return m
	}
	return msg
}
