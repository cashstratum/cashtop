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
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/config"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
)

func TestDemoFlagStringAndSet(t *testing.T) {
	if got := (demoFlag{}).String(); got != "false" {
		t.Fatalf("nil options: %q", got)
	}
	o := &options{}
	f := demoFlag{o}
	if f.String() != "false" {
		t.Fatalf("off: %q", f.String())
	}
	for _, v := range []string{"1", "true", "T"} {
		if err := f.Set(v); err != nil || !o.demo || o.demoProfile != "" || f.String() != "true" {
			t.Fatalf("%s: %+v %v", v, o, err)
		}
	}
	if err := f.Set("showcase"); err != nil || f.String() != "showcase" {
		t.Fatalf("showcase: %+v %v", o, err)
	}
	if err := f.Set("false"); err != nil || o.demo || f.String() != "false" {
		t.Fatalf("false: %+v %v", o, err)
	}
	if err := f.Set("bogus"); err == nil {
		t.Fatal("unknown profile accepted")
	}
	if !f.IsBoolFlag() {
		t.Fatal("not a bool flag")
	}
}

func TestParseArgsHelpWritesUsage(t *testing.T) {
	var b bytes.Buffer
	if _, err := parseArgs([]string{"-h"}, &b); err == nil || !strings.Contains(b.String(), "Usage:") {
		t.Fatalf("err=%v out=%q", err, b.String())
	}
}

func TestPrintFrameErrors(t *testing.T) {
	caps := termcap.Caps{}
	if err := printFrame(options{size: "bad", theme: "cashgreen"}, caps, io.Discard); err == nil {
		t.Fatal("bad size accepted")
	}
	if err := printFrame(options{size: "80x24", theme: "nope"}, caps, io.Discard); err == nil {
		t.Fatal("bad theme accepted")
	}
	if err := printFrame(options{size: "80x24", theme: "cashgreen", renderFrame: "no-such-frame"}, caps, io.Discard); err == nil {
		t.Fatal("bad frame accepted")
	}
	if err := printFrame(options{size: "80x24", theme: "cashgreen", renderFrame: "dashboard"}, caps, failWriter{}); err == nil {
		t.Fatal("write error swallowed")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestConfigPathOrder(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if got := configPath(get(map[string]string{"CASHTOP_CONFIG": "/c.conf", "HOME": "/h"})); got != "/c.conf" {
		t.Fatal(got)
	}
	if got := configPath(get(map[string]string{"XDG_CONFIG_HOME": "/x", "HOME": "/h"})); got != "/x/cashtop/cashtop.conf" {
		t.Fatal(got)
	}
	if got := configPath(get(map[string]string{"HOME": "/h"})); got != "/h/.config/cashtop/cashtop.conf" {
		t.Fatal(got)
	}
	if got := configPath(get(nil)); got != "" {
		t.Fatal(got)
	}
	if f, err := loadConfig(""); f != nil || err != nil {
		t.Fatal(f, err)
	}
}

func TestPickPoolErrors(t *testing.T) {
	if _, err := pickPool(nil, "", "x"); err == nil || !strings.Contains(err.Error(), "cashtop.conf") {
		t.Fatal(err)
	}
	if _, err := pickPool(nil, "/tmp/c.conf", "x"); err == nil || !strings.Contains(err.Error(), "/tmp/c.conf") {
		t.Fatal(err)
	}
	if _, err := pickPool(&config.File{Path: "/p"}, "/p", "x"); err == nil || !strings.Contains(err.Error(), "none") {
		t.Fatal(err)
	}
}

func TestRotatedLiveVariants(t *testing.T) {
	if _, ok := rotatedLive(filepath.Join(t.TempDir(), "missing")); ok {
		t.Fatal("missing dir")
	}
	empty := t.TempDir()
	if _, ok := rotatedLive(empty); ok {
		t.Fatal("empty dir")
	}
	// A directory named like a rotated log does not count.
	if err := os.Mkdir(filepath.Join(empty, "cashstratum.log.20260101"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := rotatedLive(empty); ok {
		t.Fatal("directory counted")
	}
	odd := t.TempDir()
	for _, n := range []string{"zeta.log.20260101", "alpha.log.20260102.gz", "alpha.log.20260103"} {
		if err := os.WriteFile(filepath.Join(odd, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if p, ok := rotatedLive(odd); !ok || p != filepath.Join(odd, "alpha.log") {
		t.Fatalf("odd names: %q %v", p, ok)
	}
	ck := t.TempDir()
	os.WriteFile(filepath.Join(ck, "ckpool.log.20260101"), nil, 0o644)
	if p, ok := rotatedLive(ck); !ok || p != filepath.Join(ck, "ckpool.log") {
		t.Fatalf("ckpool: %q %v", p, ok)
	}
}

func TestOverrideAndPoolTargetLogs(t *testing.T) {
	base := target{name: "p", root: "/a", logs: "/a/mylogs", conf: "/a/x.conf", log: "/a/mylogs/x.log"}
	got := options{root: "/b"}.override(base)
	if got.root != "/b" || got.log != "" || got.logs != "" {
		t.Fatalf("--root: %+v", got)
	}
	got = options{root: "/b", logPath: "/b/l.log"}.override(base)
	if got.log != "/b/l.log" {
		t.Fatalf("--root --log: %+v", got)
	}
	got = options{conf: "/c.conf"}.override(base)
	if got.conf != "/c.conf" || got.root != "/a" || got.logs != "/a/mylogs" {
		t.Fatalf("--conf: %+v", got)
	}

	dir := fixtureTree(t)
	mylogs := filepath.Join(dir, "mylogs")
	if err := os.Rename(filepath.Join(dir, "logs"), mylogs); err != nil {
		t.Fatal(err)
	}
	tg, err := poolTarget(config.Pool{Name: "main", Logs: mylogs})
	if err != nil || tg.logs != mylogs || tg.root != dir || tg.log != filepath.Join(mylogs, "cashstratum.log") {
		t.Fatalf("poolTarget: %+v %v", tg, err)
	}
	sp := servicePool(tg, config.Pool{Name: "main"})
	if sp.LogsDir != mylogs || sp.Root != dir {
		t.Fatalf("servicePool: %+v", sp)
	}
}

func TestDetectTargetFromLogFlag(t *testing.T) {
	dir := fixtureTree(t)
	tg, err := detectTarget(options{logPath: filepath.Join(dir, "logs", "cashstratum.log")}, func(string) string { return "" })
	if err != nil || tg.root != dir {
		t.Fatalf("%+v %v", tg, err)
	}
	if _, err := detectTarget(options{}, func(string) string { return "" }); err == nil {
		t.Fatal("nothing to detect accepted")
	}
}

func TestSuggestLogs(t *testing.T) {
	home := t.TempDir()
	pool := filepath.Join(home, "pool", "logs")
	if err := os.MkdirAll(pool, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pool, "cashstratum.log"), []byte("[2026-01-31 12:00:00.123] hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "bare", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := suggestLogs(func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	})
	if len(got) < 1 || got[0] != pool {
		t.Fatalf("suggestions %v", got)
	}
	_ = suggestLogs(func(string) string { return "" })
}

func TestSetupErrors(t *testing.T) {
	e := testEnv(nil)
	if _, err := setup(nil, "", e); err == nil {
		t.Fatal("no path accepted")
	}
	// No stdin at all: the prompt reports the cancelled setup.
	if _, err := setup(nil, filepath.Join(t.TempDir(), "c.conf"), e); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatal(err)
	}
	// An unwritable config path fails after the answer is accepted.
	dir := fixtureTree(t)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o644)
	e.stdin = strings.NewReader(filepath.Join(dir, "logs") + "\n\n")
	if _, err := setup(nil, filepath.Join(blocker, "sub", "c.conf"), e); err == nil {
		t.Fatal("save error swallowed")
	}
}

func TestRunInitErrors(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.conf")
	os.WriteFile(bad, []byte("this is = not [valid\n[[["), 0o644)
	e := testEnv(map[string]string{"CASHTOP_CONFIG": bad})
	if code := runEnv([]string{"init"}, e); code != 2 {
		t.Fatalf("bad conf: %d %q", code, errOut(e))
	}
	e = testEnv(map[string]string{"CASHTOP_CONFIG": filepath.Join(t.TempDir(), "c.conf")})
	if code := runEnv([]string{"init"}, e); code != 1 || !strings.Contains(errOut(e), "cancelled") {
		t.Fatalf("eof: %d %q", code, errOut(e))
	}
}

func TestRunEnvEarlyExits(t *testing.T) {
	e := testEnv(nil)
	if code := runEnv([]string{"--help"}, e); code != 0 {
		t.Fatal(code)
	}
	e = testEnv(nil)
	if code := runEnv([]string{"--bogus"}, e); code != 2 || !strings.Contains(errOut(e), "cashtop:") {
		t.Fatalf("%d %q", code, errOut(e))
	}
	e = testEnv(nil)
	if code := runEnv([]string{"help"}, e); code != 0 || !strings.Contains(out(e), "Usage:") {
		t.Fatalf("help: %d %q", code, out(e))
	}
	e = testEnv(nil)
	if code := runEnv([]string{"--demo", "--render-frame", "no-such-frame"}, e); code != 2 {
		t.Fatalf("render error: %d %q", code, errOut(e))
	}
	e = testEnv(nil)
	if code := runEnv([]string{"--demo", "--render-frame", "dashboard", "--size", "100x30"}, e); code != 0 || out(e) == "" {
		t.Fatalf("render: %d %q", code, errOut(e))
	}
}

func TestRunEnvResolveErrors(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.conf")
	os.WriteFile(bad, []byte("[[["), 0o644)
	e := testEnv(map[string]string{"CASHTOP_CONFIG": bad})
	if code := runEnv([]string{"--snapshot-once"}, e); code != 2 {
		t.Fatalf("%d %q", code, errOut(e))
	}
	// A configured pool that names no readable logs.
	cp := writeConf(t, map[string]string{"main": filepath.Join(t.TempDir(), "missing")}, "main")
	for _, args := range [][]string{{"--snapshot-once"}, {"main", "--snapshot-once"}} {
		e = testEnv(map[string]string{"CASHTOP_CONFIG": cp})
		if code := runEnv(args, e); code != 2 || !strings.Contains(errOut(e), "pool main") {
			t.Fatalf("%v: %d %q", args, code, errOut(e))
		}
	}
}

func TestResolveTUISetupFailure(t *testing.T) {
	// On a terminal with nothing to detect, a failing setup is reported.
	e := testEnv(map[string]string{"CASHTOP_CONFIG": filepath.Join(t.TempDir(), "n.conf"), "HOME": t.TempDir()})
	e.tty = true
	e.stdin = strings.NewReader("")
	if _, err := resolveTUI(options{}, e); err == nil {
		t.Fatal("cancelled setup accepted")
	}
}

func TestIndexTargetsBranches(t *testing.T) {
	e := testEnv(map[string]string{"HOME": t.TempDir()})
	if _, err := indexTargets(options{conf: "/nowhere/x.conf"}, e); err == nil {
		t.Fatal("explicit pool without a root accepted")
	}
	dir := fixtureTree(t)
	pools, err := indexTargets(options{root: dir}, e)
	if err != nil || len(pools) != 1 {
		t.Fatalf("explicit: %v %v", pools, err)
	}
	// No config: the detected pool.
	e = testEnv(map[string]string{"CASHTOP_CONFIG": filepath.Join(t.TempDir(), "none.conf"), "HOME": t.TempDir()})
	if _, err := indexTargets(options{}, e); err == nil {
		t.Fatal("nothing to detect accepted")
	}
	e = testEnv(map[string]string{"CASHTOP_CONFIG": filepath.Join(t.TempDir(), "none.conf"), "CASHSTRATUM_LOG_PATH": filepath.Join(dir, "logs", "cashstratum.log")})
	if pools, err := indexTargets(options{}, e); err != nil || len(pools) != 1 {
		t.Fatalf("detected: %v %v", pools, err)
	}
	// A broken config.
	bad := filepath.Join(t.TempDir(), "bad.conf")
	os.WriteFile(bad, []byte("[[["), 0o644)
	e = testEnv(map[string]string{"CASHTOP_CONFIG": bad})
	if _, err := indexTargets(options{}, e); err == nil {
		t.Fatal("bad config accepted")
	}
	// Only unreadable pools.
	cp := writeConf(t, map[string]string{"main": filepath.Join(t.TempDir(), "missing")}, "")
	e = testEnv(map[string]string{"CASHTOP_CONFIG": cp})
	if _, err := indexTargets(options{}, e); err == nil || !strings.Contains(errOut(e), "skipped") {
		t.Fatalf("%v %q", err, errOut(e))
	}
	if code := runEnv([]string{"index", "--once"}, e); code != 2 {
		t.Fatalf("runIndex: %d", code)
	}
}

func TestOpenLiveErrorsAndUnwritableCache(t *testing.T) {
	// A cache location that is a file: diagnostics are dropped, the app opens.
	blocker := filepath.Join(t.TempDir(), "cache")
	os.WriteFile(blocker, nil, 0o644)
	t.Setenv("XDG_CACHE_HOME", blocker)
	dir := fixtureTree(t)
	a, cleanup, err := openLive(target{root: dir}, termcap.Caps{}, false)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	_ = a
}

func TestIsTerminalAndMain(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if isTerminal(f) {
		t.Fatal("regular file is not a terminal")
	}
	f.Close()
	if isTerminal(f) {
		t.Fatal("closed file is not a terminal")
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	_ = isTerminal(null)

	oldArgs, oldExit := os.Args, osExit
	defer func() { os.Args, osExit = oldArgs, oldExit }()
	code := -1
	osExit = func(c int) { code = c }
	os.Args = []string{"cashtop", "version"}
	main()
	if code != 0 {
		t.Fatalf("main exit %d", code)
	}
}

func TestWaitForRewardsTimesOut(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	a, cleanup, err := openLive(target{root: dir}, termcap.Caps{}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	start := time.Now()
	waitForRewards(a, 120*time.Millisecond)
	if time.Since(start) > 5*time.Second {
		t.Fatal("did not stop at the deadline")
	}
}

func TestDashboardRunsAndQuits(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	for _, args := range [][]string{
		{"--demo", "--quiet"},
		{"--demo=showcase", "--quiet", "--replay-last-block"},
		{"--root", dir, "--quiet", "--replay-last-block"},
	} {
		e := testEnv(nil)
		e.programOpts = []tea.ProgramOption{tea.WithInput(nil), tea.WithOutput(io.Discard)}
		e.onProgram = func(p *tea.Program) { go func() { time.Sleep(300 * time.Millisecond); p.Quit() }() }
		if code := runEnv(args, e); code != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, errOut(e))
		}
	}
}

func TestDashboardProgramFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e := testEnv(nil)
	e.programOpts = []tea.ProgramOption{tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithContext(ctx)}
	if code := runEnv([]string{"--demo"}, e); code != 1 || !strings.Contains(errOut(e), "cashtop:") {
		t.Fatalf("code=%d stderr=%q", code, errOut(e))
	}
}

func TestOpenLiveFailsOnUnreadableLog(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := fixtureTree(t)
	// A directory where the log should be cannot be indexed.
	bad := filepath.Join(dir, "logs", "dir.log")
	if err := os.Mkdir(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := openLive(target{root: dir, log: bad}, termcap.Caps{}, false); err == nil {
		t.Fatal("directory log accepted")
	}
	e := testEnv(nil)
	if code := runEnv([]string{"--root", dir, "--log", bad, "--snapshot-once"}, e); code != 2 || !strings.Contains(errOut(e), "cashtop:") {
		t.Fatalf("code=%d stderr=%q", code, errOut(e))
	}
}

func TestSnapshotEncodeFailure(t *testing.T) {
	e := testEnv(nil)
	e.stdout = failWriter{}
	if code := runEnv([]string{"--demo", "--snapshot-once"}, e); code != 1 {
		t.Fatalf("code=%d stderr=%q", code, errOut(e))
	}
}

func TestRenderFrameAscii(t *testing.T) {
	e := testEnv(nil)
	if code := runEnv([]string{"--demo", "--ascii", "--render-frame", "dashboard"}, e); code != 0 || out(e) == "" {
		t.Fatalf("code=%d stderr=%q", code, errOut(e))
	}
}
