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

package app

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/solvecheck"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

// A full-size chunk with no continuation is held through the poll that read
// it and released, to the feed and the event engine, by the next idle poll.
func TestIdleStepReleasesHeldChunk(t *testing.T) {
	tr, dir := tree(t, false)
	a := open(t, dir)
	a.Step()
	top := 0
	for _, f := range tr.Found {
		top = max(top, f.Height)
	}
	height := top + 9
	finder := fixturegen.FullWorker(2, 1) + "." + strings.Repeat("x", 520)
	stamp := fixturegen.Stamp(fixturegen.FixtureStart.Add(50 * time.Minute))
	msg := ("Solved and confirmed block " + itoa(height) + " by " + finder)[:510]
	appendLog(t, tr.LogPath, []string{stamp + msg + "\n"})
	if first := a.Step(); count[ui.FeedRowsMsg](first) != 0 {
		t.Fatalf("chunk released too early: %+v", first)
	}
	idle := a.Step()
	if count[ui.FeedRowsMsg](idle) != 1 || count[ui.BlockFoundMsg](idle) != 1 {
		t.Fatalf("idle poll did not release the chunk: %+v", idle)
	}
}

// The backlog read skips a first partial line, and ignores a trailing line
// that has no newline yet.
func TestBacklogPartialLines(t *testing.T) {
	tr, dir := tree(t, false)
	f, err := os.OpenFile(tr.LogPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("[2026-01-01 00:00:00.000] half a line with no newline"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for _, backlog := range []int64{16, 1 << 20} {
		a, err := Open(Config{Root: dir, Memory: true, NoNode: true, Backlog: backlog})
		if err != nil {
			t.Fatal(err)
		}
		a.Close()
	}
}

// Workers the sharelog window has no agent or difficulty for fall back to the
// index; the pool API's own probe is never listed; and a connected worker
// with no hashrate counts as an outage-free idle one.
func TestSnapshotWorkersMatchIndex(t *testing.T) {
	tr, dir := tree(t, false)
	a := open(t, dir)
	a.Step()
	base := a.Snapshot()
	if len(base.Workers) == 0 {
		t.Fatal("no workers")
	}
	w := base.Workers[0]
	user, _ := poolfmt.SplitWorker(w.Name)
	auth := fmt.Sprintf("[2026-11-08 15:00:00.000] Authorised client 471 192.0.2.44 worker %s as user %s with diff 10000\n", w.Name, user)
	appendLog(t, tr.LogPath, []string{auth})
	a.Step()
	if err := a.index().Sync(); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	st := a.stats
	st.agents, st.diffs = map[string]string{}, map[string]float64{}
	users := map[string]poolfmt.UserFile{}
	for addr, u := range st.users {
		w := append([]poolfmt.WorkerStats(nil), u.Worker...)
		for i := range w { // no hashrate: a connected worker reads as idle
			w[i].Hashrate1m, w[i].Hashrate5m = 0, 0
		}
		w = append(w, poolfmt.WorkerStats{Name: addr + ".cashstratum-api"})
		u.Worker = w
		users[addr] = u
	}
	st.users = users
	a.stats = st
	a.mu.Unlock()
	s := a.Snapshot()
	var conn int
	for _, r := range s.Workers {
		if !r.Connected.IsZero() {
			conn++
		}
		if strings.HasSuffix(r.Name, ".cashstratum-api") {
			t.Fatalf("API probe listed: %+v", r)
		}
	}
	if conn == 0 {
		t.Fatal("no worker matched an online index worker")
	}
}

// The sparkline keeps only the newest hour of one-minute points.
func TestSnapshotHashrateSeriesCapped(t *testing.T) {
	tr, dir := tree(t, false)
	a := open(t, dir)
	a.Step()
	var lines []string
	for i := 0; i < 70; i++ {
		ts := fixturegen.Stamp(fixturegen.FixtureStart.Add(time.Duration(60+i) * time.Minute))
		lines = append(lines, ts+`Pool:{"hashrate1m":"1.5T","hashrate5m":"1.5T","hashrate15m":"1.5T","hashrate1hr":"1.5T","hashrate6hr":"1.5T","hashrate1d":"1.5T","hashrate7d":"1.5T"}`+"\n")
	}
	appendLog(t, tr.LogPath, lines)
	a.Step()
	if err := a.index().Sync(); err != nil {
		t.Fatal(err)
	}
	if n := len(a.Snapshot().Hashrates); n != 60 {
		t.Fatalf("hashrate points = %d, want 60", n)
	}
}

// Miners with equal round difficulty list by address.
func TestRoundInfoTieBreaksByAddress(t *testing.T) {
	v := poolindex.View{RoundSums: map[string]float64{"b": 5, "a": 5, "c": 9}}
	ri := roundInfo(v, nil, 0)
	if len(ri.Miners) != 3 || ri.Miners[0].Address != "c" || ri.Miners[1].Address != "a" || ri.Miners[2].Address != "b" {
		t.Fatalf("order %+v", ri.Miners)
	}
}

// Entries with no time, or at or before the pool's last block, never reach
// the leaderboard.
func TestRoundBestSkipsOldAndUntimed(t *testing.T) {
	_, dir := tree(t, false)
	a := open(t, dir)
	last := fixturegen.FixtureStart
	v := poolindex.View{Best: []poolindex.BestShare{
		{Address: "old", Diff: 5, Time: last.Add(-time.Minute)},
		{Address: "none", Diff: 5},
		{Address: "new", Diff: 5, Time: last.Add(time.Minute)},
	}}
	a.mu.Lock()
	out := a.roundBest(v, last, 0, 0)
	a.mu.Unlock()
	if len(out) != 1 || out[0].Worker != "new" {
		t.Fatalf("%+v", out)
	}
}

// A verdict the index cannot record is logged and the sweep goes on.
func TestCheckOrphansSettleErrorLogged(t *testing.T) {
	_, dir := tree(t, true)
	cache := t.TempDir()
	var buf bytes.Buffer
	a, err := Open(Config{Root: dir, CacheDir: cache, NoNode: true, Headless: true,
		Now: func() time.Time { return fixturegen.FixtureStart }, Log: log.New(&buf, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	var h int64
	for _, b := range a.index().Snapshot().Blocks {
		if b.Status == poolindex.StatusAccepted {
			h = b.Height
			break
		}
	}
	if h == 0 {
		t.Skip("fixture has no accepted block")
	}
	a.index().SetBlockHash(h, "ourhash")
	a.owner = solvecheck.Owner{Sig: "/mine/"}
	a.net.Tip = int(h) + 1
	a.chain = &chainNode{hash: map[int64]string{h: "theirhash"}, script: map[string]string{"theirhash": "/other/"}}
	// Once the journal is closed the next write compacts into the cache
	// directory, which is made unwritable here.
	a.index().Close()
	t.Cleanup(func() { _ = os.Chmod(cache, 0o700) })
	if err := os.Chmod(cache, 0o500); err != nil {
		t.Fatal(err)
	}
	a.checkOrphans(context.Background(), 10)
	if !strings.Contains(buf.String(), "settling") {
		t.Fatalf("log = %q", buf.String())
	}
}
