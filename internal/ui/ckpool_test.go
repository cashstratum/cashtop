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

	"github.com/charmbracelet/x/ansi"

	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
)

func plainJoin(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}
	return strings.Join(out, "\n")
}

func TestCKPoolHidesFinderEffortColumns(t *testing.T) {
	cs := effortCtx()
	ck := effortCtx()
	ck.Snap.Flavour = poolfmt.FlavourCKPool

	if !strings.Contains(strings.ReplaceAll(plainJoin(recentBlocks(cs, 98, 10, dash)), "qqfinder", ""), "finder") {
		t.Fatal("CashStratum mode must keep the finder column")
	}
	for name, got := range map[string]string{
		"recent": plainJoin(recentBlocks(ck, 98, 10, dash)),
		"blocks": plainJoin(renderBlocks(ck, 200, 20, 0)),
	} {
		if strings.Contains(strings.ReplaceAll(got, "qqfinder", ""), "finder") {
			t.Errorf("%s: finder column shown in CKPool mode:\n%s", name, got)
		}
		if !strings.Contains(got, "pool") || !strings.Contains(got, "80.0%") {
			t.Errorf("%s: pool effort must stay:\n%s", name, got)
		}
		if strings.Contains(got, "12.5%") {
			t.Errorf("%s: finder effort leaked:\n%s", name, got)
		}
	}
	if got := effortPair(ck, ck.Snap.Blocks[0]); strings.Contains(got, "finder") {
		t.Errorf("effortPair: %q", got)
	}
}

func TestCKPoolWorkersHideAgentDiffAndDropHistory(t *testing.T) {
	snap := workersFixture(addrNow)
	cs := renderW(t, snap, addrNow, true)
	if !strings.Contains(cs, "agent") || !strings.Contains(cs, "peer_eof") {
		t.Fatalf("CashStratum mode must show agent and drop reason:\n%s", cs)
	}
	snap.Flavour = poolfmt.FlavourCKPool
	ck := renderW(t, snap, addrNow, true)
	for _, bad := range []string{"agent", "diff", "peer_eof", "1.02k"} {
		if strings.Contains(ck, bad) {
			t.Errorf("%q shown in CKPool mode:\n%s", bad, ck)
		}
	}
	if !strings.Contains(ck, "last share") || !strings.Contains(ck, "live") {
		t.Errorf("real columns missing:\n%s", ck)
	}
}

func TestCKPoolDashboardAndFooter(t *testing.T) {
	ctx := effortCtxWithRound()
	ctx.Snap.Pool.Accepted = 100
	cs := plainJoin(renderDashboard(ctx, 140, 40))
	if !strings.Contains(cs, "top round") || !strings.Contains(cs, "Round since last block") {
		t.Fatalf("CashStratum dashboard lost its round panel:\n%s", cs)
	}
	ctx.Snap.Flavour = poolfmt.FlavourCKPool
	ck := plainJoin(renderDashboard(ctx, 140, 40))
	for _, bad := range []string{"top round", "Round since last block", "no shares since"} {
		if strings.Contains(ck, bad) {
			t.Errorf("%q shown in CKPool mode:\n%s", bad, ck)
		}
	}
	if !strings.Contains(ck, "Recent blocks") {
		t.Errorf("recent blocks missing:\n%s", ck)
	}
}

func TestCKPoolFooterTag(t *testing.T) {
	for _, tc := range []struct {
		f    poolfmt.Flavour
		want bool
	}{{poolfmt.FlavourUnknown, false}, {poolfmt.FlavourCashStratum, false}, {poolfmt.FlavourCKPool, true}} {
		s := Snapshot{Flavour: tc.f}
		m := &Model{theme: Mono(), snap: s, width: 120}
		m.sym = symbolsFor(addrCtx(nil, &s).Caps)
		got := ansi.Strip(m.footer(addrCtx(nil, &s), 120))
		if strings.Contains(got, "CKPool mode") != tc.want {
			t.Errorf("flavour %v: footer %q", tc.f, got)
		}
	}
}
