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
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
)

// covProv is a Provider over fixed data.
type covProv struct {
	snap  Snapshot
	drill DrillDown
	err   error
}

func (p covProv) Snapshot() Snapshot { return p.snap }
func (p covProv) DrillDown(h int) (DrillDown, error) {
	d := p.drill
	d.Height = h
	return d, p.err
}

const covAddr = "bitcoincash:qqcovaddr0000000000000000000000000000aa"

func covSnapshot() Snapshot {
	live := WorkerRow{Name: covAddr + ".rig1", Address: covAddr, UserAgent: "bmminer/2.0", Hashrate1m: 2e12, Hashrate5m: 2e12, Hashrate1h: 2e12, Hashrate1d: 2e12,
		Diff: 4096, BestShare: 3e9, LastShare: covNow.Add(-4 * time.Second), Connected: covNow.Add(-2 * time.Hour)}
	off := WorkerRow{Name: covAddr + ".rig2", Address: covAddr, Disconnected: covNow.Add(-time.Hour), Connected: covNow.Add(-3 * time.Hour)}
	var feed []FeedRow
	for i := 0; i < 40; i++ {
		feed = append(feed, FeedRow{Time: covNow.Add(time.Duration(i-40) * time.Second), Style: "SHARE", Text: "share " + itoa(i), Colour: i})
	}
	return Snapshot{
		Taken: covNow,
		Pool: PoolCard{Hashrate1m: 2e12, Hashrate5m: 2e12, Hashrate15m: 2e12, Hashrate1h: 2e12, Users: 1, Workers: 2, Idle: 0, Accepted: 4e11,
			NetworkDiff: 1e14, BestShare: 3e9, Height: 900001, LastBlock: covNow.Add(-5 * time.Hour), Runtime: 48 * time.Hour, SPS1m: 2.5},
		Workers: []WorkerRow{live, off},
		Blocks: []BlockRow{
			{Height: 900000, Hash: "00000000000000000000000000000000000000000000000000000000deadbeef", Finder: covAddr + ".rig1", Proto: "v1", Time: covNow.Add(-5 * time.Hour),
				Luck: 80, LuckOK: true, FinderLuck: 40, FinderLuckOK: true, Status: BlockConfirmed, Confirmations: 12, Reward: 312500000},
			{Height: 899990, Finder: "other.rig", Time: covNow.Add(-9 * time.Hour), Status: BlockOrphaned},
			{Height: 899980, Time: covNow.Add(-12 * time.Hour), Status: BlockPending},
		},
		Feed: feed,
		Network: NetworkInfo{Chain: "main", Tip: 900000, TipHash: "00000000000000000000000000000000000000000000000000000000cafe", TipTime: covNow.Add(-3 * time.Minute),
			Difficulty: 1e14, PrevDifficulty: 9e13, NetHashrate: 7e17, MempoolTx: 120, MempoolBytes: 80000, RPCLatency: 12 * time.Millisecond, RPCOK: true,
			LastNetBlock: covNow.Add(-3 * time.Minute), DiffSeries: []float64{1, 2, 3},
			Recent: []NetBlockRow{{Height: 900000, Time: covNow.Add(-3 * time.Minute), Interval: 9 * time.Minute, Pool: "Foo", Tag: "/foo/"}, {Height: 899999, Time: covNow.Add(-12 * time.Minute)}}},
		Hashrates: []float64{1, 2, 3, 4, 5, 6},
		Round: RoundInfo{Height: 900001, Total: 4e11, Miners: []RoundMiner{
			{Address: covAddr, Diff: 3e11, Pct: 75, OwnLuck: 0.3, OwnLuckOK: true, Best: 3e9, BestOfNet: 0.003},
			{Address: "bitcoincash:qqsecond", Diff: 1e11, Pct: 25},
		}},
	}
}

func covModel(t *testing.T, caps termcap.Caps, snap Snapshot) *Model {
	t.Helper()
	m := New(covProv{snap: snap, drill: DrillDown{NetworkDiff: 1e14, Jobs: []DrillJob{{ID: "j1", Shares: []DrillShare{
		{Time: covNow, Worker: covAddr + ".rig1", Agent: "bmminer", Diff: 4096, SDiff: 5000, Result: true},
		{Time: covNow, Worker: "w", Diff: 4096, SDiff: 1, Result: false, Error: "stale"},
		{Time: covNow, Worker: "w", Diff: 4096, SDiff: 1, Result: false},
		{Time: covNow, Worker: "w", Diff: 4096, SDiff: 2e14, Result: true, Winning: true},
	}}}}},
		Options{Caps: caps, Now: func() time.Time { return covNow }, PollInterval: time.Second})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return m
}

func covCaps(noColor, ascii bool) termcap.Caps {
	c := termcap.Caps{NoColor: noColor}
	if ascii {
		c.Glyphs = termcap.ASCII
	}
	return c
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "shift+tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "pgdown":
			msg = tea.KeyPressMsg{Code: tea.KeyPgDown}
		case "pgup":
			msg = tea.KeyPressMsg{Code: tea.KeyPgUp}
		case "home":
			msg = tea.KeyPressMsg{Code: tea.KeyHome}
		case "end":
			msg = tea.KeyPressMsg{Code: tea.KeyEnd}
		default:
			r := []rune(k)
			msg = tea.KeyPressMsg{Code: r[0], Text: k}
		}
		_, cmd := m.Update(msg)
		runCmd(m, cmd)
	}
}

// runCmd feeds the messages of commands that finish at once back to the
// model; timers and the quit command are skipped.
func runCmd(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(20 * time.Millisecond):
		return
	}
	switch v := msg.(type) {
	case nil, tea.QuitMsg:
	case tea.BatchMsg:
		for _, c := range v {
			runCmd(m, c)
		}
	case DrillDownMsg, SnapshotMsg:
		_, next := m.Update(v)
		runCmd(m, next)
	}
}

func screen(m *Model) string { return ansi.Strip(m.Render()) }

func TestModelInitAndPoll(t *testing.T) {
	m := covModel(t, covCaps(false, false), covSnapshot())
	if m.Init() == nil {
		t.Fatal("Init returns the tick and poll commands")
	}
	if m.Tab() != TabDashboard {
		t.Fatal("starts on the dashboard")
	}
	_, cmd := m.Update(pollMsg{})
	if msg, ok := cmd().(SnapshotMsg); !ok || len(msg.Snapshot.Workers) != 2 {
		t.Fatalf("poll yields a snapshot: %#v", msg)
	}
	noPoll := New(nil, Options{})
	if noPoll.pollAfter() != nil {
		t.Error("no provider means no polling")
	}
	if got := noPoll.Render(); got != "" {
		t.Errorf("no size yet: %q", got)
	}
}

func TestModelTabNavigation(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	for i, k := range []string{"2", "3", "4", "5", "1"} {
		press(m, k)
		if want := []Tab{TabWorkers, TabBlocks, TabFeed, TabNetwork, TabDashboard}[i]; m.Tab() != want {
			t.Errorf("key %s: tab %v", k, m.Tab())
		}
	}
	press(m, "tab")
	press(m, "right")
	press(m, "l")
	if m.Tab() != TabFeed {
		t.Errorf("forward: %v", m.Tab())
	}
	press(m, "shift+tab")
	press(m, "left")
	press(m, "h")
	if m.Tab() != TabDashboard {
		t.Errorf("backward: %v", m.Tab())
	}
	press(m, "shift+tab")
	if m.Tab() != TabNetwork {
		t.Errorf("wrap: %v", m.Tab())
	}
}

func TestModelSelectionMovesAndClamps(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "3")
	press(m, "down", "j")
	if m.sel[TabBlocks] != 2 {
		t.Errorf("down: %d", m.sel[TabBlocks])
	}
	press(m, "down") // clamps at the last row
	if m.sel[TabBlocks] != 2 {
		t.Errorf("clamp: %d", m.sel[TabBlocks])
	}
	press(m, "up", "k")
	press(m, "up")
	if m.sel[TabBlocks] != 0 {
		t.Errorf("up: %d", m.sel[TabBlocks])
	}
	press(m, "pgdown")
	if m.sel[TabBlocks] != 2 {
		t.Errorf("pgdown: %d", m.sel[TabBlocks])
	}
	press(m, "pgup")
	press(m, "end")
	press(m, "home")
	press(m, "G", "g")
	if m.sel[TabBlocks] != 0 {
		t.Errorf("home: %d", m.sel[TabBlocks])
	}

	// The dashboard cursor starts only after the first move.
	press(m, "1")
	if m.dashPick {
		t.Error("no pick yet")
	}
	press(m, "j")
	if !m.dashPick || m.sel[TabDashboard] != 1 {
		t.Errorf("dash pick %v %d", m.dashPick, m.sel[TabDashboard])
	}

	// An empty tab has no rows to move over.
	e := covModel(t, covCaps(true, false), Snapshot{})
	press(e, "3", "j", "k")
	if e.sel[TabBlocks] != 0 {
		t.Error("empty blocks")
	}
	press(e, "5", "j")
	if e.sel[TabNetwork] != 0 {
		t.Error("network has no rows")
	}
}

func TestModelFeedScroll(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "4")
	press(m, "up", "pgup")
	if m.feedOffset != 11 {
		t.Errorf("scrolled up: %d", m.feedOffset)
	}
	press(m, "pgup", "pgup", "pgup", "pgup", "pgup") // clamped at the oldest row
	if m.feedOffset != len(m.snap.Feed)-1 {
		t.Errorf("clamp: %d", m.feedOffset)
	}
	if !strings.Contains(screen(m), "paused") {
		t.Error("scrolled feed says paused")
	}
	press(m, "G")
	if m.feedOffset != 0 {
		t.Errorf("follow: %d", m.feedOffset)
	}
	press(m, "j") // below the newest stays at 0
	if m.feedOffset != 0 {
		t.Error("floor")
	}
	e := covModel(t, covCaps(true, false), Snapshot{})
	press(e, "4", "k")
	if e.feedOffset != 0 || !strings.Contains(screen(e), "No events yet") {
		t.Error("empty feed")
	}
}

func TestModelRainToggleAndMissingBuild(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "4", "r")
	if !m.rain || !strings.Contains(screen(m), "Share rain") {
		t.Error("rain on")
	}
	press(m, "r")
	if m.rain {
		t.Error("rain off")
	}
	press(m, "2", "r") // not on the feed tab: ignored
	if m.rain {
		t.Error("rain only on feed")
	}
	saved := shareRain
	t.Cleanup(func() { shareRain = saved })
	shareRain = nil
	press(m, "4", "r")
	if m.rain || !strings.Contains(screen(m), "share rain is not available") {
		t.Error("missing rain build is reported")
	}
}

func TestModelWorkersOffToggleAndEnter(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "2")
	if strings.Contains(screen(m), "rig2") {
		t.Error("off worker hidden")
	}
	press(m, "o")
	if !m.showOff || !strings.Contains(screen(m), "rig2") {
		t.Error("off worker shown")
	}
	press(m, "j", "o") // selection is clamped to the shorter list
	if m.sel[TabWorkers] != 0 {
		t.Errorf("selection clamp: %d", m.sel[TabWorkers])
	}
	press(m, "enter")
	if m.page == nil || m.page.Title() != "address" {
		t.Fatal("enter opens the address page")
	}
	press(m, "esc")
	if m.page != nil {
		t.Error("esc closes the page")
	}
	// A worker without an address opens nothing.
	m.snap.Workers = []WorkerRow{{Name: "x", Hashrate1m: 1e12, Hashrate5m: 1e12, LastShare: covNow, Connected: covNow.Add(-time.Hour)}}
	press(m, "enter")
	if m.page != nil {
		t.Error("no address, no page")
	}
}

func TestModelDashboardEnter(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "enter") // no pick yet
	if m.page != nil {
		t.Error("no page before a pick")
	}
	press(m, "j", "k", "enter")
	if m.page == nil {
		t.Fatal("pick then enter opens the miner")
	}
	press(m, "backspace")
	if m.page != nil {
		t.Error("backspace closes")
	}
	m.snap.Round.Miners[0].Address = ""
	press(m, "enter")
	if m.page != nil {
		t.Error("addressless miner")
	}
	m.sel[TabDashboard] = 99
	press(m, "enter")
	if m.page != nil {
		t.Error("selection out of range")
	}
}

func TestModelBlocksDrillDown(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "3", "enter")
	if m.page == nil || m.page.Title() != "height 900000" {
		t.Fatalf("drill page: %v", m.page)
	}
	out := screen(m)
	for _, want := range []string{"job j1", "WIN", "winning", "sharelog dir"} {
		if !strings.Contains(out, want) {
			t.Errorf("drill missing %q:\n%s", want, out)
		}
	}
	press(m, "j", "down", "pgdown", "k", "up", "pgup", "g", "home")
	if p := m.page.(*drillPage); p.scroll != 0 {
		t.Errorf("scroll %d", p.scroll)
	}
	press(m, "esc")
	m.snap.Blocks = nil
	press(m, "enter") // no blocks: nothing opens
	if m.page != nil {
		t.Error("no block to open")
	}
}

func TestDrillPageStates(t *testing.T) {
	ctx := covCtx(&Snapshot{}, false)
	p := &drillPage{height: 5}
	if out := plain(p.Render(ctx, 100, 20)); !strings.Contains(out, "reading sharelog") {
		t.Errorf("loading: %s", out)
	}
	p.Update(DrillDownMsg{Height: 6, Data: DrillDown{}}, ctx) // another height: ignored
	if p.data != nil {
		t.Error("foreign height accepted")
	}
	p.Update(DrillDownMsg{Height: 5, Err: errors.New("boom")}, ctx)
	if out := plain(p.Render(ctx, 100, 20)); !strings.Contains(out, "cannot read sharelog: boom") {
		t.Errorf("error: %s", out)
	}
	p.Update(DrillDownMsg{Height: 5, Data: DrillDown{NetworkDiff: 1e12}}, ctx)
	if out := plain(p.Render(ctx, 100, 20)); !strings.Contains(out, "No sharelog for this height") {
		t.Errorf("empty: %s", out)
	}
}

func TestAddressViewKeysAndStates(t *testing.T) {
	snap := covSnapshot()
	ctx := covCtx(&snap, false)
	v := &addressView{addr: covAddr}
	for _, k := range []string{"j", "down", "pgdown", "k", "up", "pgup", "g", "home", "end", "G", "k"} {
		r := []rune(k)
		msg := tea.KeyPressMsg{Code: r[0], Text: k}
		switch k {
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "pgdown":
			msg = tea.KeyPressMsg{Code: tea.KeyPgDown}
		case "pgup":
			msg = tea.KeyPressMsg{Code: tea.KeyPgUp}
		case "home":
			msg = tea.KeyPressMsg{Code: tea.KeyHome}
		case "end":
			msg = tea.KeyPressMsg{Code: tea.KeyEnd}
		}
		v.Update(msg, ctx)
	}
	if v.sel != 1<<30-1 {
		t.Errorf("sel after the sequence: %d", v.sel)
	}
	v.Update(tea.KeyPressMsg{Code: tea.KeyHome}, ctx)
	if v.sel != 0 {
		t.Errorf("home: %d", v.sel)
	}
	v.Update(tea.WindowSizeMsg{}, ctx) // not a key: no change

	// A rig with no connected workers and a worker whose sharelog time wins.
	empty := covCtx(&Snapshot{Pool: PoolCard{NetworkDiff: 1e12}}, true)
	if out := plain((&addressView{addr: covAddr}).Render(empty, 120, 30)); !strings.Contains(out, "No connected workers") {
		t.Errorf("no workers: %s", out)
	}

	prov := addrProv{d: AddressData{
		Height: 900001, Work: 1e10, LogShares: true,
		LastShare: map[string]time.Time{covAddr + ".rig1": covNow.Add(-time.Second)},
	}}
	// Many submits, one of them rejected with no reason, one with a reason.
	for i := 0; i < 30; i++ {
		prov.d.Submits = append(prov.d.Submits, addrShare(covAddr, covAddr+".rig1", covNow, 4096, 5000, i%7 != 3, map[bool]string{true: "stale", false: ""}[i%2 == 0]))
	}
	prov.d.Submits[0].CreateDate = "bad"
	ctx2 := covCtx(&snap, false)
	ctx2.Provider = prov
	view := &addressView{addr: covAddr, sel: 5}
	view.Render(ctx2, 140, 24)
	view.sel = 0
	out := plain(view.Render(ctx2, 140, 70))
	for _, want := range []string{"Live submits", "accepted", "rejected", "stale"} {
		if !strings.Contains(out, want) {
			t.Errorf("submits missing %q:\n%s", want, out)
		}
	}
	// Logs present but no lines at this height.
	prov.d.Submits = nil
	ctx2.Provider = prov
	if out := plain(view.Render(ctx2, 140, 24)); !strings.Contains(out, "No sharelog lines for this address") {
		t.Errorf("no submits: %s", out)
	}
	_ = poolfmt.Share{}
}

func TestMinerSectionVariants(t *testing.T) {
	snap := covSnapshot()
	// More blocks than maxFinderRows.
	for i := 0; i < 8; i++ {
		snap.Blocks = append(snap.Blocks, BlockRow{Height: 800000 + i, Finder: covAddr + ".rigX", FinderLuck: float64(i), FinderLuckOK: i%2 == 0})
	}
	ctx := covCtx(&snap, false)
	out := plain(minerSection(ctx, covAddr))
	for _, want := range []string{"own effort this round", "round best share", "median finder effort", "more"} {
		if !strings.Contains(out, want) {
			t.Errorf("solo miner missing %q:\n%s", want, out)
		}
	}
	snap.Flavour = poolfmt.FlavourCKPool
	ck := plain(minerSection(covCtx(&snap, false), covAddr))
	if !strings.Contains(ck, "blocks found") || strings.Contains(ck, "own effort") {
		t.Errorf("ckpool miner section: %s", ck)
	}
	snap.Flavour = poolfmt.FlavourCashStratum
	snap.Prop = PropInfo{On: true, Reward: 312500000, MinersPot: 300000000, MinersPotBP: 9600}
	pr := plain(minerSection(covCtx(&snap, false), covAddr))
	if !strings.Contains(pr, "blocks found") || strings.Contains(pr, "median finder effort") {
		t.Errorf("prop miner section: %s", pr)
	}
	// An address that is not in the round has dashes.
	if out := plain(minerSection(covCtx(&snap, false), "bitcoincash:qqnobody")); !strings.Contains(out, "-") {
		t.Errorf("unknown miner: %s", out)
	}
}
