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

package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodLine = "[2026-01-31 12:00:00.123] Pool started\n"

const example = `# cashtop.conf
default = main

[pool main]
logs      = /home/alice/cashstratum/logs
conf      = /home/alice/cashstratum/cashstratum.conf   # optional
rotate    = daily        # off | daily
compress  = none         ; gzip | none
keep_days = 14

[pool prop]
logs = /home/alice/cashstratum-prop/logs
`

func TestParseExample(t *testing.T) {
	f, err := Parse(strings.NewReader(example))
	if err != nil {
		t.Fatal(err)
	}
	if f.Default != "main" || len(f.Pools) != 2 {
		t.Fatalf("got %+v", f)
	}
	m := f.Pools[0]
	if m.Logs != "/home/alice/cashstratum/logs" || m.Conf != "/home/alice/cashstratum/cashstratum.conf" ||
		m.Rotate != "daily" || m.Compress != "none" || m.KeepDays != 14 {
		t.Fatalf("main = %+v", m)
	}
	p := f.Pools[1]
	if p.Rotate != "off" || p.Compress != "gzip" || p.KeepDays != 0 || p.Conf != "" {
		t.Fatalf("prop defaults = %+v", p)
	}
	got, err := f.Pool("")
	if err != nil || got.Name != "main" {
		t.Fatalf("default pool = %+v %v", got, err)
	}
	if _, err := f.Pool("nope"); err == nil {
		t.Fatal("want error for unknown pool")
	}
}

func TestDefaultFallsBackToFirst(t *testing.T) {
	f, err := Parse(strings.NewReader("[pool a]\nlogs = /x\n[pool b]\nlogs = /y\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := f.Pool(""); p.Name != "a" {
		t.Fatalf("got %s", p.Name)
	}
}

func TestTildeExpansion(t *testing.T) {
	home, _ := os.UserHomeDir()
	f, err := Parse(strings.NewReader("[pool a]\nlogs = ~/pool/logs\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Pools[0].Logs != filepath.Join(home, "pool/logs") {
		t.Fatalf("got %s", f.Pools[0].Logs)
	}
}

func TestParseErrors(t *testing.T) {
	_, err := Parse(strings.NewReader("[pool a]\nlogs = /x\nrotat = daily\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("want line 3 error, got %v", err)
	}
	for _, bad := range []string{
		"[pool a]\nlogs = /x\nrotate = weekly\n",
		"[pool a]\nlogs = /x\nkeep_days = -1\n",
		"[pool a]\nrotate = off\n",
		"[pool a]\nlogs = /x\n[pool a]\nlogs = /y\n",
		"[pool bad name]\nlogs = /x\n",
		"default = zz\n[pool a]\nlogs = /x\n",
	} {
		if _, err := Parse(strings.NewReader(bad)); err == nil {
			t.Errorf("want error for %q", bad)
		}
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	f, _ := Parse(strings.NewReader(example))
	path := filepath.Join(t.TempDir(), "sub", "cashtop.conf")
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v err %v", st.Mode(), err)
	}
	if d, _ := os.Stat(filepath.Dir(path)); d.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", d.Mode())
	}
	g, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if g.Default != f.Default || len(g.Pools) != len(f.Pools) {
		t.Fatalf("got %+v", g)
	}
	for i := range f.Pools {
		if g.Pools[i] != f.Pools[i] {
			t.Fatalf("pool %d: %+v != %+v", i, g.Pools[i], f.Pools[i])
		}
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "none.conf"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestUpsert(t *testing.T) {
	f := &File{}
	f.Upsert(Pool{Name: "a", Logs: "/x"})
	f.Upsert(Pool{Name: "a", Logs: "/y", Rotate: "daily"})
	f.Upsert(Pool{Name: "b", Logs: "/z"})
	if len(f.Pools) != 2 || f.Pools[0].Logs != "/y" || f.Pools[0].Compress != "gzip" {
		t.Fatalf("got %+v", f.Pools)
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultPathPrecedence(t *testing.T) {
	t.Setenv("CASHTOP_CONFIG", "/etc/ct.conf")
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got := DefaultPath(); got != "/etc/ct.conf" {
		t.Fatal(got)
	}
	t.Setenv("CASHTOP_CONFIG", "")
	if got := DefaultPath(); got != "/xdg/cashtop/cashtop.conf" {
		t.Fatal(got)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/u")
	if got := DefaultPath(); got != "/home/u/.config/cashtop/cashtop.conf" {
		t.Fatal(got)
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindLog(t *testing.T) {
	d := t.TempDir()
	write(t, filepath.Join(d, "other.log"), "\n"+goodLine)
	write(t, filepath.Join(d, "ckpool.log"), goodLine)
	if got, err := FindLog(d); err != nil || filepath.Base(got) != "ckpool.log" {
		t.Fatalf("got %q %v", got, err)
	}
	write(t, filepath.Join(d, "cashstratum.log"), goodLine)
	if got, _ := FindLog(d); filepath.Base(got) != "cashstratum.log" {
		t.Fatalf("got %q", got)
	}
	// a preferred name with the wrong format is skipped
	write(t, filepath.Join(d, "cashstratum.log"), "hello world\n")
	if got, _ := FindLog(d); filepath.Base(got) != "ckpool.log" {
		t.Fatalf("got %q", got)
	}
}

func TestFindLogRejects(t *testing.T) {
	d := t.TempDir()
	write(t, filepath.Join(d, "syslog.log"), "Jan 1 00:00:00 host sshd: x\n")
	if _, err := FindLog(d); err == nil || !strings.Contains(err.Error(), "expected") {
		t.Fatalf("got %v", err)
	}
	if _, err := FindLog(filepath.Join(d, "missing")); err == nil {
		t.Fatal("want error")
	}
}

func TestGuessConf(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	write(t, filepath.Join(logs, "ckpool.log"), goodLine)
	if got := GuessConf(logs); got != "" {
		t.Fatalf("got %q", got)
	}
	write(t, filepath.Join(root, "zzz.conf"), "{}")
	write(t, filepath.Join(root, "ckpool.conf"), "{}")
	if got := GuessConf(logs); filepath.Base(got) != "ckpool.conf" {
		t.Fatalf("got %q", got)
	}
	write(t, filepath.Join(root, "cashstratum.conf"), "{}")
	// the log stem (ckpool) wins over the generic names
	if got := GuessConf(logs); filepath.Base(got) != "ckpool.conf" {
		t.Fatalf("got %q", got)
	}
	write(t, filepath.Join(logs, "cashstratum.log"), goodLine)
	if got := GuessConf(logs); filepath.Base(got) != "cashstratum.conf" {
		t.Fatalf("got %q", got)
	}
}

func TestPromptHappyPath(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	write(t, filepath.Join(logs, "cashstratum.log"), goodLine)
	write(t, filepath.Join(root, "cashstratum.conf"), "{}")
	var out bytes.Buffer
	p, err := Prompt(strings.NewReader(logs+"\n\n"), &out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "main" || p.Logs != logs || p.Conf != filepath.Join(root, "cashstratum.conf") ||
		p.Rotate != "off" || p.Compress != "gzip" {
		t.Fatalf("got %+v", p)
	}
}

func TestPromptRetryAndName(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")
	write(t, filepath.Join(logs, "ckpool.log"), goodLine)
	var out bytes.Buffer
	in := "/does/not/exist\n" + logs + "\nprop\n"
	p, err := Prompt(strings.NewReader(in), &out, nil)
	if err != nil || p.Name != "prop" || p.Conf != "" {
		t.Fatalf("got %+v %v", p, err)
	}
	if !strings.Contains(out.String(), "/does/not/exist") {
		t.Fatalf("no error shown: %s", out.String())
	}
}

func TestPromptNumberedSuggestion(t *testing.T) {
	a := filepath.Join(t.TempDir(), "logs")
	b := filepath.Join(t.TempDir(), "logs")
	write(t, filepath.Join(a, "ckpool.log"), goodLine)
	write(t, filepath.Join(b, "cashstratum.log"), goodLine)
	var out bytes.Buffer
	p, err := Prompt(strings.NewReader("2\nx\n"), &out, []string{a, b})
	if err != nil || p.Logs != b || p.Name != "x" {
		t.Fatalf("got %+v %v", p, err)
	}
	if !strings.Contains(out.String(), "1) "+a) {
		t.Fatalf("suggestions not listed: %s", out.String())
	}
}

func TestPromptGivesUp(t *testing.T) {
	_, err := Prompt(strings.NewReader(strings.Repeat("/nope\n", 6)), &bytes.Buffer{}, nil)
	if err == nil {
		t.Fatal("want error")
	}
}
