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
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/events"
	"github.com/cashstratum/cashtop/v2/internal/feed"
	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/poolindex/tail"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

func TestFeedTagCoversEveryStyle(t *testing.T) {
	want := map[feed.Style]string{
		feed.StyleConnect: "AUTH", feed.StyleDrop: "DROP", feed.StyleFlap: "FLAP", feed.StylePool: "POOL",
		feed.StylePoolAlert: "POOL", feed.StyleDim: "", feed.StyleBlockBad: "BLOCK", feed.StyleBlockGood: "BLOCK",
		feed.StyleNewBlock: "NET", feed.StyleNetDiff: "DIFF", feed.StyleError: "ERR", feed.StyleAddr: "USER",
	}
	for s, tag := range want {
		if got, _ := feedTag(feed.Row{Style: s}); got != tag {
			t.Errorf("style %v: %q, want %q", s, got, tag)
		}
	}
	if tag, pal := feedTag(feed.Row{Style: feed.Style(-1)}); tag != "" || pal != 0 {
		t.Fatalf("unknown style: %q %d", tag, pal)
	}
}

func TestVirtualOffsetsAcrossFiles(t *testing.T) {
	a := &App{bases: map[uint64]int64{}}
	if got := a.vOff(tail.Line{Offset: 17}); got != 17 {
		t.Fatalf("no inode: %d", got)
	}
	for ino := uint64(1); ino <= 6; ino++ {
		a.vOff(tail.Line{Inode: ino, Offset: 1, End: 100})
	}
	if len(a.bases) > 4 {
		t.Fatalf("%d files tracked", len(a.bases))
	}
	// The live file keeps its base.
	before := a.vOff(tail.Line{Inode: 6, Offset: 5, End: 100})
	if again := a.vOff(tail.Line{Inode: 6, Offset: 5, End: 100}); again != before {
		t.Fatalf("%d != %d", again, before)
	}
}

func TestEvTimeAppendFeedAndBlockRow(t *testing.T) {
	now := time.Unix(100, 0)
	if got := evTime(poolfmt.Event{}, func() time.Time { return now }); !got.Equal(now) {
		t.Fatal(got)
	}
	ev := poolfmt.Event{HasTime: true, Time: time.Unix(5, 0)}
	if got := evTime(ev, func() time.Time { return now }); !got.Equal(ev.Time) {
		t.Fatal(got)
	}
	a := &App{}
	rows := make([]ui.FeedRow, maxFeed+10)
	a.appendFeed(rows)
	if len(a.feed) != maxFeed {
		t.Fatalf("feed %d", len(a.feed))
	}
	if r := blockRow(events.BlockFound{Height: 5, HasReward: true, Reward: 3.125}); r.Reward != 312500000 {
		t.Fatalf("reward %d", r.Reward)
	}
}

func TestResolveRootAndHasLogEdges(t *testing.T) {
	if hasLog("", "x.conf") {
		t.Fatal("empty dir has a log")
	}
	bare := t.TempDir()
	root, _, err := ResolveRoot(bare, "", func(string) string { return "" })
	if err != nil || root != bare {
		t.Fatalf("%q %v", root, err)
	}
	if got := ResolveLogPath("/r", "", "rel.log"); !filepath.IsAbs(got) {
		t.Fatal(got)
	}
}

func TestReadRetryBranches(t *testing.T) {
	parse := func(r io.Reader) (string, error) {
		b, _ := io.ReadAll(r)
		if len(b) == 0 {
			return "", errors.New("empty")
		}
		return string(b), nil
	}
	always := func(string) bool { return true }
	dir := t.TempDir()
	if _, err := readRetry(filepath.Join(dir, "none"), parse, always); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	// A directory cannot be read, and the retry fails the same way.
	if _, err := readRetry(dir, parse, always); err == nil {
		t.Fatal("directory read")
	}
	f := filepath.Join(dir, "f")
	os.WriteFile(f, []byte("x"), 0o644)
	if _, err := readRetry(f, parse, func(string) bool { return false }); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatal(err)
	}
	if v, err := readRetry(f, parse, always); err != nil || v != "x" {
		t.Fatal(v, err)
	}
}

func TestShareDirAndTailHelpers(t *testing.T) {
	if h, d := newestShareDir(filepath.Join(t.TempDir(), "missing")); h != 0 || d != "" {
		t.Fatal(h, d)
	}
	logs := t.TempDir()
	for _, n := range []string{"zzzzzzzz", "0000000a", "short"} {
		os.Mkdir(filepath.Join(logs, n), 0o755)
	}
	if h, _ := newestShareDir(logs); h != 10 {
		t.Fatalf("newest %d", h)
	}
	scanTail(filepath.Join(logs, "missing"), 10, func(poolfmt.Share) { t.Fatal("share from nothing") })
	if _, ok := shareTime(poolfmt.Share{CreateDate: "garbage"}); ok {
		t.Fatal("garbage time accepted")
	}
	if _, ok := shareTime(poolfmt.Share{CreateDate: "0,0"}); ok {
		t.Fatal("zero time accepted")
	}
	// Only the tail of a big file is parsed.
	big := filepath.Join(logs, "big.sharelog")
	var b bytes.Buffer
	for range 200 {
		b.WriteString(`{"workinfoid":1,"diff":1,"sdiff":1,"result":true,"createdate":"1700000000,0","workername":"w","username":"u"}` + "\n")
	}
	os.WriteFile(big, b.Bytes(), 0o644)
	n := 0
	scanTail(big, 1000, func(poolfmt.Share) { n++ })
	if n == 0 || n >= 200 {
		t.Fatalf("tail parsed %d shares", n)
	}
}

type noSysInfo struct{ fs.FileInfo }

func (noSysInfo) Sys() any { return nil }

func TestFileInodeWithoutSys(t *testing.T) {
	st, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if fileInode(st) == 0 {
		t.Fatal("no inode for a real file")
	}
	if fileInode(noSysInfo{st}) != 0 {
		t.Fatal("inode from nothing")
	}
}

func TestIndexStatusStates(t *testing.T) {
	tr, dir := tree(t, true)
	a := open(t, dir)
	a.cfg.Caps.Glyphs = termcap.ASCII
	a.catching.Store(true)
	if got := a.indexStatus(poolindex.View{}); got != "catching up" {
		t.Fatalf("small gap: %q", got)
	}
	big := make([]byte, 3<<20)
	for i := range big {
		big[i] = '\n'
	}
	appendLog(t, tr.LogPath, []string{string(big)})
	if got := a.indexStatus(poolindex.View{}); !strings.Contains(got, "catching up - ") || !strings.Contains(got, "MB behind") {
		t.Fatalf("large gap: %q", got)
	}
	a.catching.Store(false)

	// A reader of a cache nobody has written yet.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	_, dir2 := tree(t, true)
	r, err := Open(Config{Root: dir2, Mode: poolindex.ModeReader, NoNode: true, Headless: true, Log: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got := r.indexStatus(r.index().Snapshot()); got != "waiting for the indexer" {
		t.Fatalf("empty reader: %q", got)
	}
}

func TestCatchUpFailureAndClosedApp(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	_, dir := tree(t, true)
	a, err := Open(Config{Root: dir, NoNode: true, Headless: true, Log: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	orig := openIndex
	defer func() { openIndex = orig }()
	openIndex = func(poolindex.Options) (*poolindex.Index, error) { return nil, errors.New("boom") }
	a.caughtUp = make(chan struct{})
	a.catching.Store(true)
	a.catchUp(poolindex.Options{})
	if a.catching.Load() {
		t.Fatal("still catching up after a failure")
	}
	// An index that arrives after the app closed is closed again, not adopted.
	openIndex = orig
	a2, err := Open(Config{Root: dir, NoNode: true, Headless: true, Memory: true, Log: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	a2.Close()
	a2.caughtUp = make(chan struct{})
	a2.catchUp(poolindex.Options{Root: dir, Memory: true})
}

func TestRefreshFilesKeepsLastGoodValues(t *testing.T) {
	_, dir := tree(t, true)
	a := open(t, dir)
	users := filepath.Join(dir, "logs", "users")
	os.Mkdir(filepath.Join(users, "subdir"), 0o755)
	ents, _ := os.ReadDir(users)
	var victim string
	for _, e := range ents {
		if !e.IsDir() {
			victim = filepath.Join(users, e.Name())
			break
		}
	}
	a.refreshFiles()
	os.WriteFile(victim, []byte("{not json"), 0o644)
	a.refreshFiles()
	if len(a.stats.users) == 0 {
		t.Fatal("users lost on a torn read")
	}
	// A new unparsable user file has no previous value to keep.
	os.WriteFile(filepath.Join(users, "brandnew"), []byte("{not json"), 0o644)
	a.refreshFiles()
	if _, ok := a.stats.users["brandnew"]; ok {
		t.Fatal("garbage user accepted")
	}
	// A pool.status without any usable field is incomplete and keeps the old one.
	os.WriteFile(filepath.Join(dir, "logs", "pool", "pool.status"), []byte("{}\n"), 0o644)
	a.refreshFiles()
	if !a.stats.hasPool {
		t.Fatal("pool status dropped")
	}
}

func TestRecentSharesAndSubmitsAreBounded(t *testing.T) {
	_, dir := tree(t, false)
	nd := filepath.Join(dir, "logs", "7fffffff")
	os.MkdirAll(nd, 0o755)
	var b bytes.Buffer
	for i := range maxRecent + 100 {
		b.WriteString(`{"username":"u","createdate":"` + strconv.Itoa(1_800_000_000+i) + `,0"}` + "\n")
	}
	os.WriteFile(filepath.Join(nd, "0000000000000001.sharelog"), b.Bytes(), 0o644)
	a := open(t, dir)
	a.refreshFiles()
	if len(a.stats.recent) != maxRecent {
		t.Fatalf("recent %d", len(a.stats.recent))
	}
	if d := a.Address("u"); len(d.Submits) != 50 {
		t.Fatalf("submits %d", len(d.Submits))
	}
}

func TestNetworkDiffFallbacksAndUnix(t *testing.T) {
	a := &App{}
	if a.networkDiffLocked() != 0 {
		t.Fatal("diff from nothing")
	}
	a.net.RPCOK, a.net.Difficulty = true, 7
	if a.networkDiffLocked() != 7 {
		t.Fatal("rpc diff")
	}
	a.net.RPCOK = false
	a.stats.pool = poolfmt.PoolStatus{Diff: 10, Accepted: 50}
	if got := a.networkDiffLocked(); got != 500 {
		t.Fatalf("pool-derived diff %v", got)
	}
	if !unix(poolfmt.Opt[int64]{}).IsZero() {
		t.Fatal("unset time")
	}
	if unix(poolfmt.Opt[int64]{OK: true, V: 5}).Unix() != 5 {
		t.Fatal("set time")
	}
}

func TestNoteLogDiffAndStepIdle(t *testing.T) {
	_, dir := tree(t, true)
	a := open(t, dir)
	before := a.nb.logDiff
	a.noteLogDiff(0, time.Now())
	if a.nb.logDiff != before {
		t.Fatal("zero diff noted")
	}
	now := time.Now()
	a.nb.tipTime = now
	if m, ok := a.noteNetworkBlock("hash-x", now.Add(time.Hour)); ok && m.Gap != time.Hour {
		t.Fatalf("gap %v", m.Gap)
	}
	_ = a.Step()
	_ = a.Step()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.Run(ctx, func(tea.Msg) {})
}
