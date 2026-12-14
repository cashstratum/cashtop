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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/fixturegen"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

// logLines collects service log lines.
type logLines struct {
	mu    sync.Mutex
	lines []string
}

func (l *logLines) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logLines) has(sub string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.lines {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func (l *logLines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

type blockKey struct {
	Height int64
	Status string
}

// openView opens the cache as its owner and returns its blocks and Info.
func openView(t *testing.T, dir, logPath string) ([]blockKey, poolindex.Info) {
	t.Helper()
	ix, err := poolindex.Open(poolindex.Options{Root: dir, LogPath: logPath, Mode: poolindex.ModeWriter})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	var out []blockKey
	for _, b := range ix.Snapshot().Blocks {
		out = append(out, blockKey{b.Height, b.Status})
	}
	return out, ix.Info()
}

// The indexer renames a due log only after reading all of it, compresses it
// once the pool has had time to reopen its log, and the index resumes across
// both without a rescan or any change to its blocks.
func TestServiceRotatesWithoutRescan(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	before, _ := openView(t, dir, tr.LogPath)
	if len(before) == 0 {
		t.Fatal("fixture has no blocks")
	}

	var lg logLines
	opts := ServiceOptions{Once: true, Logf: lg.logf, NoNode: true, LogrotateDirs: []string{t.TempDir()},
		Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: "daily", Compress: "gzip"}}}
	if err := RunService(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if !lg.has("rotated ") {
		t.Fatalf("no rotation:\n%s", lg.String())
	}
	if _, err := os.Stat(tr.LogPath); !os.IsNotExist(err) {
		t.Fatalf("live log still at its path: %v", err)
	}
	plain, _ := filepath.Glob(tr.LogPath + ".2026*")
	if len(plain) != 1 || strings.HasSuffix(plain[0], ".gz") {
		t.Fatalf("rotated files: %v", plain)
	}
	after, info := openView(t, dir, tr.LogPath)
	if info.Rescanned || info.Resumed == "" {
		t.Fatalf("open after the rename: %+v", info)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("blocks changed by the rename:\n%v\n%v", before, after)
	}

	// Past the reopen wait the rotated log is compressed, and the next
	// pass is quiet about the live log the stopped pool never recreated.
	lg = logLines{}
	opts.Logf = lg.logf
	opts.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if err := RunService(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if !lg.has("compressed ") || !lg.has("rescanned=false") || lg.has("failed") {
		t.Fatalf("second pass:\n%s", lg.String())
	}
	gz, _ := filepath.Glob(tr.LogPath + ".2026*")
	if len(gz) != 1 || !strings.HasSuffix(gz[0], ".gz") {
		t.Fatalf("rotated files after compression: %v", gz)
	}
	last, info := openView(t, dir, tr.LogPath)
	if info.Rescanned {
		t.Fatalf("open after compression rescanned: %+v", info)
	}
	if !reflect.DeepEqual(before, last) {
		t.Fatalf("blocks changed by the compression:\n%v\n%v", before, last)
	}
}

// A logrotate stanza that covers the log turns rotation off for that pool.
func TestServiceRefusesForeignRotator(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, false)
	lr := t.TempDir()
	stanza := tr.LogPath + " {\n  daily\n}\n"
	if err := os.WriteFile(filepath.Join(lr, "pool"), []byte(stanza), 0o644); err != nil {
		t.Fatal(err)
	}
	var lg logLines
	err := RunService(context.Background(), ServiceOptions{Once: true, Logf: lg.logf, NoNode: true, LogrotateDirs: []string{lr},
		Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: "daily", Compress: "gzip"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !lg.has("rotation disabled") {
		t.Fatalf("no refusal logged:\n%s", lg.String())
	}
	if _, err := os.Stat(tr.LogPath); err != nil {
		t.Fatalf("log renamed despite logrotate: %v", err)
	}
}

// A pool whose cache another indexer owns is skipped; with nothing left the
// service fails.
func TestServiceSkipsLockedPool(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, false)
	held, err := poolindex.Open(poolindex.Options{Root: dir, LogPath: tr.LogPath, Mode: poolindex.ModeWriter})
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	var lg logLines
	err = RunService(context.Background(), ServiceOptions{Once: true, Logf: lg.logf, NoNode: true,
		Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: "off"}}})
	if !errors.Is(err, ErrNothingIndexed) || !lg.has("another indexer is running for main") {
		t.Fatalf("err=%v\n%s", err, lg.String())
	}
}

// The service runs until its context ends and flushes on the way out.
func TestServiceStopsOnCancel(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	var lg logLines
	done := make(chan error, 1)
	go func() {
		done <- RunService(ctx, ServiceOptions{Logf: lg.logf, NoNode: true, Poll: 20 * time.Millisecond,
			Pools: []ServicePool{{Name: "main", Root: dir, LogPath: tr.LogPath, Rotate: "off"}}})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !lg.has("index open") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("service did not stop")
	}
	if !lg.has("stopping") {
		t.Fatalf("no stop line:\n%s", lg.String())
	}
}

// A background open returns from the cached state at once and serves
// snapshots while the catch-up is still running; when it ends, the App
// moves to the caught-up index.
func TestBackgroundOpenDrawsFirst(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	warm := openCached(t, dir)
	cached := len(warm.Snapshot().Blocks)
	warm.Close()

	g := fixturegen.New(21, fixturegen.FixtureStart.Add(24*time.Hour))
	appendLog(t, tr.LogPath, withNewlines(g.BlockCluster(950000, fixturegen.FullWorker(1, 0), "SV1")))

	release := make(chan struct{})
	orig := openIndex
	openIndex = func(opt poolindex.Options) (*poolindex.Index, error) {
		if opt.Mode == poolindex.ModeWriter {
			<-release
		}
		return orig(opt)
	}
	t.Cleanup(func() { openIndex = orig })

	a, err := Open(Config{Root: dir, NoNode: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if !a.CatchingUp() || a.IndexInfo().Mode != poolindex.ModeReader {
		t.Fatalf("catching=%v info=%+v", a.CatchingUp(), a.IndexInfo())
	}
	got := make(chan ui.Snapshot, 1)
	go func() { got <- a.Snapshot() }()
	select {
	case s := <-got:
		if len(s.Blocks) != cached || !strings.HasPrefix(s.IndexStatus, "catching up") {
			t.Fatalf("first frame: %d blocks (cached %d), status %q", len(s.Blocks), cached, s.IndexStatus)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("snapshot blocked on the catch-up")
	}

	close(release)
	select {
	case <-a.CaughtUp():
	case <-time.After(10 * time.Second):
		t.Fatal("catch-up did not finish")
	}
	if a.CatchingUp() || a.IndexInfo().Mode != poolindex.ModeWriter {
		t.Fatalf("after catch-up: %+v", a.IndexInfo())
	}
	s := a.Snapshot()
	if len(s.Blocks) != cached+1 || s.IndexStatus != "" {
		t.Fatalf("after catch-up: %d blocks (want %d), status %q", len(s.Blocks), cached+1, s.IndexStatus)
	}
}

// With an indexer owning the cache the background catch-up stands down and
// the App follows the cache as a reader.
func TestBackgroundOpenStaysReaderUnderIndexer(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tr, dir := tree(t, true)
	held, err := poolindex.Open(poolindex.Options{Root: dir, LogPath: tr.LogPath, Mode: poolindex.ModeWriter})
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	want := len(held.Snapshot().Blocks)
	a, err := Open(Config{Root: dir, NoNode: true, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	<-a.CaughtUp()
	if a.IndexInfo().Mode != poolindex.ModeReader || len(a.Snapshot().Blocks) != want {
		t.Fatalf("info %+v, %d blocks (want %d)", a.IndexInfo(), len(a.Snapshot().Blocks), want)
	}
}

// After the pool's log is renamed away, a solve in the new log still
// announces: the feed's offsets keep growing across files.
func TestFeedAnnouncesAfterRotation(t *testing.T) {
	tr, dir := tree(t, true)
	a := open(t, dir)
	defer a.Close()
	if err := os.Rename(tr.LogPath, tr.LogPath+".20260115"); err != nil {
		t.Fatal(err)
	}
	g := fixturegen.New(21, fixturegen.FixtureStart.Add(24*time.Hour))
	lines := withNewlines(g.BlockCluster(950000, fixturegen.FullWorker(1, 0), "SV1"))
	if err := os.WriteFile(tr.LogPath, []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	var msgs []tea.Msg
	for range 3 {
		msgs = append(msgs, a.Step()...)
	}
	if n := count[ui.BlockFoundMsg](msgs); n != 1 {
		t.Fatalf("%d block announcements after the rotation", n)
	}
}

func withNewlines(ls []string) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = strings.TrimSuffix(l, "\n") + "\n"
	}
	return out
}
