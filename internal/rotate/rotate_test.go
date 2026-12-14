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
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

func newCfg(t *testing.T) Config {
	t.Helper()
	dir := t.TempDir()
	return Config{
		Path:          filepath.Join(dir, "cashstratum.log"),
		Policy:        PolicyDaily,
		Compress:      CompressGzip,
		LogrotateDirs: []string{filepath.Join(dir, "no-logrotate")},
		ReopenWait:    65 * time.Second,
		Now:           func() time.Time { return testNow },
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func line(day string, i int) string {
	return fmt.Sprintf("[%s 12:00:%02d.123] share %d\n", day, i%60, i)
}

func TestDueNotWhenOnlyToday(t *testing.T) {
	cfg := newCfg(t)
	write(t, cfg.Path, line("2026-12-14", 1)+line("2026-12-14", 2))
	due, _, err := Due(cfg)
	if err != nil || due {
		t.Fatalf("due=%v err=%v", due, err)
	}
	cfg.Policy = PolicyOff
	write(t, cfg.Path, line("2026-12-12", 1))
	if due, _, _ := Due(cfg); due {
		t.Fatal("off policy must never be due")
	}
}

func TestDueTargetIsLastPreTodayDate(t *testing.T) {
	cfg := newCfg(t)
	write(t, cfg.Path, line("2026-12-11", 1)+line("2026-12-12", 2)+"continuation\n"+line("2026-12-13", 3)+line("2026-12-14", 4))
	due, target, err := Due(cfg)
	if err != nil || !due {
		t.Fatalf("due=%v err=%v", due, err)
	}
	if want := cfg.Path + ".20261213"; target != want {
		t.Fatalf("target %q want %q", target, want)
	}
}

func TestDueCollisionAppendsSequence(t *testing.T) {
	cfg := newCfg(t)
	write(t, cfg.Path, line("2026-12-13", 1))
	write(t, cfg.Path+".20261213", "x")
	_, target, _ := Due(cfg)
	if target != cfg.Path+".20261213.1" {
		t.Fatalf("got %q", target)
	}
	write(t, cfg.Path+".20261213.1.gz", "x")
	_, target, _ = Due(cfg)
	if target != cfg.Path+".20261213.2" {
		t.Fatalf("got %q", target)
	}
}

func TestDueLargeFileBackwardScan(t *testing.T) {
	cfg := newCfg(t)
	var b strings.Builder
	for i := 0; i < 60000; i++ {
		b.WriteString(line("2026-12-12", i))
	}
	b.WriteString(line("2026-12-13", 1))
	for i := 0; i < 60000; i++ {
		b.WriteString(line("2026-12-14", i))
	}
	if b.Len() < 4<<20 {
		t.Fatalf("fixture too small: %d", b.Len())
	}
	write(t, cfg.Path, b.String())
	due, target, err := Due(cfg)
	if err != nil || !due || target != cfg.Path+".20261213" {
		t.Fatalf("due=%v target=%q err=%v", due, target, err)
	}
}

func TestDueLastLineStraddlesChunk(t *testing.T) {
	cfg := newCfg(t)
	// Pre-today line sits just before a long today tail, so it crosses chunk edges.
	pad := strings.Repeat("y", 1000) + "\n"
	var b strings.Builder
	b.WriteString(line("2026-12-12", 1))
	for i := 0; i < 600; i++ {
		b.WriteString("[2026-12-14 00:00:00.000] " + pad)
	}
	write(t, cfg.Path, b.String())
	_, target, err := Due(cfg)
	if err != nil || target != cfg.Path+".20261212" {
		t.Fatalf("target=%q err=%v", target, err)
	}
}

func TestForeignRotator(t *testing.T) {
	cfg := newCfg(t)
	ld := t.TempDir()
	cfg.LogrotateDirs = []string{ld}
	write(t, filepath.Join(ld, "other"), "/var/log/other.log {\n  daily\n}\n")
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("unrelated stanza matched")
	}
	write(t, filepath.Join(ld, "exact"), "# c\n/var/log/x.log "+cfg.Path+" {\n  daily\n  postrotate\n  endscript\n}\n")
	if _, ok := ForeignRotator(cfg); !ok {
		t.Fatal("exact path not detected")
	}
	os.Remove(filepath.Join(ld, "exact"))
	write(t, filepath.Join(ld, "glob"), "\""+filepath.Dir(cfg.Path)+"/*.log\" {\n daily\n}\n")
	if _, ok := ForeignRotator(cfg); !ok {
		t.Fatal("glob not detected")
	}
	// a path mentioned inside a stanza body is not a stanza header
	os.Remove(filepath.Join(ld, "glob"))
	write(t, filepath.Join(ld, "body"), "/var/log/o.log {\n  olddir "+cfg.Path+"\n}\n")
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("body line matched")
	}
	// single-file form
	cfg.LogrotateDirs = []string{filepath.Join(ld, "body"), filepath.Join(ld, "missing")}
	if _, ok := ForeignRotator(cfg); ok {
		t.Fatal("unexpected match")
	}
}

func TestRotateRefusals(t *testing.T) {
	cfg := newCfg(t)
	write(t, cfg.Path, line("2026-12-13", 1))
	ld := t.TempDir()
	write(t, filepath.Join(ld, "lr"), cfg.Path+" {\n}\n")
	foreign := cfg
	foreign.LogrotateDirs = []string{ld}
	if _, err := Rotate(foreign); !errors.Is(err, ErrForeignRotator) {
		t.Fatalf("err=%v", err)
	}
	off := cfg
	off.Policy = PolicyOff
	if _, err := Rotate(off); !errors.Is(err, ErrPolicyOff) {
		t.Fatalf("err=%v", err)
	}
	if _, err := os.Stat(cfg.Path); err != nil {
		t.Fatal("live file must be untouched")
	}
	write(t, cfg.Path, line("2026-12-14", 1))
	if _, err := Rotate(cfg); !errors.Is(err, ErrNotDue) {
		t.Fatalf("err=%v", err)
	}
}

func TestRotateKeepsFdAndContent(t *testing.T) {
	cfg := newCfg(t)
	f, err := os.OpenFile(cfg.Path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(line("2026-12-13", 1))
	res, err := Rotate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Rotated != cfg.Path+".20261213" || !res.At.Equal(testNow) {
		t.Fatalf("result %+v", res)
	}
	if _, err := os.Stat(cfg.Path); !os.IsNotExist(err) {
		t.Fatal("live file must not be recreated")
	}
	f.WriteString(line("2026-12-13", 2))
	got, _ := os.ReadFile(res.Rotated)
	if string(got) != line("2026-12-13", 1)+line("2026-12-13", 2) {
		t.Fatalf("content %q", got)
	}
	if fi, _ := os.Stat(res.Rotated); inodeOf(fi) != res.Inode {
		t.Fatal("inode mismatch")
	}
}

func TestCompressReady(t *testing.T) {
	cfg := newCfg(t)
	plain := cfg.Path + ".20261213"
	content := strings.Repeat(line("2026-12-13", 7), 500)
	write(t, plain, content)
	old := testNow.Add(-2 * time.Hour).Truncate(time.Second)
	recent := testNow.Add(-10 * time.Second)

	stable := true
	orig := sizeStable
	sizeStable = func(string) (bool, error) { return stable, nil }
	t.Cleanup(func() {
		sizeStable = orig
	})

	// too recent: wait for the daemon to reopen
	os.Chtimes(plain, recent, recent)
	if got, _ := CompressReady(cfg); len(got) != 0 {
		t.Fatalf("compressed too early: %v", got)
	}
	// old but still growing
	os.Chtimes(plain, old, old)
	stable = false
	if got, _ := CompressReady(cfg); len(got) != 0 {
		t.Fatalf("compressed a growing file: %v", got)
	}
	// none: skipped
	stable = true
	none := cfg
	none.Compress = CompressNone
	if got, _ := CompressReady(none); len(got) != 0 {
		t.Fatal("compress none must skip")
	}
	got, err := CompressReady(cfg)
	if err != nil || len(got) != 1 || got[0] != "cashstratum.log.20261213" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if _, err := os.Stat(plain); !os.IsNotExist(err) {
		t.Fatal("plain file must be removed")
	}
	if _, err := os.Stat(plain + ".gz.tmp"); !os.IsNotExist(err) {
		t.Fatal("tmp left behind")
	}
	fi, err := os.Stat(plain + ".gz")
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(old) {
		t.Fatalf("mtime %v want %v", fi.ModTime(), old)
	}
	fh, _ := os.Open(plain + ".gz")
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	if string(b) != content {
		t.Fatal("gzip content differs")
	}
	// the live file and unrelated names are never compressed
	write(t, cfg.Path, "live")
	write(t, cfg.Path+"-20261201", "x")
	os.Chtimes(cfg.Path, old, old)
	os.Chtimes(cfg.Path+"-20261201", old, old)
	if got, _ := CompressReady(cfg); len(got) != 0 {
		t.Fatalf("unexpected %v", got)
	}
}

func TestPrune(t *testing.T) {
	cfg := newCfg(t)
	old := testNow.Add(-10 * 24 * time.Hour)
	fresh := testNow.Add(-1 * 24 * time.Hour)
	names := map[string]time.Time{
		"cashstratum.log.20261201":        old,
		"cashstratum.log.20261201.gz":     old,
		"cashstratum.log.20261201.2.gz":   old,
		"cashstratum.log.20261213.gz":     fresh,
		"cashstratum.log":                 old,
		"cashstratum.log-20261201":        old,
		"cashstratum.log.20261201.bz2":    old,
		"cashstratum.log.20261201.gz.tmp": old,
		"cashstratum.log.1":               old,
		"other.log.20261201":              old,
	}
	dir := filepath.Dir(cfg.Path)
	for n, mt := range names {
		p := filepath.Join(dir, n)
		write(t, p, "x")
		os.Chtimes(p, mt, mt)
	}
	cfg.KeepDays = 0
	if got, _ := Prune(cfg); len(got) != 0 {
		t.Fatalf("keep 0 removed %v", got)
	}
	cfg.KeepDays = 7
	got, err := Prune(cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cashstratum.log.20261201", "cashstratum.log.20261201.2.gz", "cashstratum.log.20261201.gz"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v want %v", got, want)
	}
	for n := range names {
		_, err := os.Stat(filepath.Join(dir, n))
		removed := err != nil
		isWant := false
		for _, w := range want {
			if w == n {
				isWant = true
			}
		}
		if removed != isWant {
			t.Errorf("%s removed=%v want %v", n, removed, isWant)
		}
	}
}
