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
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

// fakeNode answers the JSON-RPC calls the app makes. Blocks form a chain
// "h<n>" -> "h<n-1>"; the coinbase script of every block is script.
type fakeNode struct {
	mu     sync.Mutex
	tip    int64
	script string
	fail   map[string]bool
	empty  bool // blocks whose coinbase pays nothing
	srv    *httptest.Server
}

func newFakeNode(t *testing.T) *fakeNode {
	t.Helper()
	n := &fakeNode{tip: 1000, script: "/mine/", fail: map[string]bool{}}
	n.srv = httptest.NewServer(http.HandlerFunc(n.serve))
	t.Cleanup(n.srv.Close)
	return n
}

func (n *fakeNode) set(f func(*fakeNode)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	f(n)
}

func heightOf(hash string) int64 {
	var h int64
	fmt.Sscanf(strings.TrimPrefix(hash, "h"), "%d", &h)
	return h
}

func (n *fakeNode) serve(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	n.mu.Lock()
	tip, script, fail, empty := n.tip, n.script, n.fail[req.Method], n.empty
	n.mu.Unlock()
	str := func(i int) string {
		var s string
		if i < len(req.Params) {
			json.Unmarshal(req.Params[i], &s)
		}
		return s
	}
	var res any
	switch req.Method {
	case "getbestblockhash":
		res = fmt.Sprintf("h%d", tip)
	case "getblockchaininfo":
		res = map[string]any{"chain": "main", "blocks": tip, "bestblockhash": fmt.Sprintf("h%d", tip), "difficulty": 5.5}
	case "getmininginfo":
		res = map[string]any{"networkhashps": 1e18}
	case "getmempoolinfo":
		res = map[string]any{"size": 12, "bytes": 3400}
	case "getblockheader":
		h := heightOf(str(0))
		res = map[string]any{"hash": str(0), "height": h, "time": 1_700_000_000 + h*600, "difficulty": 5.5,
			"previousblockhash": fmt.Sprintf("h%d", h-1), "confirmations": tip - h + 1}
	case "getblockhash":
		var h int64
		json.Unmarshal(req.Params[0], &h)
		res = fmt.Sprintf("h%d", h)
	case "getblock":
		h := heightOf(str(0))
		var verbosity int
		json.Unmarshal(req.Params[1], &verbosity)
		coinbase := hex.EncodeToString([]byte(script))
		if verbosity >= 2 {
			res = map[string]any{"tx": []any{map[string]any{
				"vin":  []any{map[string]any{"coinbase": coinbase}},
				"vout": []any{map[string]any{"value": 3.125, "n": 0}},
			}}}
		} else {
			res = map[string]any{"hash": str(0), "height": h, "time": 1_700_000_000 + h*600, "difficulty": 5.5,
				"previousblockhash": fmt.Sprintf("h%d", h-1), "tx": []string{"tx" + str(0)}}
		}
	case "getrawtransaction":
		vout := []any{map[string]any{"value": 3.125}}
		if empty {
			vout = nil
		}
		res = map[string]any{"vin": []any{map[string]any{"coinbase": hex.EncodeToString([]byte(script))}}, "vout": vout}
	case "getblocktemplate":
		res = map[string]any{"coinbasevalue": 312500000}
	default:
		fail = true
	}
	w.Header().Set("Content-Type", "application/json")
	if fail {
		json.NewEncoder(w).Encode(map[string]any{"result": nil, "error": map[string]any{"code": -1, "message": "refused"}, "id": 1})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"result": res, "error": nil, "id": 1})
}

// nodeConf writes a pool conf pointing at the node.
func (n *fakeNode) nodeConf(t *testing.T, dir string, extra string) string {
	t.Helper()
	conf := filepath.Join(dir, "pool.conf")
	body := fmt.Sprintf(`{"btcd":[{"url":%q,"auth":"u","pass":"p"}],"btcsig":"/mine/","zmqblock":"tcp://127.0.0.1:1"%s}`, n.srv.URL, extra)
	if err := os.WriteFile(conf, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return conf
}

func openNodeApp(t *testing.T, n *fakeNode, mod func(*Config)) (*App, string) {
	t.Helper()
	tr, dir := tree(t, true)
	cfg := Config{Root: dir, Conf: n.nodeConf(t, dir, ""), LogPath: tr.LogPath, Memory: true,
		Now: func() time.Time { return fixturegen.FixtureStart.Add(41 * time.Minute) }, Log: log.New(io.Discard, "", 0),
		Poll: 20 * time.Millisecond, StatsEvery: 50 * time.Millisecond, RPCEvery: 50 * time.Millisecond, OrphanEvery: 1}
	if mod != nil {
		mod(&cfg)
	}
	a, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, dir
}

func TestNodeRefreshAndEnrich(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	if a.node == nil || a.zmqEP == "" {
		t.Fatalf("node %v zmq %q not loaded from the conf", a.node, a.zmqEP)
	}
	ctx := context.Background()
	a.RefreshNode(ctx)
	if !a.net.RPCOK || a.net.Tip != 1000 || a.net.NetHashrate == 0 || a.net.MempoolTx != 12 || a.net.TipTime.IsZero() {
		t.Fatalf("network info %+v", a.net)
	}
	if _, ok := a.refreshTip(ctx); ok {
		t.Fatal("first tip must not announce")
	}
	n.set(func(n *fakeNode) { n.tip = 1001 })
	a.RefreshNode(ctx)
	if m, ok := a.refreshTip(ctx); !ok || m.Height != 1001 || m.Gap == 0 {
		t.Fatalf("tip announcement %+v %v", m, ok)
	}
	a.refreshRecent(ctx)
	a.prop = true
	a.refreshCoinbase(ctx)
	if a.coinbase != 312500000 {
		t.Fatalf("coinbase %d", a.coinbase)
	}
	n.set(func(n *fakeNode) { n.fail["getblocktemplate"] = true })
	a.refreshCoinbase(ctx)

	// Rewards come from the node for blocks it says are ours.
	a.enrichMissing(ctx, 100)
	if !a.RewardsComplete() {
		t.Fatal("rewards not filled")
	}
	a.checkOrphans(ctx, 100)
	a.Maintain(ctx)

	// A competitor's block is neither enriched nor kept.
	n.set(func(n *fakeNode) { n.script = "/other/" })
	if err := a.enrich(a.index().Snapshot().Blocks[0].Height); err != nil {
		t.Fatal(err)
	}
	// The chain cannot be read: the owner is not confirmed.
	n.set(func(n *fakeNode) { n.script = "/mine/"; n.fail["getblockhash"] = true })
	if err := a.enrich(a.index().Snapshot().Blocks[0].Height); err == nil {
		t.Fatal("unconfirmed owner accepted")
	}
	if a.recordedHash(1) != "" {
		t.Fatal("hash for an unknown height")
	}
}

func TestNodeDownAndPartialFailures(t *testing.T) {
	n := newFakeNode(t)
	a, _ := openNodeApp(t, n, nil)
	ctx := context.Background()
	// Each optional query failing leaves the rest of the picture intact.
	n.set(func(n *fakeNode) {
		n.fail["getblockchaininfo"], n.fail["getmininginfo"], n.fail["getmempoolinfo"] = true, true, true
	})
	a.RefreshNode(ctx)
	if !a.net.RPCOK || a.net.Tip != 0 {
		t.Fatalf("%+v", a.net)
	}
	// The tip's header is unreadable.
	n.set(func(n *fakeNode) { n.fail = map[string]bool{"getblockheader": true} })
	a.RefreshNode(ctx)
	if !a.net.TipTime.IsZero() {
		t.Fatal("tip time without a header")
	}
	a.refreshTip(ctx)
	a.refreshRecent(ctx)
	// Node gone entirely.
	n.srv.Close()
	a.RefreshNode(ctx)
	if a.net.RPCOK {
		t.Fatal("RPC reported up with the node gone")
	}
	a.Maintain(ctx)
	a.net.TipHash = ""
	a.refreshRecent(ctx)
}

func TestNodeLessAppSkipsNodeWork(t *testing.T) {
	a := open(t, func() string { _, d := tree(t, false); return d }())
	ctx := context.Background()
	a.RefreshNode(ctx)
	a.Maintain(ctx)
	a.refreshCoinbase(ctx)
	if _, ok := a.refreshTip(ctx); ok {
		t.Fatal("tip without a node")
	}
	a.refreshRecent(ctx)
}

// collect gathers what Run sends.
type collect struct {
	mu   sync.Mutex
	msgs []tea.Msg
}

func (c *collect) send(m tea.Msg) {
	c.mu.Lock()
	c.msgs = append(c.msgs, m)
	c.mu.Unlock()
}

func (c *collect) snapshot() []tea.Msg {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]tea.Msg(nil), c.msgs...)
}

func TestRunLoopsWithNodeAndBackgroundCatchUp(t *testing.T) {
	n := newFakeNode(t)
	cache := t.TempDir()
	a, dir := openNodeApp(t, n, func(c *Config) { c.Memory = false; c.CacheDir = cache; c.Background = true })
	ctx, cancel := context.WithCancel(context.Background())
	var c collect
	done := make(chan struct{})
	go func() { a.Run(ctx, c.send); close(done) }()
	// A new block in the log while running.
	deadline := time.Now().Add(20 * time.Second)
	for a.catching.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	g := fixturegen.New(31, fixturegen.FixtureStart.Add(2*time.Hour))
	appendLog(t, filepath.Join(dir, "logs", "cashstratum.log"), g.BlockCluster(950001, fixturegen.FullWorker(1, 0), "SV1"))
	for time.Now().Before(deadline) && count[ui.SnapshotMsg](c.snapshot()) < 3 {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	cancel()
	<-done
	if count[ui.SnapshotMsg](c.snapshot()) == 0 {
		t.Fatal("Run sent no snapshots")
	}
	if a.IndexInfo().Mode != poolindex.ModeWriter {
		t.Fatalf("index mode %v after the catch-up", a.IndexInfo().Mode)
	}
}

func TestHasBlockAndDeliver(t *testing.T) {
	if hasBlock([]tea.Msg{ui.SnapshotMsg{}}) {
		t.Fatal("snapshot is not a block")
	}
	if !hasBlock([]tea.Msg{ui.SnapshotMsg{}, ui.BlockUpdateMsg{}}) {
		t.Fatal("block update missed")
	}
	if !hasBlock([]tea.Msg{ui.BlockFoundMsg{}}) {
		t.Fatal("block found missed")
	}
	var c collect
	got := make(chan tea.Msg, 4)
	Deliver([]tea.Msg{ui.SnapshotMsg{}, cmdMsg{cmd: func() tea.Msg { return ui.BlockFoundMsg{} }}}, func(m tea.Msg) { c.send(m); got <- m })
	<-got
	<-got
	if len(c.snapshot()) != 2 {
		t.Fatalf("delivered %d", len(c.snapshot()))
	}
}
