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
	"math"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
)

var covNow = time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)

// covCtx is a plain (no colour) context over snap in UTF-8 or ASCII glyphs.
func covCtx(snap *Snapshot, ascii bool) *Context {
	caps := termcap.Caps{Glyphs: termcap.UTF8, NoColor: true}
	if ascii {
		caps.Glyphs = termcap.ASCII
	}
	if snap == nil {
		snap = &Snapshot{}
	}
	return &Context{Snap: snap, Now: covNow, Caps: caps, Theme: Mono(), sym: symbolsFor(caps)}
}

func TestFormatEdgeCases(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	str := map[string]string{
		"pct nan":      fmtPct(nan),
		"pct inf":      fmtPct(inf),
		"pct 1500":     fmtPct(1500),
		"pct 50":       fmtPct(50),
		"pct 5":        fmtPct(5),
		"pct 0.5":      fmtPct(0.5),
		"ofnet nan":    fmtOfNet(nan),
		"ofnet small":  fmtOfNet(0.0001),
		"ofnet 5000":   fmtOfNet(5000),
		"ofnet 50":     fmtOfNet(50),
		"ofnet 5":      fmtOfNet(5),
		"ofnet 0.5":    fmtOfNet(0.5),
		"sig tiny":     fmtSig(1e-20),
		"sig 0":        fmtSig(0),
		"sig big":      fmtSig(12),
		"int neg":      fmtInt(-1234567),
		"int pos":      fmtInt(1234567),
		"int small":    fmtInt(12),
		"dur neg":      fmtDur(-time.Second),
		"dur never":    fmtDur(time.Duration(math.MaxInt64)),
		"dur years":    fmtDur(400 * 24 * time.Hour),
		"dur days":     fmtDur(50 * time.Hour),
		"dur hours":    fmtDur(90 * time.Minute),
		"dur mins":     fmtDur(90 * time.Second),
		"dur secs":     fmtDur(5 * time.Second),
		"coarse small": fmtCoarse(5 * time.Second),
		"coarse mins":  fmtCoarse(5 * time.Minute),
		"coarse hours": fmtCoarse(5 * time.Hour),
		"ago zero":     ago(covNow, time.Time{}),
		"ago set":      ago(covNow, covNow.Add(-time.Minute)),
		"coarseAgo 0":  coarseAgo(covNow, time.Time{}),
		"coarseAgo":    coarseAgo(covNow, covNow.Add(-time.Hour)),
		"stamp zero":   fmtStamp(time.Time{}),
		"stamp":        fmtStamp(covNow),
		"bch zero":     fmtBCH(0),
		"bch":          fmtBCH(312500000),
		"hash zero":    fmtHash(0),
		"diff zero":    fmtDiff(0),
		"si zero":      fmtSI(0),
		"si huge":      fmtSI(5e30),
	}
	want := map[string]string{
		"pct nan": "-", "pct inf": "-", "pct 1500": "1500%", "pct 50": "50.0%", "pct 5": "5.00%", "pct 0.5": "0.500%",
		"ofnet nan": "-", "ofnet small": "<0.001%", "ofnet 5000": "5000%", "ofnet 50": "50.0%", "ofnet 5": "5.00%", "ofnet 0.5": "0.5%",
		"sig tiny": "0", "sig 0": "0", "sig big": "12.00",
		"int neg": "-1,234,567", "int pos": "1,234,567", "int small": "12",
		"dur neg": "0s", "dur never": "never", "dur years": "1y 35d", "dur days": "2d 2h", "dur hours": "1h 30m", "dur mins": "1m 30s", "dur secs": "5s",
		"coarse small": "<1m", "coarse mins": "5m", "coarse hours": "5h 0m",
		"ago zero": "-", "ago set": "1m 0s ago", "coarseAgo 0": "-", "coarseAgo": "1h 0m",
		"stamp zero": "-", "stamp": "2026-11-08 12:00", "bch zero": "-", "bch": "3.1250 BCH",
		"hash zero": "-", "diff zero": "-", "si zero": "0", "si huge": "5000000000Z",
	}
	for k, w := range want {
		if str[k] != w {
			t.Errorf("%s: got %q want %q", k, str[k], w)
		}
	}
	if fmtSig(nan) != "0" {
		t.Error("fmtSig NaN")
	}
}

func TestShortWorkerAndFit(t *testing.T) {
	long := "qq" + strings.Repeat("a", 40)
	if got := shortWorker(long+".rig1", "~"); !strings.HasSuffix(got, ".rig1") || !strings.Contains(got, "~") {
		t.Errorf("addr.rig: %q", got)
	}
	if got := shortWorker(strings.Repeat("x", 30), "~"); !strings.Contains(got, "~") {
		t.Errorf("long name: %q", got)
	}
	if got := shortWorker("short.rig", "~"); got != "short.rig" {
		t.Errorf("short: %q", got)
	}
	if fit("abc", 0) != "" || fit("abc", -1) != "" {
		t.Error("fit non-positive width")
	}
	if got := fit("abcdef", 3); got != "abc" {
		t.Errorf("fit truncate: %q", got)
	}
	if got := right("abcdef", 3); got != "abc" {
		t.Errorf("right overflow: %q", got)
	}
	if got := right("ab", 4); got != "  ab" {
		t.Errorf("right pad: %q", got)
	}
}

func TestLayoutHelpers(t *testing.T) {
	ctx := covCtx(nil, false)
	if box(ctx, "t", nil, 3, 5) != nil || box(ctx, "t", nil, 10, 1) != nil {
		t.Error("box too small must be nil")
	}
	// An untitled box and one whose title cannot fit both draw a plain top edge.
	for _, title := range []string{"", strings.Repeat("long", 10)} {
		b := box(ctx, title, []string{"x"}, 12, 4)
		if len(b) != 4 || ansi.StringWidth(b[0]) != 12 || !strings.HasPrefix(b[0], "┌─") || strings.Contains(b[0], "long") {
			t.Errorf("box %q: %q", title, b)
		}
	}
	if got := hjoin([]string{"ab", "cd"}, []string{"x"}); len(got) != 2 || got[1] != "cd  " && got[1] != "cd "+" " {
		t.Errorf("hjoin pads the shorter block: %q", got)
	}
	if got := hjoin(nil, []string{"x"}); len(got) != 1 {
		t.Errorf("hjoin empty block: %q", got)
	}
	// Columns that all have priority 0 can never be dropped.
	keep := fitColumns([]column{{width: 20}, {width: 20}}, 5)
	if !keep[0] || !keep[1] {
		t.Errorf("prio 0 columns dropped: %v", keep)
	}
	keep = fitColumns([]column{{width: 20}, {width: 20, prio: 2}}, 25)
	if !keep[0] || keep[1] {
		t.Errorf("low priority column kept: %v", keep)
	}
	if lo, hi := window(0, 5, 0); lo != 0 || hi != 0 {
		t.Error("window empty")
	}
	if lo, hi := window(5, 0, 0); lo != 0 || hi != 0 {
		t.Error("window zero height")
	}
	if lo, hi := window(20, 5, 9); lo != 5 || hi != 10 {
		t.Errorf("window scroll: %d %d", lo, hi)
	}
	cols := growFlex([]column{{width: 5, flex: 20}}, []bool{true}, 3)
	if cols[0].width != 5 {
		t.Error("growFlex without spare room")
	}
	cols = growFlex([]column{{width: 5, flex: 9}}, []bool{true}, 100)
	if cols[0].width != 9 {
		t.Errorf("growFlex capped at flex: %d", cols[0].width)
	}
	// tableRow tolerates fewer cells than columns.
	if got := tableRow([]column{{width: 3}, {width: 3}}, []bool{true, true}, []string{"a"}); got != "a       " {
		t.Errorf("tableRow: %q", got)
	}
}

func TestThemePaletteAndFor(t *testing.T) {
	if got := (Theme{}).palette(3); got.Render("x") != "x" {
		t.Error("empty palette falls back to Text")
	}
	th := Cashgreen()
	if th.palette(-1).Render("x") != th.palette(1).Render("x") {
		t.Error("negative palette index mirrors the positive one")
	}
	if ThemeFor(termcap.Caps{NoColor: true}).Name != "mono" || ThemeFor(termcap.Caps{}).Name != "cashgreen" {
		t.Error("ThemeFor")
	}
	if symbolsFor(termcap.Caps{Glyphs: termcap.ASCII}).Sep != "|" || symbolsFor(termcap.Caps{}).Sep != "·" {
		t.Error("symbolsFor")
	}
}

func TestTabAndStateStrings(t *testing.T) {
	if TabBlocks.String() != "Blocks" {
		t.Error("Tab.String")
	}
	for s, w := range map[WorkerState]string{StateLive: "live", StateStale: "stale", StateIdle: "idle", StateOff: "off"} {
		if s.String() != w {
			t.Errorf("%d: %q", s, s.String())
		}
	}
}

func TestOddsHelpers(t *testing.T) {
	if UserLuck(50, 100) != 50 || UserLuck(1, 0) != 0 || UserLuck(-1, 10) != 0 {
		t.Error("UserLuck")
	}
	if d, ok := ShareInterval(1e6, 1e12); !ok || d <= 0 {
		t.Errorf("ShareInterval %v %v", d, ok)
	}
	if _, ok := ShareInterval(1e6, 0); ok {
		t.Error("ShareInterval without hashrate")
	}
}

func TestPropBCH(t *testing.T) {
	if propBCH(0) != "-" || propBCH(-5) != "-" || !strings.Contains(propBCH(312500000), "3.1250") {
		t.Errorf("propBCH: %q %q", propBCH(0), propBCH(312500000))
	}
}

func TestSortedWorkersTieBreak(t *testing.T) {
	ws := []WorkerRow{
		{Name: "b", Hashrate1m: 1e12, Hashrate5m: 1e12, LastShare: covNow, Connected: covNow.Add(-time.Hour)},
		{Name: "a", Hashrate1m: 1e12, Hashrate5m: 1e12, LastShare: covNow, Connected: covNow.Add(-time.Hour)},
	}
	got := sortedWorkers(ws, covNow)
	if got[0].Name != "a" || got[1].Name != "b" {
		t.Errorf("order: %v", got)
	}
}

func TestAgentCell(t *testing.T) {
	ctx := covCtx(nil, false)
	if agentCell(ctx, WorkerRow{UserAgent: "bitaxe/1.0 (x)", AgentStale: true}) != "bitaxe/1.0" {
		t.Error("stale agent")
	}
	if agentCell(ctx, WorkerRow{UserAgent: "cgminer"}) != "cgminer" {
		t.Error("live agent")
	}
	if agentShort("") != "-" || agentShort("a b") != "a" {
		t.Error("agentShort")
	}
}

func TestRenderWorkersHidesOff(t *testing.T) {
	ctx := covCtx(&Snapshot{Workers: []WorkerRow{{Name: "qq.alive", Hashrate1m: 1e12, Hashrate5m: 1e12, LastShare: covNow, Connected: covNow.Add(-time.Hour)}}}, false)
	if out := plain(renderWorkers(ctx, 120, 20, 0)); !strings.Contains(out, "alive") {
		t.Errorf("renderWorkers: %s", out)
	}
}

func TestSeamsPlaceholders(t *testing.T) {
	snap := &Snapshot{Pool: PoolCard{BestShare: 1e9, NetworkDiff: 1e12}}
	for _, ascii := range []bool{false, true} {
		ctx := covCtx(snap, ascii)
		m := placeholderMeter(ctx, 60)
		if len(m) != 2 || !strings.Contains(ansi.Strip(m[0]), "best 1.00G of 1.00T") {
			t.Errorf("meter: %q", m)
		}
	}
	// Narrow width, no network difficulty: the bar keeps its minimum size.
	ctx := covCtx(&Snapshot{}, false)
	if m := placeholderMeter(ctx, 5); len(m) != 2 {
		t.Errorf("meter narrow: %q", m)
	}
	if blockMeter == nil {
		t.Error("block meter seam unset")
	}

	if placeholderSparkline(ctx, nil, 10) != "" || placeholderSparkline(ctx, []float64{1}, 0) != "" {
		t.Error("empty sparkline")
	}
	flat := ansi.Strip(placeholderSparkline(ctx, []float64{3, 3, 3}, 10))
	if len([]rune(flat)) != 3 {
		t.Errorf("flat: %q", flat)
	}
	ramp := ansi.Strip(placeholderSparkline(ctx, []float64{1, 2, 3, 4, 5, 6}, 4))
	if len([]rune(ramp)) != 4 || []rune(ramp)[3] != '█' {
		t.Errorf("ramp: %q", ramp)
	}
}

func TestAddressSummaryPage(t *testing.T) {
	addr := "bitcoincash:qq" + strings.Repeat("a", 38)
	snap := &Snapshot{
		Workers: []WorkerRow{
			{Name: addr + ".rig1", Address: addr, Hashrate1m: 1e12, Hashrate5m: 1e12, Hashrate1h: 1e12, Hashrate1d: 1e12, Diff: 4096, BestShare: 1e9,
				LastShare: covNow.Add(-5 * time.Second), Connected: covNow.Add(-time.Hour), UserAgent: "bmminer/2.0"},
			{Name: addr + ".rig2", Address: addr, Connected: time.Time{}},
			{Name: "other.rig", Address: "bitcoincash:qqother"},
		},
		Blocks: []BlockRow{{Height: 5, Finder: strings.TrimPrefix(addr, "bitcoincash:") + ".rig1"}, {Height: 4, Finder: "nobody"}},
	}
	for _, stale := range []bool{false, true} {
		snap.Pool.Stale = stale
		ctx := covCtx(snap, false)
		pg := &addressSummary{addr: addr}
		if pg.Title() != "address" {
			t.Error("title")
		}
		if next, cmd := pg.Update(tea.KeyPressMsg{Code: 'j', Text: "j"}, ctx); next != pg || cmd != nil {
			t.Error("update keeps the page")
		}
		out := plain(pg.Render(ctx, 140, 30))
		for _, want := range []string{"Address", "workers", "blocks found", "asic", "state"} {
			if !strings.Contains(out, want) {
				t.Errorf("stale=%v missing %q:\n%s", stale, want, out)
			}
		}
	}
}

func TestSearchResolveAndCommands(t *testing.T) {
	addr := "bitcoincash:qq" + strings.Repeat("b", 38)
	snap := Snapshot{
		Workers: []WorkerRow{
			{Name: "qqbare.alive", Address: addr, Hashrate1m: 1e12, Hashrate5m: 1e12, LastShare: covNow, Connected: covNow.Add(-time.Hour)},
			{Name: "qqbare.gone", Address: addr, Connected: time.Time{}},
		},
		Blocks: []BlockRow{{Height: 12}, {Height: 11}},
	}
	m := New(nil, Options{Now: func() time.Time { return covNow }})
	m.snap = snap

	if m.resolve("") != nil {
		t.Error("empty query")
	}
	if cmd := m.resolve("11"); cmd != nil || m.tab != TabBlocks || m.sel[TabBlocks] != 1 {
		t.Errorf("height search: tab=%v sel=%d", m.tab, m.sel[TabBlocks])
	}
	if m.page == nil || m.page.Title() != "height 11" {
		t.Error("height search opens the drill page")
	}
	m.page = nil

	// A bare address finds the full one through a worker.
	frag := strings.ToLower(strings.TrimPrefix(addr, "bitcoincash:"))[:30]
	m.query = frag
	m.resolve(frag)
	if p, ok := m.page.(*addressView); !ok || p.addr != addr {
		t.Errorf("address page: %#v", m.page)
	}
	// An unknown address opens as typed.
	m.page = nil
	unknown := "bitcoincash:qq" + strings.Repeat("z", 38)
	m.resolve(unknown)
	if p, ok := m.page.(*addressView); !ok || p.addr != unknown {
		t.Errorf("unknown address page: %#v", m.page)
	}

	// Worker name search, including an off worker that has to be revealed.
	m.page = nil
	m.resolve("alive")
	if m.tab != TabWorkers || m.page != nil {
		t.Error("worker search")
	}
	m.showOff = false
	m.resolve("gone")
	if !m.showOff || m.tab != TabWorkers {
		t.Errorf("off worker not revealed: showOff=%v", m.showOff)
	}
	m.resolve("nothing-matches")
	if !strings.Contains(m.status, "no height, address or worker matches") {
		t.Errorf("status: %q", m.status)
	}

	if !isAddress("bitcoincash:q") || !isAddress("q"+strings.Repeat("a", 30)) || isAddress("q"+strings.Repeat("a", 5)) || isAddress("q"+strings.Repeat("a", 30)+".rig") {
		t.Error("isAddress")
	}
}

func TestSearchKeyAndRunCommand(t *testing.T) {
	m := New(nil, Options{Now: func() time.Time { return covNow }})
	m.searching = true
	for _, r := range "ab" {
		m.searchKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.searchKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.query != "a" {
		t.Errorf("query %q", m.query)
	}
	m.searchKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m.searchKey(tea.KeyPressMsg{Code: tea.KeyBackspace}) // empty: no-op
	if m.query != "" {
		t.Errorf("query %q", m.query)
	}
	m.searchKey(tea.KeyPressMsg{Code: tea.KeyUp}) // no text: ignored
	m.query = strings.Repeat("x", 128)
	m.searchKey(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if len(m.query) != 128 {
		t.Error("query length cap")
	}
	m.searchKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.searching {
		t.Error("esc cancels")
	}

	m.searching, m.command, m.query = true, true, "q"
	if cmd := m.searchKey(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil || m.command || m.searching {
		t.Error(":q returns the quit command")
	}
	m.searching, m.query = true, "12"
	m.searchKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.tab != TabBlocks {
		t.Error("plain enter resolves the query")
	}

	if m.runCommand("") != nil {
		t.Error("empty command")
	}
	if m.runCommand("QUIT") == nil {
		t.Error("quit")
	}
	if m.runCommand("test-celebrate") == nil {
		t.Error("test-celebrate")
	}
	if m.runCommand("bogus") != nil || !strings.Contains(m.status, "unknown command :bogus") {
		t.Errorf("status %q", m.status)
	}
}

func TestReplayBlockStandIn(t *testing.T) {
	b := ReplayBlock(Snapshot{Network: NetworkInfo{Tip: 99}}, covNow)
	if b.Height != 100 || b.Status != BlockPending {
		t.Errorf("tip fallback: %+v", b)
	}
	b = ReplayBlock(Snapshot{Pool: PoolCard{Height: 7}, Blocks: []BlockRow{{Height: 6, Status: BlockRejected}}}, covNow)
	if b.Height != 7 {
		t.Errorf("rejected blocks are skipped: %+v", b)
	}
}

func TestCleanMsgBlockUpdate(t *testing.T) {
	got := cleanMsg(BlockUpdateMsg{Height: 1, Hash: "ab\x1b[31mcd"}).(BlockUpdateMsg)
	if strings.Contains(got.Hash, "\x1b") {
		t.Errorf("hash not sanitised: %q", got.Hash)
	}
	if _, ok := cleanMsg(tea.WindowSizeMsg{}).(tea.WindowSizeMsg); !ok {
		t.Error("other messages pass through")
	}
}

func TestStaleBannerReasons(t *testing.T) {
	ctx := covCtx(&Snapshot{Pool: PoolCard{Stale: true}}, false)
	if got := ansi.Strip(staleBanner(ctx, 80)); !strings.HasPrefix(strings.TrimSpace(got), "POOL NOT RUNNING") || strings.Contains(got, "·") {
		t.Errorf("no reason: %q", got)
	}
	ctx.Snap.Pool.StaleReason = "log idle; ; no listener"
	ctx.Snap.Pool.LastActivity = covNow.Add(-20 * time.Second)
	got := ansi.Strip(staleBanner(ctx, 120))
	if !strings.Contains(got, "log idle since 11:59:40 UTC (20s ago)") || !strings.Contains(got, "no listener") {
		t.Errorf("reasons: %q", got)
	}
	if ageSince(covNow, covNow.Add(-5*time.Minute)) != "5m" || ageSince(covNow, covNow.Add(-5*time.Second)) != "5s" {
		t.Error("ageSince")
	}
}

func TestSparklineOddSeries(t *testing.T) {
	ctx := covCtx(&Snapshot{}, false)
	ctx.Motion = true
	for frame := 0; frame < 4; frame++ {
		ctx.Frame = frame
		if got := renderSparkline(ctx, []float64{1, 5, 2, 8, 3}, 10); ansi.StringWidth(got) != 10 {
			t.Errorf("frame %d width %d", frame, ansi.StringWidth(got))
		}
	}
	if renderSparkline(ctx, nil, 5) != "" || renderSparkline(ctx, []float64{1}, 0) != "" {
		t.Error("empty")
	}
}

func TestDiffChangeHelpers(t *testing.T) {
	sym := symbolsFor(termcap.Caps{})
	ctx := covCtx(nil, false)
	if diffChangeText(sym, 0, 1) != "-" || diffChangeText(sym, 100, 0) != "100" {
		t.Error("diffChangeText fallbacks")
	}
	if got := diffChangeText(sym, 110, 100); !strings.Contains(got, "▲ 10.00%") {
		t.Errorf("up: %q", got)
	}
	if got := diffChangeText(sym, 90, 100); !strings.Contains(got, "▼ 10.00%") {
		t.Errorf("down: %q", got)
	}
	if got := diffChangeText(sym, 100, 100); strings.ContainsAny(got, "▲▼") {
		t.Errorf("same: %q", got)
	}
	if diffChangeStyled(ctx, 0, 1) != "-" || diffChangeStyled(ctx, 100, 0) != "100" {
		t.Error("diffChangeStyled fallbacks")
	}
	for _, cur := range []float64{110, 90, 100} {
		if got := diffChangeStyled(ctx, cur, 100); !strings.HasPrefix(got, fmtDiff(cur)) {
			t.Errorf("styled %v: %q", cur, got)
		}
	}
	if arrow(sym, DiffUp) != "▲ " || arrow(sym, DiffDown) != "▼ " || arrow(sym, DiffSame) != "" {
		t.Error("arrow")
	}
	if arrow2(sym, DiffUp) != "▲" || arrow2(sym, DiffDown) != "▼" || arrow2(sym, DiffSame) != "" {
		t.Error("arrow2")
	}
	if netBlockAge(ctx, time.Time{}) != "-" {
		t.Error("unknown age")
	}
	if !strings.Contains(netBlockAge(ctx, covNow.Add(-45*time.Minute)), "ago") || !strings.Contains(netBlockAge(ctx, covNow.Add(-25*time.Minute)), "ago") {
		t.Error("coloured ages")
	}
	// Plain, red and amber differ once colour is on.
	col := covCtx(nil, false)
	col.Theme = Cashgreen()
	if netBlockAge(col, covNow.Add(-45*time.Minute)) == netBlockAge(col, covNow.Add(-25*time.Minute)) {
		t.Error("red and amber render alike")
	}
	if got := netBlockBanner(ctx, NetworkBlockMsg{Height: 5, Diff: 110, PrevDiff: 100, Gap: time.Minute}, 100); !strings.Contains(got, "▲") {
		t.Errorf("banner: %q", got)
	}
	if got := netBlockBanner(ctx, NetworkBlockMsg{Diff: 90, PrevDiff: 100}, 100); !strings.Contains(got, "▼") {
		t.Errorf("banner down: %q", got)
	}
}

func TestDashboardHelpers(t *testing.T) {
	if fmtLatency(0) != "-" || fmtLatency(500*time.Microsecond) != "<1ms" || fmtLatency(12*time.Millisecond) != "12ms" {
		t.Error("fmtLatency")
	}
	ctx := covCtx(nil, false)
	for _, s := range []BlockStatus{BlockConfirmed, BlockOrphaned, BlockRejected, BlockPending, ""} {
		if got := ansi.Strip(statusStyled(ctx, s, 9)); ansi.StringWidth(got) != 9 {
			t.Errorf("statusStyled %q width %d", s, ansi.StringWidth(got))
		}
	}
	if !strings.Contains(ansi.Strip(statusStyled(ctx, "", 9)), "-") {
		t.Error("unknown status is a dash")
	}
}

func TestRoundLengthSkipsBadAndUnknown(t *testing.T) {
	bs := []BlockRow{
		{Height: 5, Time: covNow},
		{Height: 4, Time: covNow.Add(-time.Hour), Status: BlockOrphaned},
		{Height: 3},
		{Height: 2, Time: covNow.Add(-3 * time.Hour), Status: BlockConfirmed},
	}
	if got := roundLength(bs, 0); got != "3h 0m" {
		t.Errorf("skip orphaned and unknown: %q", got)
	}
	if roundLength(bs, 2) != "-" || roundLength(bs, 3) != "-" {
		t.Error("unknown time and oldest row are dashes")
	}
}

func TestShareTime(t *testing.T) {
	if shareTime(poolfmt.Share{CreateDate: "1700000000,123"}) != "22:13:20" {
		t.Errorf("shareTime %q", shareTime(poolfmt.Share{CreateDate: "1700000000,123"}))
	}
	if shareTime(poolfmt.Share{CreateDate: "garbage"}) != "-" {
		t.Error("bad date")
	}
	if rigName("a.b.c") != "c" || rigName("plain") != "plain" {
		t.Error("rigName")
	}
}

func TestBigDigitsIgnoresNonDigits(t *testing.T) {
	if got := bigDigits(-5, false); len(got) != 3 || got[0] == "" {
		t.Errorf("negative: %q", got)
	}
	if got := bigDigits(12, true); !strings.Contains(strings.Join(got, ""), "#") {
		t.Errorf("ascii: %q", got)
	}
}

func TestScaleLegendDropsCollidingLabels(t *testing.T) {
	if got := scaleLegend(30, 15, "1.00T"); !strings.Contains(got, "100% due") || !strings.Contains(got, "1.00T") {
		t.Errorf("legend: %q", got)
	}
	if got := scaleLegend(12, 6, "1.00T"); strings.Contains(got, "100% due") {
		t.Errorf("colliding label kept: %q", got)
	}
	if got := scaleLegend(30, 0, "1.00T"); strings.Contains(got, "100% due") {
		t.Errorf("label off the left edge kept: %q", got)
	}
}

func TestRenderHelpDefault(t *testing.T) {
	ctx := covCtx(nil, false)
	if out := plain(renderHelp(ctx, 100, 40)); !strings.Contains(out, "Tab") && !strings.Contains(out, "tab") {
		t.Errorf("help: %s", out)
	}
}

func TestOffsetCenter(t *testing.T) {
	if center("abc", 2) != "ab" || center("ab", 6) != "  ab  " {
		t.Errorf("center: %q %q", center("abc", 2), center("ab", 6))
	}
}
