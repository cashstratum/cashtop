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
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
)

func TestModelUpdateMessages(t *testing.T) {
	m := covModel(t, covCaps(false, false), covSnapshot())

	// A second size message is debounced and only the newest one applies.
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if cmd == nil || m.width != 120 {
		t.Fatal("resize is deferred")
	}
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 28})
	m.Update(resizeMsg{seq: 1}) // superseded
	if m.width != 120 {
		t.Error("stale resize applied")
	}
	m.Update(resizeMsg{seq: m.resizeSeq})
	if m.width != 90 || m.height != 28 {
		t.Errorf("size %dx%d", m.width, m.height)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Update(resizeMsg{seq: m.resizeSeq})

	m.Update(tickMsg(covNow))
	if m.frame != 1 {
		t.Errorf("frame %d", m.frame)
	}

	// A snapshot without a feed keeps the feed already shown.
	feedLen := len(m.snap.Feed)
	next := covSnapshot()
	next.Feed = nil
	m.Update(SnapshotMsg{Snapshot: next})
	if len(m.snap.Feed) != feedLen {
		t.Errorf("feed lost: %d", len(m.snap.Feed))
	}
	next.Feed = []FeedRow{{Text: "own"}}
	m.Update(SnapshotMsg{Snapshot: next})
	if len(m.snap.Feed) != 1 {
		t.Error("a snapshot feed replaces the old one")
	}

	// Feed rows append, cap at maxFeedRows and keep a paused view in place.
	m.feedOffset = 3
	rows := make([]FeedRow, maxFeedRows+10)
	m.Update(FeedRowsMsg{Rows: rows})
	if len(m.snap.Feed) != maxFeedRows || m.feedOffset != 3+len(rows) {
		t.Errorf("feed %d offset %d", len(m.snap.Feed), m.feedOffset)
	}

	// Block messages.
	blk := BlockRow{Height: 900002, Time: covNow, Status: BlockPending}
	m.Update(BlockFoundMsg{Block: blk, Replay: true})
	if m.snap.Blocks[0].Height == 900002 {
		t.Error("replays are not recorded")
	}
	m.Update(BlockFoundMsg{Block: blk})
	if m.snap.Blocks[0].Height != 900002 || !m.snap.Pool.LastBlock.Equal(covNow) {
		t.Error("new block prepended")
	}
	n := len(m.snap.Blocks)
	m.Update(BlockFoundMsg{Block: blk})
	if len(m.snap.Blocks) != n {
		t.Error("duplicate block")
	}
	m.Update(BlockUpdateMsg{Height: 900002, Luck: 12.5, Hash: "abcd"})
	if b := m.snap.Blocks[0]; b.Luck != 12.5 || !b.LuckOK || b.Hash != "abcd" {
		t.Errorf("update %+v", b)
	}
	m.Update(BlockUpdateMsg{Height: 900002})
	m.Update(BlockUpdateMsg{Height: 1, Luck: 5})
	if m.snap.Blocks[0].Luck != 12.5 {
		t.Error("empty or foreign updates change nothing")
	}

	// ctrl+c quits, ctrl+l repaints.
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c quits")
	}
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Error("ctrl+l clears the screen")
	}
	// The celebration started above swallows plain keys, so q is tried on a fresh model.
	_, cmd = covModel(t, covCaps(false, false), covSnapshot()).Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("q quits")
	}
}

func TestModelNetworkBlockBannerAndOverlayTakeover(t *testing.T) {
	m := covModel(t, covCaps(false, false), covSnapshot())
	m.Update(NetworkBlockMsg{Height: 900003, Time: covNow, Diff: 1.1e14, PrevDiff: 1e14, Gap: 4 * time.Minute})
	if out := screen(m); !strings.Contains(out, "NEW BLOCK 900003") {
		t.Errorf("banner missing:\n%s", out)
	}

	// A pool block starts the celebration, which swallows keys and network blocks.
	c := covModel(t, covCaps(false, false), covSnapshot())
	c.Update(BlockFoundMsg{Block: BlockRow{Height: 900010, Finder: covAddr + ".rig1", Status: BlockPending}})
	celeb := false
	for _, ov := range c.overlays {
		celeb = celeb || ov.Active()
	}
	if !celeb {
		t.Fatal("celebration should be active")
	}
	c.Update(NetworkBlockMsg{Height: 5})
	if !c.netSeen.IsZero() {
		t.Error("network block during a takeover is ignored")
	}
	press(c, "5")
	if c.Tab() != TabDashboard {
		t.Error("keys go to the overlay while it is active")
	}
	if out := screen(c); !strings.Contains(out, "BLOCK FOUND") {
		t.Errorf("celebration render:\n%s", out)
	}
}

func TestModelHelpScreen(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "?")
	if !m.help {
		t.Fatal("help opens")
	}
	press(m, "j", "down", "pgdown")
	if m.helpOff != 12 {
		t.Errorf("scrolled: %d", m.helpOff)
	}
	press(m, "k", "up", "pgup", "pgup")
	if m.helpOff != 0 {
		t.Errorf("up clamps at 0: %d", m.helpOff)
	}
	press(m, "G")
	if m.helpOff != 1<<20 {
		t.Error("G scrolls to the end")
	}
	if !strings.Contains(screen(m), "Help") {
		t.Error("help renders")
	}
	press(m, "g")
	press(m, "end")
	press(m, "home")
	press(m, "x") // unknown key: ignored
	press(m, "esc")
	for _, k := range []string{"?", "esc", "q", "enter"} {
		press(m, "?")
		press(m, k)
		if m.help || m.helpOff != 0 {
			t.Errorf("%s closes help", k)
		}
	}
}

func TestModelSearchPromptFooters(t *testing.T) {
	m := covModel(t, covCaps(false, false), covSnapshot())
	press(m, "/")
	press(m, "9", "0", "0", "0", "0", "0")
	if out := screen(m); !strings.Contains(out, "height, address or worker") || !strings.Contains(out, "900000") {
		t.Errorf("search footer:\n%s", out)
	}
	press(m, "enter")
	if m.page == nil || m.Tab() != TabBlocks {
		t.Error("search jumps to the height")
	}
	press(m, "esc")
	press(m, ":")
	if out := screen(m); !strings.Contains(out, "test-celebrate") {
		t.Errorf("command footer:\n%s", out)
	}
	press(m, "n", "o", "enter")
	if out := screen(m); !strings.Contains(out, "unknown command :no") {
		t.Errorf("status footer:\n%s", out)
	}
	press(m, "j") // any key clears the status
	if m.status != "" {
		t.Error("status cleared")
	}
	press(m, "/")
	press(m, "esc")
	if m.searching {
		t.Error("esc closes the prompt")
	}
}

func TestModelRendersEveryTabAndMode(t *testing.T) {
	ck := covSnapshot()
	ck.Flavour = poolfmt.FlavourCKPool
	prop := covSnapshot()
	prop.Prop = PropInfo{On: true, Reward: 312500000, MinersPot: 300000000, MinersPotBP: 9600, FinderBonus: 1000, MinersShown: 2}
	prop.Round.Miners[0].EstSats, prop.Round.Miners[0].Eligible = 200000000, true
	stale := covSnapshot()
	stale.Pool.Stale = true
	stale.Pool.StaleReason = "log idle"
	stale.Pool.LastActivity = covNow.Add(-time.Hour)
	indexed := covSnapshot()
	indexed.IndexStatus = "index 40%"
	empty := Snapshot{}

	cases := []struct {
		name  string
		snap  Snapshot
		color bool
		ascii bool
	}{
		{"cashstratum utf8", covSnapshot(), true, false},
		{"cashstratum mono", covSnapshot(), false, false},
		{"cashstratum ascii", covSnapshot(), false, true},
		{"ckpool", ck, true, false},
		{"prop", prop, true, false},
		{"stale", stale, true, false},
		{"index status", indexed, true, false},
		{"empty", empty, true, false},
	}
	sizes := [][2]int{{80, 24}, {120, 36}, {200, 60}}
	for _, tc := range cases {
		for _, sz := range sizes {
			m := covModel(t, covCaps(!tc.color, tc.ascii), tc.snap)
			m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			m.Update(resizeMsg{seq: m.resizeSeq})
			m.Update(NetworkBlockMsg{Height: 5, Time: covNow, Diff: 1.1e14, PrevDiff: 1e14, Gap: time.Minute})
			for tab := TabDashboard; tab < numTabs; tab++ {
				press(m, string(rune('1'+tab)))
				press(m, "j")
				out := screen(m)
				if lines := strings.Split(out, "\n"); len(lines) != sz[1] {
					t.Errorf("%s %v tab %v: %d lines", tc.name, sz, tab, len(lines))
				}
				if tab == TabFeed {
					press(m, "r")
					m.Render()
					press(m, "r")
				}
			}
			press(m, "?")
			m.Render()
		}
	}

	ckm := covModel(t, covCaps(true, false), ck)
	if !strings.Contains(screen(ckm), "CKPool mode") {
		t.Error("ckpool footer tag")
	}
	im := covModel(t, covCaps(true, false), indexed)
	if !strings.Contains(screen(im), "index 40%") {
		t.Error("index status footer")
	}
	for _, tc := range []string{"2", "4"} {
		pm := covModel(t, covCaps(true, false), covSnapshot())
		press(pm, tc)
		if !strings.Contains(screen(pm), "o off workers") && tc == "2" {
			t.Error("workers footer hint")
		}
	}
}

func TestModelTooSmallAndView(t *testing.T) {
	m := covModel(t, covCaps(false, false), covSnapshot())
	for _, sz := range [][2]int{{79, 24}, {80, 23}, {10, 2}, {2, 1}, {10, 40}} {
		m.width, m.height = sz[0], sz[1]
		out := m.Render()
		if len(strings.Split(out, "\n")) != sz[1] {
			t.Errorf("%v: %d lines", sz, len(strings.Split(out, "\n")))
		}
	}
	m.width, m.height = 80, 23
	if !strings.Contains(screen(m), "terminal too small") {
		t.Error("message")
	}

	m.width, m.height = 120, 40
	v := m.View()
	if !v.AltScreen || v.BackgroundColor == nil {
		t.Error("colour view paints the background")
	}
	mono := covModel(t, covCaps(true, false), covSnapshot())
	if mono.View().BackgroundColor != nil {
		t.Error("no-colour view leaves the background alone")
	}
}

func TestModelPageForwardsMessages(t *testing.T) {
	m := covModel(t, covCaps(true, false), covSnapshot())
	press(m, "3", "enter")
	_, _ = m.Update(DrillDownMsg{Height: 900000, Data: DrillDown{NetworkDiff: 1e14}})
	if p := m.page.(*drillPage); p.data == nil {
		t.Error("the page receives non-key messages")
	}
	if !strings.Contains(screen(m), "height 900000") {
		t.Error("page tab in the header")
	}
}

func TestRenderFrameViewsAndErrors(t *testing.T) {
	prov := covProv{snap: covSnapshot(), drill: DrillDown{NetworkDiff: 1e14, Jobs: []DrillJob{{ID: "a", Shares: []DrillShare{{Time: covNow, Worker: "w", Diff: 1, SDiff: 1, Result: true}}}}}}
	opts := Options{Now: func() time.Time { return covNow }}
	for _, v := range Views {
		out, err := RenderFrame(prov, opts, v, 120, 36)
		if err != nil || strings.Count(out, "\n") != 35 {
			t.Errorf("%s: err=%v lines=%d", v, err, strings.Count(out, "\n")+1)
		}
	}
	if _, err := RenderFrame(nil, opts, "dashboard", 120, 36); err == nil {
		t.Error("nil provider")
	}
	if _, err := RenderFrame(prov, opts, "dashboard", 0, 36); err == nil {
		t.Error("zero width")
	}
	if _, err := RenderFrame(prov, opts, "bogus", 120, 36); err == nil || !strings.Contains(err.Error(), "unknown view") {
		t.Errorf("unknown view: %v", err)
	}
	// The default clock is the wall clock.
	if _, err := RenderFrame(prov, Options{}, "dashboard", 120, 36); err != nil {
		t.Error(err)
	}
	bare := covProv{}
	if _, err := RenderFrame(bare, opts, "address", 120, 36); err == nil {
		t.Error("address without workers")
	}
	if _, err := RenderFrame(bare, opts, "drilldown", 120, 36); err == nil {
		t.Error("drilldown without blocks")
	}
	if _, err := RenderFrame(bare, opts, "celebration", 120, 36); err != nil {
		t.Errorf("celebration without data: %v", err)
	}
	if _, err := ThemeNamed("mono"); err != nil {
		t.Error(err)
	}
	if _, err := ThemeNamed("neon"); err == nil {
		t.Error("unknown theme")
	}

	// settle copes with commands that return nothing or a batch.
	m := covModel(t, covCaps(true, false), covSnapshot())
	settle(m, nil)
	settle(m, func() tea.Msg { return nil })
	settle(m, tea.Batch(func() tea.Msg { return nil }, func() tea.Msg { return FeedRowsMsg{} }))

	if topAddress(nil) != "" || topAddress([]WorkerRow{{Name: "x"}}) != "" {
		t.Error("no addresses")
	}
	got := topAddress([]WorkerRow{
		{Address: "b", Hashrate1m: 1}, {Address: "a", Hashrate1m: 1}, {Address: "c", Hashrate1m: 5}, {Address: "d", Hashrate1m: 0},
	})
	if got != "c" {
		t.Errorf("fastest address: %q", got)
	}
	if got := topAddress([]WorkerRow{{Address: "b", Hashrate1m: 1}, {Address: "a", Hashrate1m: 1}}); got != "a" {
		t.Errorf("tie goes to the lower address: %q", got)
	}
}

func TestCelebrationSnapshotMerge(t *testing.T) {
	ctx := covCtx(&Snapshot{}, false)
	c := &celebration{}
	for _, f := range overlayFactories {
		if ov, ok := f(ctx).(*celebration); ok {
			c = ov
		}
	}
	c.Update(BlockFoundMsg{Block: BlockRow{Height: 77, Status: BlockPending}}, ctx)
	if !c.Active() {
		t.Fatal("active")
	}
	c.Update(SnapshotMsg{Snapshot: Snapshot{Blocks: []BlockRow{
		{Height: 1}, {Height: 77, Luck: 33, FinderLuck: 22, FinderLuckOK: true, Reward: 5, Hash: "hh"},
	}}}, ctx)
	if b := c.block; b.Luck != 33 || !b.LuckOK || b.FinderLuck != 22 || b.Reward != 5 || b.Hash != "hh" {
		t.Errorf("merged %+v", b)
	}
	c.Update(SnapshotMsg{Snapshot: Snapshot{Blocks: []BlockRow{{Height: 77}}}}, ctx) // nothing new to merge
	if c.block.Luck != 33 {
		t.Error("empty fields keep the old values")
	}
	if got := c.Render(ctx, 0, 10); got != "" {
		t.Error("zero width")
	}
	// A short, narrow screen still renders every line.
	if got := c.Render(ctx, 10, 3); len(strings.Split(got, "\n")) != 3 {
		t.Errorf("tiny render: %q", got)
	}
}
