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

package events

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/rpc"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestOutputMarkers(t *testing.T) {
	for _, o := range []Output{PreSolve{}, BlockFound{}, BlockUpdate{}, BlockRejected{}, NetworkBlock{}} {
		o.isOutput()
	}
}

func TestWithinWithoutTimestamps(t *testing.T) {
	e := &Engine{}
	var zero time.Time
	if !e.within(zero, false, zero, false, time.Minute, 10, 10-recentZMQ) {
		t.Error("exactly recentZMQ events back should be recent")
	}
	if e.within(zero, false, zero, false, time.Minute, 10, 10-recentZMQ-1) {
		t.Error("older than recentZMQ events should not be recent")
	}
	ref := time.Unix(1000, 0)
	if !e.within(ref.Add(time.Second), true, ref, true, time.Minute, 0, 100) {
		t.Error("timestamps inside the window should win over counters")
	}
	if e.within(ref.Add(-time.Second), true, ref, true, time.Minute, 0, 0) {
		t.Error("a timestamp before the reference is outside the window")
	}
}

func TestSeedSourcesTolerateBadInput(t *testing.T) {
	if h := SolvedHeightsSource(strings.NewReader("")).SeenHeights(); len(h) != 0 {
		t.Errorf("empty solved-heights = %v", h)
	}
	if h := SolvedHeightsSource(errReader{}).SeenHeights(); len(h) != 0 {
		t.Errorf("failed read = %v", h)
	}
	if h := SolvesIndexSource(errReader{}).SeenHeights(); len(h) != 0 {
		t.Errorf("failed index read = %v", h)
	}
	idx := "height\thash\ttime\toutcome\tfinder\tconf\n" +
		"100\taa\t2026-01-01 00:00:00\tfound\tf\t3\n" +
		"junk\n" +
		"101\tbb\t2026-01-01 00:10:00\tfound\tf\t2\n"
	got := SolvesIndexSource(strings.NewReader(idx)).SeenHeights()
	if len(got) != 2 || got[0] != 100 || got[1] != 101 {
		t.Errorf("index heights = %v", got)
	}
	solved := SolvedHeightsSource(strings.NewReader("solved\n00000064\n")).SeenHeights()
	if len(solved) != 1 || solved[0] != 100 {
		t.Errorf("solved heights = %v", solved)
	}
}

// failNode fails the selected RPC calls.
type failNode struct{ hashErr, rewardErr error }

func (f failNode) BlockHash(context.Context, int64) (string, error) { return "h", f.hashErr }
func (f failNode) BlockReward(context.Context, string) (rpc.Reward, error) {
	return rpc.Reward{}, f.rewardErr
}
func (failNode) IsOrphaned(context.Context, int64, string) (bool, error) { return true, nil }

func TestEnrichErrorsLeaveBlockUnchanged(t *testing.T) {
	ctx := context.Background()
	in := BlockFound{Height: 7, Hash: "orig"}
	boom := errors.New("rpc down")

	out, err := Enrich(ctx, failNode{hashErr: boom}, in)
	if !errors.Is(err, boom) || out != in {
		t.Errorf("hash failure: %+v %v", out, err)
	}
	out, err = Enrich(ctx, failNode{rewardErr: boom}, in)
	if !errors.Is(err, boom) || out.Hash != "h" || out.HasReward {
		t.Errorf("reward failure: %+v %v", out, err)
	}
}

func TestCheckOrphanWithoutHash(t *testing.T) {
	orphan, err := CheckOrphan(context.Background(), failNode{}, BlockFound{Height: 3})
	if orphan || err != nil {
		t.Errorf("no hash: %v %v", orphan, err)
	}
}
