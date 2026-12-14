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

package rotate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// skipIfRoot skips tests that rely on permission bits, which root ignores.
func skipIfRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
}

// readOnlyDir makes dir unwritable for the duration of the test.
func readOnlyDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

// stubStable replaces sizeStable for one test.
func stubStable(t *testing.T, fn func(string) (bool, error)) {
	t.Helper()
	orig := sizeStable
	sizeStable = fn
	t.Cleanup(func() { sizeStable = orig })
}

func TestConfigDefaults(t *testing.T) {
	var c Config
	if d := time.Since(c.now()); d < 0 || d > time.Minute {
		t.Fatalf("default now is off: %v", d)
	}
	if c.reopenWait() != 65*time.Second {
		t.Fatalf("reopenWait %v", c.reopenWait())
	}
	c.ReopenWait = time.Second
	if c.reopenWait() != time.Second {
		t.Fatalf("reopenWait %v", c.reopenWait())
	}
	dirs := c.logrotateDirs()
	if len(dirs) != 2 || dirs[0] != "/etc/logrotate.d" || dirs[1] != "/etc/logrotate.conf" {
		t.Fatalf("logrotateDirs %v", dirs)
	}
	c.LogrotateDirs = []string{"/x"}
	if got := c.logrotateDirs(); len(got) != 1 || got[0] != "/x" {
		t.Fatalf("logrotateDirs %v", got)
	}
}

type noSysInfo struct{ os.FileInfo }

func (noSysInfo) Sys() any { return nil }

func TestInodeOf(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, "x")
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if inodeOf(fi) == 0 {
		t.Fatal("inode should be non-zero for a real file")
	}
	if got := inodeOf(noSysInfo{fi}); got != 0 {
		t.Fatalf("inode without Stat_t = %d", got)
	}
}

func TestLineDate(t *testing.T) {
	cases := []struct {
		in   string
		date string
		ok   bool
	}{
		{"[2026-12-13 10:00:00.000] x", "2026-12-13", true},
		{"[2026-12-13 10:00:00", "2026-12-13", true},
		{"short", "", false},
		{"(2026-12-13 10:00:00.000] x", "", false},
		{"[2026-13-45 10:00:00.000] x", "", false},
		{"[2026-12-13T10:00:00.000] x", "", false},
	}
	for _, c := range cases {
		d, ok := lineDate([]byte(c.in))
		if d != c.date || ok != c.ok {
			t.Errorf("lineDate(%q) = %q,%v want %q,%v", c.in, d, ok, c.date, c.ok)
		}
	}
}

func TestDueEdgeCases(t *testing.T) {
	cfg := newCfg(t)

	// missing file is an error, not "not due"
	if due, _, err := Due(cfg); err == nil || due || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing: due=%v err=%v", due, err)
	}

	// empty file
	write(t, cfg.Path, "")
	if due, _, err := Due(cfg); due || err != nil {
		t.Fatalf("empty: due=%v err=%v", due, err)
	}

	// unparseable first line, even with old lines after it
	write(t, cfg.Path, "garbage first line\n"+line("2026-12-10", 1))
	if due, _, err := Due(cfg); due || err != nil {
		t.Fatalf("garbage: due=%v err=%v", due, err)
	}

	// a path that opens but cannot be read (a directory)
	dir := filepath.Join(t.TempDir(), "dirlog")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	dcfg := cfg
	dcfg.Path = dir
	if _, _, err := Due(dcfg); err == nil {
		t.Fatal("directory path should fail")
	}
}

func TestDueCollisionPlainAndGz(t *testing.T) {
	cfg := newCfg(t)
	write(t, cfg.Path, line("2026-12-12", 1)+line("2026-12-14", 2))
	write(t, cfg.Path+".20261212", "x")
	write(t, cfg.Path+".20261212.1.gz", "x")
	_, target, err := Due(cfg)
	if err != nil || target != cfg.Path+".20261212.2" {
		t.Fatalf("target=%q err=%v", target, err)
	}
}

func TestFirstAndLastDateReadErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	write(t, p, line("2026-12-12", 1))
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, _, err := firstDate(f); err == nil {
		t.Fatal("firstDate on a closed file should fail")
	}
	if _, _, err := lastDateBefore(f, 10, "2026-12-14"); err == nil {
		t.Fatal("lastDateBefore on a closed file should fail")
	}
}

func TestLastDateBeforeScan(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	var b strings.Builder
	for i := 0; i < 20000; i++ {
		b.WriteString(line("2026-12-14", i))
	}
	write(t, p, b.String())
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// several chunks, none holding a line before the limit
	if size := int64(b.Len()); size <= 256<<10 {
		t.Fatalf("fixture too small: %d", size)
	}
	if d, ok, err := lastDateBefore(f, int64(b.Len()), "2026-12-14"); ok || err != nil || d != "" {
		t.Fatalf("got %q,%v,%v", d, ok, err)
	}
	// size zero scans nothing
	if _, ok, err := lastDateBefore(f, 0, "2026-12-15"); ok || err != nil {
		t.Fatalf("zero size: %v %v", ok, err)
	}
	// an old line in the first chunk of a multi-chunk file is still found
	var c strings.Builder
	c.WriteString(line("2026-12-01", 1))
	c.WriteString(b.String())
	write(t, p, c.String())
	g, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if d, ok, err := lastDateBefore(g, int64(c.Len()), "2026-12-14"); !ok || err != nil || d != "2026-12-01" {
		t.Fatalf("got %q,%v,%v", d, ok, err)
	}
}

func TestForeignRotatorForms(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Path: "/var/log/pool/cashstratum.log"}
	conf := func(name, body string) string {
		p := filepath.Join(dir, name)
		write(t, p, body)
		return p
	}

	// missing path and an unreadable file both mean "not covered"
	cfg.LogrotateDirs = []string{filepath.Join(dir, "absent")}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("missing path matched")
	}

	// a directory holding a sub-directory (skipped) and a non-matching file
	sub := filepath.Join(dir, "d")
	if err := os.MkdirAll(filepath.Join(sub, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sub, "other"), "/var/log/other.log {\n  daily\n}\n")
	cfg.LogrotateDirs = []string{sub}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("unrelated stanza matched")
	}
	hit := filepath.Join(sub, "pool")
	write(t, hit, "# comment\n\n/var/log/pool/*.log {\n  daily\n}\n")
	if who, ok := ForeignRotator(cfg); !ok || who != hit {
		t.Fatalf("glob: %q %v", who, ok)
	}

	// a plain file, exact quoted path with several tokens
	f := conf("single.conf", "\"/var/log/a.log\" '/var/log/pool/cashstratum.log' {\n  weekly\n}\n")
	cfg.LogrotateDirs = []string{f}
	if who, ok := ForeignRotator(cfg); !ok || who != f {
		t.Fatalf("exact: %q %v", who, ok)
	}

	// paths inside a stanza body and relative tokens never count
	f = conf("body.conf", "/var/log/a.log {\n  postrotate\n    /var/log/pool/cashstratum.log\n  endscript\n}\nrelative.log {\n}\n")
	cfg.LogrotateDirs = []string{f}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("body path matched")
	}

	// nested braces keep the depth, so the second header still matches
	f = conf("nested.conf", "/var/log/a.log {\n  sharedscripts {\n  }\n}\n}\n/var/log/pool/cashstratum.log {\n}\n")
	cfg.LogrotateDirs = []string{f}
	if _, ok := ForeignRotator(cfg); !ok {
		t.Fatal("stanza after nested braces and a stray close was missed")
	}

	// bad glob pattern does not match and does not panic
	f = conf("badglob.conf", "/var/log/[ {\n}\n")
	cfg.LogrotateDirs = []string{f}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("malformed glob matched")
	}
}

func TestForeignRotatorUnreadable(t *testing.T) {
	skipIfRoot(t)
	dir := t.TempDir()
	cfg := Config{Path: "/var/log/pool/cashstratum.log"}

	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(locked, "pool"), "/var/log/pool/cashstratum.log {\n}\n")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	cfg.LogrotateDirs = []string{locked}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("unreadable directory matched")
	}

	file := filepath.Join(dir, "secret.conf")
	write(t, file, "/var/log/pool/cashstratum.log {\n}\n")
	if err := os.Chmod(file, 0o000); err != nil {
		t.Fatal(err)
	}
	cfg.LogrotateDirs = []string{file}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("unreadable file matched")
	}
}

func TestRotateErrors(t *testing.T) {
	cfg := newCfg(t)

	off := cfg
	off.Policy = PolicyOff
	if _, err := Rotate(off); !errors.Is(err, ErrPolicyOff) {
		t.Fatalf("policy off: %v", err)
	}

	// missing live file surfaces the Due error
	if _, err := Rotate(cfg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}

	write(t, cfg.Path, line("2026-12-14", 1))
	if _, err := Rotate(cfg); !errors.Is(err, ErrNotDue) {
		t.Fatalf("not due: %v", err)
	}

	// foreign rotator wins over everything else
	lr := filepath.Join(filepath.Dir(cfg.Path), "lr.conf")
	write(t, lr, cfg.Path+" {\n}\n")
	f := cfg
	f.LogrotateDirs = []string{lr}
	if _, err := Rotate(f); !errors.Is(err, ErrForeignRotator) || !strings.Contains(err.Error(), lr) {
		t.Fatalf("foreign: %v", err)
	}
}

func TestRotateRenameFails(t *testing.T) {
	skipIfRoot(t)
	cfg := newCfg(t)
	write(t, cfg.Path, line("2026-12-12", 1))
	readOnlyDir(t, filepath.Dir(cfg.Path))
	if _, err := Rotate(cfg); err == nil || errors.Is(err, ErrNotDue) {
		t.Fatalf("expected a rename error, got %v", err)
	}
	if _, err := os.Stat(cfg.Path); err != nil {
		t.Fatalf("live file must survive a failed rename: %v", err)
	}
}

func TestCompressReadyEdges(t *testing.T) {
	cfg := newCfg(t)
	dir := filepath.Dir(cfg.Path)
	old := testNow.Add(-2 * time.Hour)
	stubStable(t, func(string) (bool, error) { return true, nil })

	// compress=none does nothing, even for a missing directory
	none := cfg
	none.Compress = CompressNone
	none.Path = filepath.Join(dir, "missing", "x.log")
	if got, err := CompressReady(none); got != nil || err != nil {
		t.Fatalf("none: %v %v", got, err)
	}

	// unreadable (missing) directory
	bad := cfg
	bad.Path = filepath.Join(dir, "missing", "x.log")
	if _, err := CompressReady(bad); err == nil {
		t.Fatal("missing dir should error")
	}

	// directory named like a rotation, a non-matching name, and an existing .gz
	if err := os.Mkdir(cfg.Path+".20261201", 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, cfg.Path+".notes", "x")
	os.Chtimes(cfg.Path+".notes", old, old)
	skip := cfg.Path + ".20261202"
	write(t, skip, "plain")
	write(t, skip+".gz", "already")
	os.Chtimes(skip, old, old)
	if got, err := CompressReady(cfg); len(got) != 0 || err != nil {
		t.Fatalf("nothing should compress: %v %v", got, err)
	}
	if _, err := os.Stat(skip); err != nil {
		t.Fatalf("plain with existing .gz must stay: %v", err)
	}

	// the size probe failing leaves the file alone
	probe := cfg.Path + ".20261203"
	write(t, probe, "plain")
	os.Chtimes(probe, old, old)
	stubStable(t, func(string) (bool, error) { return false, errors.New("stat failed") })
	if got, err := CompressReady(cfg); len(got) != 0 || err != nil {
		t.Fatalf("probe error: %v %v", got, err)
	}
}

func TestCompressReadyRelativePath(t *testing.T) {
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	stubStable(t, func(string) (bool, error) { return true, nil })

	old := testNow.Add(-2 * time.Hour)
	write(t, "pool.log.20261201", "data")
	os.Chtimes("pool.log.20261201", old, old)
	write(t, "pool.log.20261101.gz", "data")
	ancient := testNow.Add(-30 * 24 * time.Hour)
	os.Chtimes("pool.log.20261101.gz", ancient, ancient)

	cfg := Config{Path: "pool.log", Compress: CompressGzip, KeepDays: 7, Now: func() time.Time { return testNow }}
	got, err := CompressReady(cfg)
	if err != nil || len(got) != 1 || got[0] != "pool.log.20261201" {
		t.Fatalf("compress: %v %v", got, err)
	}
	gone, err := Prune(cfg)
	if err != nil || len(gone) != 1 || gone[0] != "pool.log.20261101.gz" {
		t.Fatalf("prune: %v %v", gone, err)
	}
}

func TestCompressReadyReportsGzipFailure(t *testing.T) {
	cfg := newCfg(t)
	src := cfg.Path + ".20261201"
	write(t, src, "data")
	old := testNow.Add(-2 * time.Hour)
	os.Chtimes(src, old, old)
	// a directory squatting on the temp name makes the open fail
	if err := os.Mkdir(src+".gz.tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	stubStable(t, func(string) (bool, error) { return true, nil })
	got, err := CompressReady(cfg)
	if err == nil || len(got) != 0 {
		t.Fatalf("got %v err %v", got, err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("source must survive: %v", err)
	}
}

func TestGzipFileFailures(t *testing.T) {
	dir := t.TempDir()
	now := testNow

	// source vanished
	if err := gzipFile(filepath.Join(dir, "absent"), now); err == nil {
		t.Fatal("missing source should fail")
	}

	// destination name taken by a non-empty directory: rename fails, tmp is cleaned
	src := filepath.Join(dir, "a.log.20261201")
	write(t, src, "data")
	if err := os.MkdirAll(filepath.Join(src+".gz", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := gzipFile(src, now); err == nil {
		t.Fatal("rename onto a directory should fail")
	}
	if _, err := os.Stat(src + ".gz.tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("source must survive: %v", err)
	}
}

func TestGzipFileDeviceFull(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("no /dev/full on this platform")
	}
	dir := t.TempDir()
	for name, content := range map[string]string{"empty": "", "data": strings.Repeat("log line\n", 4096)} {
		src := filepath.Join(dir, name+".log.20261201")
		write(t, src, content)
		if err := os.Symlink("/dev/full", src+".gz.tmp"); err != nil {
			t.Fatal(err)
		}
		if err := gzipFile(src, testNow); err == nil {
			t.Fatalf("%s: writing to a full device should fail", name)
		}
		if _, err := os.Stat(src); err != nil {
			t.Fatalf("%s: source must survive: %v", name, err)
		}
	}
}

func TestPruneEdges(t *testing.T) {
	cfg := newCfg(t)
	dir := filepath.Dir(cfg.Path)
	old := testNow.Add(-30 * 24 * time.Hour)
	fresh := testNow.Add(-24 * time.Hour)
	names := map[string]time.Time{
		"cashstratum.log":              old, // live file
		"cashstratum.log.20261101":     old,
		"cashstratum.log.20261101.gz":  old,
		"cashstratum.log.20261102.1":   old,
		"cashstratum.log.20261210":     fresh,
		"cashstratum.log.bak":          old, // non-matching
		"cashstratum.log.2026110":      old,
		"other.log.20261101":           old,
		"cashstratum.log.20261101.tmp": old,
	}
	for n, mt := range names {
		p := filepath.Join(dir, n)
		write(t, p, "x")
		os.Chtimes(p, mt, mt)
	}
	if err := os.Mkdir(filepath.Join(dir, "cashstratum.log.20261103"), 0o755); err != nil {
		t.Fatal(err)
	}

	// KeepDays 0 keeps everything
	cfg.KeepDays = 0
	if got, err := Prune(cfg); got != nil || err != nil {
		t.Fatalf("keep 0: %v %v", got, err)
	}

	cfg.KeepDays = 7
	got, err := Prune(cfg)
	want := []string{"cashstratum.log.20261101", "cashstratum.log.20261101.gz", "cashstratum.log.20261102.1"}
	if err != nil || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("pruned %v err %v", got, err)
	}
	for _, keep := range []string{"cashstratum.log", "cashstratum.log.20261210", "cashstratum.log.bak", "cashstratum.log.2026110", "other.log.20261101", "cashstratum.log.20261101.tmp", "cashstratum.log.20261103"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Errorf("%s should be untouched: %v", keep, err)
		}
	}
}

func TestPruneErrors(t *testing.T) {
	cfg := newCfg(t)
	cfg.KeepDays = 7
	missing := cfg
	missing.Path = filepath.Join(filepath.Dir(cfg.Path), "nope", "x.log")
	if _, err := Prune(missing); err == nil {
		t.Fatal("missing directory should error")
	}

	skipIfRoot(t)
	p := cfg.Path + ".20261101"
	write(t, p, "x")
	old := testNow.Add(-30 * 24 * time.Hour)
	os.Chtimes(p, old, old)
	readOnlyDir(t, filepath.Dir(cfg.Path))
	got, err := Prune(cfg)
	if err == nil || len(got) != 0 {
		t.Fatalf("got %v err %v", got, err)
	}
}

func TestSizeStableDefault(t *testing.T) {
	dir := t.TempDir()
	steady := filepath.Join(dir, "steady")
	growing := filepath.Join(dir, "growing")
	vanishing := filepath.Join(dir, "vanishing")
	for _, p := range []string{steady, growing, vanishing} {
		write(t, p, "start")
	}

	// a missing file fails on the first stat, without sleeping
	if _, err := sizeStable(filepath.Join(dir, "absent")); err == nil {
		t.Fatal("missing file should fail")
	}

	// one second-long probe per file, run side by side
	go func() {
		time.Sleep(300 * time.Millisecond)
		os.WriteFile(growing, []byte("start and more"), 0o644)
		os.Remove(vanishing)
	}()
	type res struct {
		ok  bool
		err error
	}
	out := map[string]res{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, p := range []string{steady, growing, vanishing} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := sizeStable(p)
			mu.Lock()
			out[p] = res{ok, err}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if r := out[steady]; !r.ok || r.err != nil {
		t.Fatalf("steady: %+v", r)
	}
	if r := out[growing]; r.ok || r.err != nil {
		t.Fatalf("growing: %+v", r)
	}
	if r := out[vanishing]; r.err == nil {
		t.Fatalf("vanishing: %+v", r)
	}
}

func TestGzipFileDevNull(t *testing.T) {
	skipIfRoot(t)
	if _, err := os.Stat("/dev/null"); err != nil {
		t.Skip("no /dev/null")
	}
	// the temp name points at a device we may write but not re-time, so the
	// final steps of the write sequence are the ones that fail
	src := filepath.Join(t.TempDir(), "a.log.20261201")
	write(t, src, "data")
	if err := os.Symlink("/dev/null", src+".gz.tmp"); err != nil {
		t.Fatal(err)
	}
	if err := gzipFile(src, testNow); err == nil {
		t.Fatal("expected a failure on the device")
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("source must survive: %v", err)
	}
}
