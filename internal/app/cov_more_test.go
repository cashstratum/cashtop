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
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/solvecheck"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

func TestParseListenSkipsMalformedAddresses(t *testing.T) {
	got := parseListen("sl local rem st\n0: nocolon 00 0A\n1: 0100007F:0D05 00 0A\n2: 0100007F:0000 00 0A\n")
	if len(got) != 1 || !got[0x0D05] {
		t.Fatalf("%v", got)
	}
}

func TestStratumPortsEdgeCases(t *testing.T) {
	write := func(body string) string {
		p := filepath.Join(t.TempDir(), "pool.conf")
		os.WriteFile(p, []byte(body), 0o644)
		return p
	}
	if got := stratumPorts(write(`{"serverurl":5}`)); got != nil {
		t.Fatalf("%v", got)
	}
	got := stratumPorts(write(`{"serverurl":[" ","host:99999","host:abc","host:3333"]}`))
	if len(got) != 1 || got[0] != 3333 {
		t.Fatalf("%v", got)
	}
}

func TestReadBtcSigUnparsable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pool.conf")
	os.WriteFile(p, []byte("{nope"), 0o644)
	if readBtcSig(p) != "" {
		t.Fatal("signature from garbage")
	}
}

func TestLivenessReportsMissingLog(t *testing.T) {
	_, dir := tree(t, true)
	a := open(t, dir)
	a.logPath = filepath.Join(dir, "logs", "gone.log")
	l := a.liveness(time.Now())
	if !strings.Contains(l.Reason, "log not found") {
		t.Fatalf("%+v", l)
	}
}

func TestOpenWithoutLogYet(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	a, err := Open(Config{Root: dir, LogPath: filepath.Join(dir, "logs", "cashstratum.log"), Memory: true, NoNode: true,
		Log: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.tl == nil {
		t.Fatal("no tailer waiting for the log")
	}
}

func TestOpenReadsPropConf(t *testing.T) {
	_, dir := tree(t, true)
	conf := filepath.Join(dir, "prop.conf")
	os.WriteFile(conf, []byte(`{"poolfee":50,"miners_pot_bp":1.5,"pooladdress":"bitcoincash:qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"}`), 0o644)
	for _, c := range []string{conf, filepath.Join(dir, "missing.conf")} {
		a, err := Open(Config{Root: dir, Conf: c, Memory: true, NoNode: true, Log: log.New(io.Discard, "", 0)})
		if err != nil {
			t.Fatal(err)
		}
		a.prop = true
		a.Snapshot()
		a.Close()
	}
}

func TestSnapshotBlockStatuses(t *testing.T) {
	_, dir := tree(t, true)
	a := open(t, dir)
	bl := a.index().Snapshot().Blocks
	if len(bl) < 3 {
		t.Skip("fixture has too few blocks")
	}
	a.index().SetBlockStatus(bl[0].Height, poolindex.StatusOrphaned)
	a.index().SetBlockStatus(bl[1].Height, poolindex.StatusRejected)
	a.mu.Lock()
	a.net.RPCOK, a.net.Tip = true, int(bl[2].Height)+10
	a.mu.Unlock()
	seen := map[ui.BlockStatus]bool{}
	for _, r := range a.Snapshot().Blocks {
		seen[r.Status] = true
	}
	if !seen[ui.BlockOrphaned] || !seen[ui.BlockRejected] || !seen[ui.BlockConfirmed] {
		t.Fatalf("statuses %v", seen)
	}
}

func TestOrphanChecksByNodeAndErrors(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	ctx := context.Background()
	a.RefreshNode(ctx)
	if a.RewardsComplete() {
		t.Fatal("rewards complete before any lookup")
	}
	a.checkOrphans(ctx, 0)
	// With the owner known, a chain that cannot be read is logged, not fatal.
	n.set(func(n *fakeNode) { n.fail["getblockhash"] = true })
	a.checkOrphans(ctx, 5)
	n.set(func(n *fakeNode) { n.fail = map[string]bool{} })
	// Without an owner the recorded hash is compared with the node's.
	a.owner = solvecheck.Owner{}
	var h int64
	for _, b := range a.index().Snapshot().Blocks {
		if b.Status == poolindex.StatusAccepted {
			h = b.Height
			break
		}
	}
	a.index().SetBlockHash(h, "h5")
	a.checkOrphans(ctx, 5)
	for _, b := range a.index().Snapshot().Blocks {
		if b.Height == h && b.Status != poolindex.StatusOrphaned {
			t.Fatalf("status %q, want orphaned", b.Status)
		}
	}
}

func TestRecentCacheStaysBoundedAndSurvivesFetchErrors(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	ctx := context.Background()
	for range 20 {
		n.set(func(n *fakeNode) { n.tip += 25 })
		a.RefreshNode(ctx)
		a.refreshRecent(ctx)
	}
	if got := len(a.nb.recent); got > 4*recentKeep+recentBudget {
		t.Fatalf("cache grew to %d", got)
	}
	n.set(func(n *fakeNode) { n.tip += 500; n.fail["getblock"] = true })
	a.RefreshNode(ctx)
	a.refreshRecent(ctx)
}

func TestEnrichWithoutRewardData(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	var h int64
	for _, b := range a.index().Snapshot().Blocks {
		if b.Status == poolindex.StatusAccepted {
			h = b.Height
			break
		}
	}
	// No owner marker: the reward query itself decides, and it fails.
	a.owner = solvecheck.Owner{}
	n.set(func(n *fakeNode) { n.fail["getrawtransaction"] = true })
	if err := a.enrich(h); err == nil {
		t.Fatal("reward lookup failure swallowed")
	}
}

func TestEnrichSkipsBlocksWithoutPayout(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	var h int64
	for _, b := range a.index().Snapshot().Blocks {
		if b.Status == poolindex.StatusAccepted {
			h = b.Height
			break
		}
	}
	n.set(func(n *fakeNode) { n.empty = true })
	if err := a.enrich(h); err != nil {
		t.Fatal(err)
	}
	if a.rewards[h] != 0 {
		t.Fatal("reward recorded for an empty coinbase")
	}
}

func TestOpenWithLogInMissingFolder(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	a, err := Open(Config{Root: dir, LogPath: filepath.Join(dir, "nodir", "cashstratum.log"), Memory: true, NoNode: true,
		Log: log.New(io.Discard, "", 0)})
	if err == nil {
		a.Close()
		t.Log("a missing log folder is tolerated")
	}
}

func TestRunReportsCatchUpProgress(t *testing.T) {
	_, dir := tree(t, true)
	a := open(t, dir)
	a.catching.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), 1400*time.Millisecond)
	defer cancel()
	var c collect
	a.Run(ctx, c.send)
	if count[ui.SnapshotMsg](c.snapshot()) == 0 {
		t.Fatal("no progress snapshot")
	}
}

func TestPoolHeightFromNetworkWithoutSharelogs(t *testing.T) {
	_, dir := tree(t, true)
	ents, _ := os.ReadDir(filepath.Join(dir, "logs"))
	for _, e := range ents {
		if e.IsDir() && len(e.Name()) == 8 {
			os.RemoveAll(filepath.Join(dir, "logs", e.Name()))
		}
	}
	a := open(t, dir)
	a.mu.Lock()
	a.net.Tip = 777
	a.mu.Unlock()
	if got := a.Snapshot().Pool.Height; got != 778 {
		t.Fatalf("height %d", got)
	}
}

func TestDrillDownNamesAndCapsShares(t *testing.T) {
	_, dir := tree(t, false)
	nd := filepath.Join(dir, "logs", "7fffffff")
	os.MkdirAll(nd, 0o755)
	var b strings.Builder
	for range maxDrillShares + 50 {
		b.WriteString(`{"result":true,"createdate":"1800000000,0","workername":"w"}` + "\n")
	}
	os.WriteFile(filepath.Join(nd, "weird.sharelog"), []byte(b.String()), 0o644)
	a := open(t, dir)
	d, err := a.DrillDown(0x7fffffff)
	if err != nil || len(d.Jobs) != 1 || d.Jobs[0].ID != "weird.sharelog" {
		t.Fatalf("%+v %v", d, err)
	}
	if len(d.Jobs[0].Shares) != maxDrillShares {
		t.Fatalf("%d shares kept", len(d.Jobs[0].Shares))
	}
}

func TestRunSendsNetworkBlocks(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	ctx, cancel := context.WithCancel(context.Background())
	var c collect
	done := make(chan struct{})
	go func() { a.Run(ctx, c.send); close(done) }()
	for i := range 6 {
		time.Sleep(120 * time.Millisecond)
		n.set(func(n *fakeNode) { n.tip = 1100 + int64(i) })
	}
	time.Sleep(200 * time.Millisecond)
	cancel()
	<-done
	if count[ui.NetworkBlockMsg](c.snapshot()) == 0 {
		t.Fatal("no network block announced")
	}
}
