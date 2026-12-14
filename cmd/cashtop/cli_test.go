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

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cashstratum/cashtop/v2/internal/config"
	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

// testEnv is an environment that sees only vars, never the real one.
func testEnv(vars map[string]string) env {
	return env{getenv: func(k string) string { return vars[k] }, stdout: &strings.Builder{}, stderr: &strings.Builder{}}
}

func out(e env) string    { return e.stdout.(*strings.Builder).String() }
func errOut(e env) string { return e.stderr.(*strings.Builder).String() }

// writeConf writes a cashtop.conf with one pool per name → logs folder.
func writeConf(t *testing.T, pools map[string]string, def string) string {
	t.Helper()
	f := &config.File{Default: def}
	for _, n := range []string{"main", "prop", "other"} {
		if l, ok := pools[n]; ok {
			f.Upsert(config.Pool{Name: n, Logs: l})
		}
	}
	p := filepath.Join(t.TempDir(), "cashtop.conf")
	if err := f.Save(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func fixtureTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := fixturegen.WriteTree(dir, 7, true); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestParseCommands(t *testing.T) {
	cases := []struct {
		args       []string
		cmd, pool  string
		once, asci bool
	}{
		{nil, "", "", false, false},
		{[]string{"prop"}, "", "prop", false, false},
		{[]string{"prop", "--ascii"}, "", "prop", false, true},
		{[]string{"--ascii", "prop"}, "", "prop", false, true},
		{[]string{"index", "--once"}, "index", "", true, false},
		{[]string{"--once", "index"}, "index", "", true, false},
		{[]string{"init"}, "init", "", false, false},
		{[]string{"version"}, "version", "", false, false},
	}
	for _, c := range cases {
		o, err := parseFlags(c.args)
		if err != nil || o.cmd != c.cmd || o.pool != c.pool || o.once != c.once || o.ascii != c.asci {
			t.Fatalf("%v: %+v %v", c.args, o, err)
		}
	}
	for _, bad := range [][]string{{"--once"}, {"prop", "--once"}, {"a", "b"}, {"index", "--demo"}, {"init", "--snapshot-once"}} {
		if _, err := parseFlags(bad); err == nil {
			t.Fatalf("%v: expected an error", bad)
		}
	}
}

func TestVersionCommand(t *testing.T) {
	e := testEnv(nil)
	if code := runEnv([]string{"version"}, e); code != 0 || out(e) != "cashtop "+version+"\n" {
		t.Fatalf("code=%d out=%q", code, out(e))
	}
}

// Without a config, a pool or a terminal, cashtop never prompts: it exits 2.
func TestNoConfigNoTTYExits2(t *testing.T) {
	e := testEnv(map[string]string{"HOME": t.TempDir()})
	if code := runEnv([]string{"--snapshot-once"}, e); code != 2 || !strings.Contains(errOut(e), "pool directory not found") {
		t.Fatalf("code=%d stderr=%q", code, errOut(e))
	}
}

func TestConfigSelectsPool(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	cp := writeConf(t, map[string]string{"main": filepath.Join(dir, "logs"), "other": filepath.Join(other, "logs")}, "main")
	vars := map[string]string{"CASHTOP_CONFIG": cp}

	e := testEnv(vars)
	if code := runEnv([]string{"--snapshot-once"}, e); code != 0 {
		t.Fatalf("default pool: code=%d stderr=%q", code, errOut(e))
	}
	var s ui.Snapshot
	if err := json.Unmarshal([]byte(out(e)), &s); err != nil || len(s.Blocks) == 0 {
		t.Fatalf("default pool snapshot: %v, %d blocks", err, len(s.Blocks))
	}

	e = testEnv(vars)
	if code := runEnv([]string{"main", "--snapshot-once"}, e); code != 0 {
		t.Fatalf("named pool: code=%d stderr=%q", code, errOut(e))
	}

	e = testEnv(vars)
	code := runEnv([]string{"nope", "--snapshot-once"}, e)
	if code != 2 || !strings.Contains(errOut(e), `pool "nope" not found`) || !strings.Contains(errOut(e), "main, other") {
		t.Fatalf("unknown pool: code=%d stderr=%q", code, errOut(e))
	}

	// A pool whose logs folder holds no log fails with the reason.
	e = testEnv(vars)
	if code := runEnv([]string{"other", "--snapshot-once"}, e); code != 2 || !strings.Contains(errOut(e), "no pool log found") {
		t.Fatalf("empty pool: code=%d stderr=%q", code, errOut(e))
	}
}

// On a terminal with nothing configured or detected, the setup asks once,
// saves the pool and opens it; `cashtop init` adds another.
func TestFirstRunSetupAndInit(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	cp := filepath.Join(t.TempDir(), "conf", "cashtop.conf")
	vars := map[string]string{"CASHTOP_CONFIG": cp, "HOME": t.TempDir()}

	e := testEnv(vars)
	e.tty = true
	e.stdin = strings.NewReader(filepath.Join(dir, "logs") + "\n\n")
	if code := runEnv([]string{"--snapshot-once"}, e); code != 0 {
		t.Fatalf("first run: code=%d stderr=%q", code, errOut(e))
	}
	f, err := config.Load(cp)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := f.Pool("main"); err != nil || p.Logs != filepath.Join(dir, "logs") {
		t.Fatalf("saved pool: %+v %v", p, err)
	}

	e = testEnv(vars)
	e.stdin = strings.NewReader(filepath.Join(dir, "logs") + "\nprop\n")
	if code := runEnv([]string{"init"}, e); code != 0 {
		t.Fatalf("init: code=%d stderr=%q", code, errOut(e))
	}
	if f, err = config.Load(cp); err != nil || len(f.Pools) != 2 {
		t.Fatalf("after init: %+v %v", f, err)
	}
}

// `cashtop index --once` builds the cache; a dashboard opened while an
// indexer holds the cache reads it as a reader, at once, with the same data.
func TestIndexOnceThenReaderOpen(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	cp := writeConf(t, map[string]string{"main": filepath.Join(dir, "logs")}, "")
	vars := map[string]string{"CASHTOP_CONFIG": cp}

	e := testEnv(vars)
	if code := runEnv([]string{"index", "--once"}, e); code != 0 {
		t.Fatalf("index: code=%d stderr=%q", code, errOut(e))
	}
	if !strings.Contains(errOut(e), "pool=main") || !strings.Contains(errOut(e), "mode=writer") {
		t.Fatalf("index log: %q", errOut(e))
	}

	e = testEnv(vars)
	if code := runEnv([]string{"--snapshot-once"}, e); code != 0 {
		t.Fatal(errOut(e))
	}
	var want ui.Snapshot
	if err := json.Unmarshal([]byte(out(e)), &want); err != nil {
		t.Fatal(err)
	}

	held, err := poolindex.Open(poolindex.Options{Root: dir, Mode: poolindex.ModeWriter})
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	e = testEnv(vars)
	start := time.Now()
	if code := runEnv([]string{"--snapshot-once"}, e); code != 0 {
		t.Fatal(errOut(e))
	}
	took := time.Since(start)
	var got ui.Snapshot
	if err := json.Unmarshal([]byte(out(e)), &got); err != nil {
		t.Fatal(err)
	}
	if took > 2*time.Second {
		t.Fatalf("reader open took %s", took)
	}
	if len(got.Blocks) == 0 || len(got.Blocks) != len(want.Blocks) {
		t.Fatalf("reader saw %d blocks, writer %d", len(got.Blocks), len(want.Blocks))
	}
	for i := range got.Blocks {
		if got.Blocks[i].Height != want.Blocks[i].Height || got.Blocks[i].Status != want.Blocks[i].Status {
			t.Fatalf("block %d: %+v vs %+v", i, got.Blocks[i], want.Blocks[i])
		}
	}
	log, _ := os.ReadFile(filepath.Join(poolindex.CacheDirFor(dir), "cashtop.log"))
	if !strings.Contains(string(log), "mode=reader") {
		t.Fatalf("diagnostics lack the reader open: %q", log)
	}

	// With the cache held, the indexer has nothing it may own and fails.
	e = testEnv(vars)
	if code := runEnv([]string{"index", "--once"}, e); code != 1 || !strings.Contains(errOut(e), "another indexer is running for main") {
		t.Fatalf("index under lock: code=%d stderr=%q", code, errOut(e))
	}
}

// The long-running indexer stops cleanly when its signal context ends.
func TestIndexStopsOnSignal(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	e := testEnv(map[string]string{})
	e.signals = func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithTimeout(ctx, 300*time.Millisecond)
	}
	if code := runEnv([]string{"index", "--root", dir}, e); code != 0 || !strings.Contains(errOut(e), "stopping") {
		t.Fatalf("code=%d stderr=%q", code, errOut(e))
	}
}

// After the indexer rotates a configured pool's multi-day log, the pool
// still resolves while the live log is missing, and the dashboard resumes
// from the rotated file with the same blocks and no rescan.
func TestRotatedPoolStillOpens(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	tr, err := fixturegen.WriteTree(dir, 7, true)
	if err != nil {
		t.Fatal(err)
	}
	g := fixturegen.New(21, fixturegen.FixtureStart.Add(24*time.Hour))
	f, err := os.OpenFile(tr.LogPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range g.BlockCluster(950000, fixturegen.FullWorker(1, 0), "SV1") {
		f.WriteString(strings.TrimSuffix(l, "\n") + "\n")
	}
	f.Close()
	cf := &config.File{}
	cf.Upsert(config.Pool{Name: "main", Logs: filepath.Join(dir, "logs"), Rotate: config.RotateDaily})
	cp := filepath.Join(t.TempDir(), "cashtop.conf")
	if err := cf.Save(cp); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"CASHTOP_CONFIG": cp}

	e := testEnv(vars)
	if code := runEnv([]string{"--snapshot-once"}, e); code != 0 {
		t.Fatal(errOut(e))
	}
	var want ui.Snapshot
	if err := json.Unmarshal([]byte(out(e)), &want); err != nil {
		t.Fatal(err)
	}

	e = testEnv(vars)
	if code := runEnv([]string{"index", "--once"}, e); code != 0 || !strings.Contains(errOut(e), "rotated ") {
		t.Fatalf("index: code=%d stderr=%q", code, errOut(e))
	}
	if _, err := os.Stat(tr.LogPath + ".20260116"); err != nil {
		t.Fatalf("rotated name: %v", err)
	}

	e = testEnv(vars)
	if code := runEnv([]string{"--snapshot-once"}, e); code != 0 {
		t.Fatalf("open after rotation: code=%d stderr=%q", code, errOut(e))
	}
	var got ui.Snapshot
	if err := json.Unmarshal([]byte(out(e)), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Blocks) == 0 || len(got.Blocks) != len(want.Blocks) {
		t.Fatalf("blocks after rotation: %d, before %d", len(got.Blocks), len(want.Blocks))
	}
	log, _ := os.ReadFile(filepath.Join(poolindex.CacheDirFor(dir), "cashtop.log"))
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, "rescanned=false") || !strings.Contains(last, `resumed="cashstratum.log.20260116"`) {
		t.Fatalf("last open: %q", last)
	}
}
