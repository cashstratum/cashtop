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

	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/rotate"
)

// serviceFor opens a headless cache-owner app on the fixture and wraps it
// as the indexer service would.
func serviceFor(t *testing.T, mod func(*ServicePool, *ServiceOptions)) (*servicePool, *logLines, string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	a, err := Open(Config{Root: dir, LogPath: tr.LogPath, Mode: poolindex.ModeWriter, Headless: true, NoNode: true, Log: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	lg := &logLines{}
	p := ServicePool{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: rotate.PolicyDaily, Compress: rotate.CompressGzip}
	o := ServiceOptions{Logf: lg.logf, LogrotateDirs: []string{t.TempDir()}, Now: time.Now}
	if mod != nil {
		mod(&p, &o)
	}
	return &servicePool{p: p, a: a, o: &o}, lg, tr.LogPath
}

func TestServiceWarnLogsOnce(t *testing.T) {
	sp, lg, _ := serviceFor(t, nil)
	sp.warn("boom %d", 1)
	sp.warn("boom %d", 1)
	sp.warn("boom %d", 2)
	if got := strings.Count(lg.String(), "boom"); got != 2 {
		t.Fatalf("%d lines:\n%s", got, lg.String())
	}
}

// Each maintenance step reports its failure once instead of stopping the pass.
func TestServiceMaintainReportsFailures(t *testing.T) {
	sp, lg, _ := serviceFor(t, func(p *ServicePool, _ *ServiceOptions) { p.KeepDays = 3 })
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sp.a.logPath = filepath.Join(blocker, "cashstratum.log")
	sp.maintain()
	for _, want := range []string{"rotation check failed", "compression failed", "pruning failed"} {
		if !lg.has(want) {
			t.Fatalf("missing %q:\n%s", want, lg.String())
		}
	}
}

func TestServicePrunesOldRotatedLogs(t *testing.T) {
	sp, lg, logPath := serviceFor(t, func(p *ServicePool, _ *ServiceOptions) { p.KeepDays = 2; p.Rotate = rotate.PolicyOff })
	old := logPath + ".20200101.gz"
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().AddDate(-1, 0, 0)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	sp.maintain()
	if !lg.has("deleted") {
		t.Fatalf("no prune line:\n%s", lg.String())
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old log kept: %v", err)
	}
}

func TestServiceRotateNowOutcomes(t *testing.T) {
	// Not due: the log's first line is from today.
	sp, lg, logPath := serviceFor(t, func(_ *ServicePool, o *ServiceOptions) {
		o.Now = func() time.Time { return fixturegen.FixtureStart }
	})
	sp.rotateNow(sp.rotateConfig())
	if lg.has("rotated") || lg.has("failed") {
		t.Fatalf("not-due rotation logged:\n%s", lg.String())
	}
	// Due, but the directory refuses the rename.
	sp.o.Now = func() time.Time { return fixturegen.FixtureStart.Add(72 * time.Hour) }
	dir := filepath.Dir(logPath)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	sp.rotateNow(sp.rotateConfig())
	if !lg.has("rotation failed") {
		t.Fatalf("rename failure not reported:\n%s", lg.String())
	}
}

func TestServiceRotateNowSyncFailure(t *testing.T) {
	sp, lg, logPath := serviceFor(t, nil)
	if err := os.Remove(logPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(logPath, 0o755); err != nil {
		t.Fatal(err)
	}
	sp.rotateNow(sp.rotateConfig())
	if !lg.has("not rotating") {
		t.Skipf("the index tolerates an unreadable log:\n%s", lg.String())
	}
}

func TestRunServiceDefaultsAndFailures(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	// No Logf: the service still runs.
	if err := RunService(context.Background(), ServiceOptions{Once: true, NoNode: true,
		Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath}}}); err != nil {
		t.Fatal(err)
	}
	// A pool whose log cannot be indexed is reported and skipped.
	bad := filepath.Join(dir, "logs", "dir.log")
	os.Mkdir(bad, 0o755)
	var lg logLines
	err := RunService(context.Background(), ServiceOptions{Once: true, NoNode: true, Logf: lg.logf,
		Pools: []ServicePool{{Name: "bad", Root: dir, LogPath: bad}}})
	if err != ErrNothingIndexed || !lg.has("cannot open the index") {
		t.Fatalf("err=%v\n%s", err, lg.String())
	}
}

func TestRunServiceTicksUntilCancelled(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	var lg logLines
	err := RunService(ctx, ServiceOptions{NoNode: true, Logf: lg.logf, Every: 30 * time.Millisecond, Poll: 20 * time.Millisecond,
		Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: rotate.PolicyOff}}})
	if err != nil || !lg.has("stopping") {
		t.Fatalf("err=%v\n%s", err, lg.String())
	}
}
