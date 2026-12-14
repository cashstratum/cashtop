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
)

func TestAddressViewUpAtTopStaysAtZero(t *testing.T) {
	v := &addressView{addr: covAddr}
	v.Update(tea.KeyPressMsg{Code: tea.KeyUp}, covCtx(nil, false))
	if v.sel != 0 {
		t.Errorf("sel %d", v.sel)
	}
}

func TestAddressViewNarrowDropsSubmitColumns(t *testing.T) {
	snap := covSnapshot()
	prov := addrProv{d: AddressData{Height: 900001, LogShares: true}}
	prov.d.Submits = append(prov.d.Submits, addrShare(covAddr, covAddr+".rig1", covNow, 4096, 5000, true, ""))
	ctx := covCtx(&snap, false)
	ctx.Provider = prov
	out := plain((&addressView{addr: covAddr}).Render(ctx, 50, 40))
	if !strings.Contains(out, "accepted") || strings.Contains(out, "agent  ") && strings.Contains(out, "of net") {
		t.Errorf("narrow submits:\n%s", out)
	}
}

func TestBlockMeterNarrowKeepsMinimumBar(t *testing.T) {
	ctx := covCtx(&Snapshot{Pool: PoolCard{BestShare: 3e9, NetworkDiff: 1e14}}, false)
	if got := renderBlockMeter(ctx, 12); len(got) != 2 {
		t.Errorf("meter: %q", got)
	}
}

func TestNetworkBlocksPerDayAndRecentOverflow(t *testing.T) {
	snap := covSnapshot()
	snap.Network.Difficulty = 1e9 // a pool this fast finds many blocks a day
	snap.Pool.Hashrate1h, snap.Pool.Hashrate15m, snap.Pool.Hashrate5m, snap.Pool.Hashrate1m = 1e15, 1e15, 1e15, 1e15
	ctx := covCtx(&snap, false)
	if out := plain(renderNetwork(ctx, 120, 36)); !strings.Contains(out, "blocks/day") {
		t.Errorf("fast pool:\n%s", out)
	}
	snap.Network.Difficulty = 1e14
	snap.Pool.Hashrate1h, snap.Pool.Hashrate15m, snap.Pool.Hashrate5m, snap.Pool.Hashrate1m = 1e12, 1e12, 1e12, 1e12
	if out := plain(renderNetwork(ctx, 120, 36)); !strings.Contains(out, "blocks/day") {
		t.Errorf("slow pool:\n%s", out)
	}

	for i := 0; i < 30; i++ {
		snap.Network.Recent = append(snap.Network.Recent, NetBlockRow{Height: 899000 - i, Time: covNow.Add(-time.Duration(i+20) * time.Minute)})
	}
	if box := recentBlocksBox(ctx, snap.Network, 100, 8); len(box) != 8 {
		t.Errorf("box height %d", len(box))
	}
}

func TestShareRainSmallScreens(t *testing.T) {
	ctx := testCtx(false, true, 0)
	if got := renderShareRain(ctx, 60, 2); len(got) != 1 {
		t.Errorf("no room: %q", got)
	}
	if got := renderShareRain(ctx, 3, 20); len(got) != 1 {
		t.Errorf("no columns: %q", got)
	}
	still := testCtx(true, false, 0)
	if got := renderShareRain(still, 60, 12); len(got) < 3 {
		t.Errorf("static rain: %q", got)
	}

	lane := laneCtx(false, true, 0)
	if got := renderShareRain(lane, 100, 5); len(got) != 1 {
		t.Errorf("lane no room: %q", got)
	}
	if got := renderShareRain(lane, 2, 20); len(got) != 1 {
		t.Errorf("lane no lanes: %q", got)
	}
	flat := laneCtx(true, false, 0)
	if got := renderShareRain(flat, 100, 3); len(got) != 1 {
		t.Errorf("static lane no room: %q", got)
	}
	if got := renderShareRain(flat, 100, 12); len(got) < 4 {
		t.Errorf("static lane: %q", got)
	}
}
