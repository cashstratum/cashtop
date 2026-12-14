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

package demo

import (
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

func TestNewDefaultsClock(t *testing.T) {
	before := time.Now()
	p := New(Options{})
	if s := p.Snapshot(); s.Taken.Before(before) || s.Taken.After(time.Now()) {
		t.Errorf("Taken = %v", s.Taken)
	}
}

func TestDrillDownOutOfRange(t *testing.T) {
	p := New(Options{Seed: 1, Now: now})
	h := p.Snapshot().Pool.Height
	for _, height := range []int{0, -3, h + 1} {
		dd, err := p.DrillDown(height)
		if err != nil || len(dd.Jobs) != 0 || dd.Height != height {
			t.Errorf("height %d: %+v %v", height, dd, err)
		}
	}
	empty := New(Options{Seed: 1, Now: now, NoWorkers: true})
	if dd, err := empty.DrillDown(h); err != nil || len(dd.Jobs) != 0 {
		t.Errorf("no workers: %+v %v", dd, err)
	}
}

func TestShareTimeRejectsBadDates(t *testing.T) {
	for _, d := range []string{"", "x,1", "0,0", "-5,0"} {
		if _, ok := shareTime(poolfmt.Share{CreateDate: d}); ok {
			t.Errorf("shareTime(%q) accepted", d)
		}
	}
	got, ok := shareTime(poolfmt.Share{CreateDate: "1700000000,123"})
	if !ok || got.Unix() != 1700000000 {
		t.Errorf("shareTime = %v %v", got, ok)
	}
}

func TestPayoutFallsBackToWorkerAddress(t *testing.T) {
	if got := payout(poolfmt.Share{UserName: "bitcoincash:qq", WorkerName: "x.y"}); got != "bitcoincash:qq" {
		t.Errorf("payout = %q", got)
	}
	if got := payout(poolfmt.Share{WorkerName: "addr1.rig7"}); got != "addr1" {
		t.Errorf("payout = %q", got)
	}
}

func TestShowcaseDefaults(t *testing.T) {
	a := Showcase(Options{}).Snapshot()
	b := Showcase(Options{Seed: 7, Now: ShowcaseNow}).Snapshot()
	if a.Taken != ShowcaseNow || !reflectEqual(a, b) {
		t.Errorf("zero options differ from explicit defaults")
	}
}

func reflectEqual(a, b ui.Snapshot) bool {
	return a.Taken.Equal(b.Taken) && len(a.Workers) == len(b.Workers) && len(a.Blocks) == len(b.Blocks) &&
		len(a.Shares) == len(b.Shares) && a.Pool == b.Pool
}

// withRigs swaps the showcase rig table for the length of a test.
func withRigs(t *testing.T, extra ...showRig) {
	t.Helper()
	saved := showRigs
	showRigs = append(append([]showRig(nil), saved...), extra...)
	t.Cleanup(func() { showRigs = saved })
}

func TestShowcaseTinyRigClampsDifficulty(t *testing.T) {
	withRigs(t, showRig{user: 0, name: "tiny", agent: "x", rate: 1e6, state: 'l', lastAs: 5 * time.Second})
	s := Showcase(Options{}).Snapshot()
	last := s.Workers[len(s.Workers)-1]
	if last.Name != "user1.tiny" || last.Diff != 1 {
		t.Errorf("worker = %s diff %v", last.Name, last.Diff)
	}
}

func TestShowcaseBigPoolHasPendingBlocks(t *testing.T) {
	withRigs(t, showRig{user: 0, name: "huge", agent: "x", rate: 200e15, state: 'l', lastAs: 5 * time.Second})
	s := Showcase(Options{}).Snapshot()
	var pending int
	for _, b := range s.Blocks {
		if b.Status == ui.BlockPending {
			pending++
		}
	}
	if pending == 0 {
		t.Error("no pending block")
	}
}

func TestFillRoundOrdersAndTrimsMiners(t *testing.T) {
	var s ui.Snapshot
	s.Pool.Accepted, s.Pool.NetworkDiff = 1000, 1e6
	for i, addr := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		s.Workers = append(s.Workers, ui.WorkerRow{Name: addr + ".r", Address: addr, Hashrate1m: float64(i+1) * 1e12, BestShare: 10})
	}
	// Skipped: no address, and no hashrate.
	s.Workers = append(s.Workers, ui.WorkerRow{Name: "n.r", Hashrate1m: 5}, ui.WorkerRow{Name: "z.r", Address: "z"})
	fillRound(&s)
	m := s.Round.Miners
	if len(m) != 5 || m[0].Address != "g" || m[4].Address != "c" {
		t.Fatalf("miners = %+v", m)
	}
	for i := 1; i < len(m); i++ {
		if m[i].Diff > m[i-1].Diff {
			t.Errorf("not sorted at %d", i)
		}
	}
}

func TestFillRoundWithoutMiners(t *testing.T) {
	var s ui.Snapshot
	fillRound(&s)
	if len(s.Round.Miners) != 0 {
		t.Errorf("miners = %+v", s.Round.Miners)
	}
}

func TestFillNetworkWithoutDifficulty(t *testing.T) {
	var s ui.Snapshot
	s.Network.Tip, s.Network.TipTime = 100, now
	fillNetwork(&s, ShowcaseHost)
	if len(s.Network.Recent) != 10 || len(s.Network.DiffSeries) != 0 {
		t.Errorf("recent %d series %d", len(s.Network.Recent), len(s.Network.DiffSeries))
	}
}
