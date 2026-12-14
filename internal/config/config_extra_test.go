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

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func TestParseErrorLines(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"unterminated header", "# c\n\n[pool a\nlogs = /x\n", "line 3: unterminated section header"},
		{"header not a pool", "[server a]\n", "line 1: bad section"},
		{"header without name", "[pool]\n", "line 1: bad section"},
		{"header extra word", "[pool a b]\n", "line 1: bad section"},
		{"header bad name", "[pool a.b]\n", "line 1: bad section"},
		{"no equals", "[pool a]\nlogs /x\n", "line 2: expected key = value"},
		{"unknown key outside section", "\nfoo = bar\n", "line 2: unknown key \"foo\" outside a [pool] section"},
		{"keep_days not a number", "[pool a]\nlogs = /x\nkeep_days = many\n", "line 3: keep_days must be a whole number"},
		{"unknown key in section", "[pool a]\nlogs = /x\nrotat = daily\n", "line 3: unknown key \"rotat\" in [pool a]"},
	}
	for _, c := range cases {
		_, err := Parse(strings.NewReader(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want substring %q", c.name, err, c.want)
		}
	}
}

func TestParseKeysAndComments(t *testing.T) {
	in := "default = b ; trailing\n" +
		"[pool a]\nlogs = /x  # why\nconf = /y/c.conf\nrotate = daily\ncompress = none\nkeep_days = 7\n" +
		"[pool b]\nlogs = /p#q\n"
	f, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := f.Pool("a")
	if a.Logs != "/x" || a.Conf != "/y/c.conf" || a.Rotate != "daily" || a.Compress != "none" || a.KeepDays != 7 {
		t.Fatalf("a = %+v", a)
	}
	// a marker glued to a value is part of the value
	if b, _ := f.Pool("b"); b.Logs != "/p#q" || f.Default != "b" {
		t.Fatalf("b = %+v default %q", b, f.Default)
	}
}

func TestParseScannerError(t *testing.T) {
	long := "[pool a]\nlogs = " + strings.Repeat("x", 2<<20) + "\n"
	if _, err := Parse(strings.NewReader(long)); err == nil {
		t.Fatal("a line over the scanner limit should fail")
	}
}

func TestLoadErrors(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "cashtop.conf")
	write(t, p, "[pool a]\nrotate = off\n")
	_, err := Load(p)
	if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "logs is required") {
		t.Fatalf("got %v", err)
	}
	write(t, p, "[pool a]\nlogs = /x\n")
	f, err := Load(p)
	if err != nil || f.Path != p {
		t.Fatalf("got %+v %v", f, err)
	}
}

func TestValidateBranches(t *testing.T) {
	ok := Pool{Name: "a", Logs: "/x", Rotate: RotateOff, Compress: CompressGzip}
	mut := func(fn func(*Pool)) *File {
		p := ok
		fn(&p)
		return &File{Pools: []Pool{p}}
	}
	cases := map[string]*File{
		"pool name":     mut(func(p *Pool) { p.Name = "bad name" }),
		"duplicate":     {Pools: []Pool{ok, ok}},
		"logs is":       mut(func(p *Pool) { p.Logs = "" }),
		"rotate must":   mut(func(p *Pool) { p.Rotate = "weekly" }),
		"compress must": mut(func(p *Pool) { p.Compress = "zip" }),
		"keep_days":     mut(func(p *Pool) { p.KeepDays = -3 }),
		"default pool":  {Default: "zz", Pools: []Pool{ok}},
	}
	for want, f := range cases {
		if err := f.Validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
	if err := (&File{Default: "a", Pools: []Pool{ok}}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPoolLookup(t *testing.T) {
	if _, err := (&File{}).Pool(""); err == nil || !strings.Contains(err.Error(), "no pools") {
		t.Fatalf("got %v", err)
	}
	f := &File{Default: "b", Pools: []Pool{{Name: "a"}, {Name: "b"}}}
	if p, err := f.Pool(""); err != nil || p.Name != "b" {
		t.Fatalf("default: %+v %v", p, err)
	}
	if p, err := f.Pool("a"); err != nil || p.Name != "a" {
		t.Fatalf("named: %+v %v", p, err)
	}
	if _, err := f.Pool("nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("got %v", err)
	}
}

func TestUpsertDefaults(t *testing.T) {
	f := &File{}
	f.Upsert(Pool{Name: "a", Logs: "/x"})
	if p := f.Pools[0]; p.Rotate != RotateOff || p.Compress != CompressGzip {
		t.Fatalf("defaults not applied: %+v", p)
	}
	f.Upsert(Pool{Name: "a", Logs: "/y", Rotate: RotateDaily, Compress: CompressNone})
	if len(f.Pools) != 1 || f.Pools[0].Logs != "/y" || f.Pools[0].Rotate != RotateDaily {
		t.Fatalf("replace failed: %+v", f.Pools)
	}
}

func TestSaveValidationFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.conf")
	f := &File{Pools: []Pool{{Name: "a"}}}
	if err := f.Save(path); err == nil {
		t.Fatal("invalid file must not be saved")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("nothing should be written: %v", err)
	}
}

func goodFile() *File {
	return &File{Pools: []Pool{{Name: "a", Logs: "/x", Rotate: RotateOff, Compress: CompressGzip}}}
}

func TestSaveMkdirFails(t *testing.T) {
	d := t.TempDir()
	blocker := filepath.Join(d, "file")
	write(t, blocker, "x")
	if err := goodFile().Save(filepath.Join(blocker, "sub", "c.conf")); err == nil {
		t.Fatal("a directory below a regular file cannot be created")
	}
}

func TestSaveCreateTempFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	d := t.TempDir()
	if err := os.Chmod(d, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(d, 0o755) })
	if err := goodFile().Save(filepath.Join(d, "c.conf")); err == nil {
		t.Fatal("unwritable directory must fail")
	}
}

func TestSaveRenameFails(t *testing.T) {
	d := t.TempDir()
	target := filepath.Join(d, "c.conf")
	if err := os.MkdirAll(filepath.Join(target, "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := goodFile()
	if err := f.Save(target); err == nil {
		t.Fatal("renaming onto a non-empty directory must fail")
	}
	if f.Path != "" {
		t.Fatalf("Path must stay unset after a failed save, got %q", f.Path)
	}
	left, _ := filepath.Glob(filepath.Join(d, ".cashtop.conf.*"))
	if len(left) != 0 {
		t.Fatalf("temp file left behind: %v", left)
	}
}

func TestSaveRenderVariants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "dir", "c.conf")
	f := &File{Default: "a", Pools: []Pool{{Name: "a", Logs: "/x", Conf: "/y/c.conf", Rotate: RotateDaily, Compress: CompressNone, KeepDays: 3}}}
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v err %v", st, err)
	}
	if st, err := os.Stat(filepath.Dir(path)); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v err %v", st, err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if back.Default != "a" || back.Pools[0] != f.Pools[0] {
		t.Fatalf("round trip: %+v", back)
	}
	body, _ := os.ReadFile(path)
	if strings.Contains(string(body), "# default") || strings.Contains(string(body), "# conf ") {
		t.Fatalf("set values must not render as comments:\n%s", body)
	}
}

func TestDefaultPathNoHome(t *testing.T) {
	t.Setenv("CASHTOP_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	got := DefaultPath()
	if !strings.HasSuffix(got, filepath.Join(".config", "cashtop", "cashtop.conf")) {
		t.Fatalf("got %q", got)
	}
}

func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	if got := expandHome("~"); got != "/home/u" {
		t.Fatal(got)
	}
	if got := expandHome("~/logs"); got != "/home/u/logs" {
		t.Fatal(got)
	}
	if got := expandHome("~other/logs"); got != "~other/logs" {
		t.Fatal(got)
	}
	t.Setenv("HOME", "")
	if got := expandHome("~/logs"); got != "~/logs" {
		t.Fatalf("without a home the path is left alone, got %q", got)
	}
}

func TestFindLogEdgeCases(t *testing.T) {
	d := t.TempDir()

	// not a folder
	file := filepath.Join(d, "plain")
	write(t, file, "x")
	if _, err := FindLog(file); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Fatalf("got %v", err)
	}

	logs := filepath.Join(d, "logs")
	// dangling link, directory, empty and blank-only candidates are all skipped
	write(t, filepath.Join(logs, "a-empty.log"), "")
	write(t, filepath.Join(logs, "b-blank.log"), "\n  \n\t\n")
	write(t, filepath.Join(logs, "c-lead.log"), strings.Repeat("\n", 70)+goodLine)
	if err := os.Mkdir(filepath.Join(logs, "d-dir.log"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(d, "gone"), filepath.Join(logs, "e-dangling.log")); err != nil {
		t.Fatal(err)
	}
	if _, err := FindLog(logs); err == nil {
		t.Fatal("none of these is a pool log")
	}

	// a log with CRLF line endings and no final newline still matches
	write(t, filepath.Join(logs, "f-crlf.log"), "\r\n"+strings.TrimSuffix(goodLine, "\n"))
	if got, err := FindLog(logs); err != nil || filepath.Base(got) != "f-crlf.log" {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestFirstLineMatchesStopsAfterBlankRun(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.log")
	write(t, p, strings.Repeat("\n", 64)+goodLine)
	if firstLineMatches(p) {
		t.Fatal("more than 64 blank lines should give up")
	}
	write(t, p, strings.Repeat("\n", 63)+goodLine)
	if !firstLineMatches(p) {
		t.Fatal("63 blank lines then a log line should match")
	}
}

func TestGuessConfOrdering(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	// no valid log and no conf at all
	if got := GuessConf(logs); got != "" {
		t.Fatalf("got %q", got)
	}
	// a folder named like a conf is not a conf; any other *.conf is a fallback
	if err := os.Mkdir(filepath.Join(root, "cashstratum.conf"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "b.conf"), "{}")
	write(t, filepath.Join(root, "a.conf"), "{}")
	if got := GuessConf(logs); filepath.Base(got) != "a.conf" {
		t.Fatalf("got %q", got)
	}
	// ckpool.conf beats other files when there is no matching log stem
	write(t, filepath.Join(root, "ckpool.conf"), "{}")
	if got := GuessConf(logs); filepath.Base(got) != "ckpool.conf" {
		t.Fatalf("got %q", got)
	}
}

func TestPromptInputEnds(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")
	write(t, filepath.Join(logs, "ckpool.log"), goodLine)
	cases := map[string]string{
		"empty input":  "",
		"before name":  logs + "\n",
		"in name loop": logs + "\nbad name\n",
	}
	for name, in := range cases {
		_, err := Prompt(strings.NewReader(in), &bytes.Buffer{}, nil)
		if err == nil || !strings.Contains(err.Error(), "input ended") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestPromptReadError(t *testing.T) {
	boom := errors.New("boom")
	if _, err := Prompt(errReader{boom}, &bytes.Buffer{}, nil); !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func TestPromptLastLineWithoutNewline(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")
	write(t, filepath.Join(logs, "ckpool.log"), goodLine)
	p, err := Prompt(strings.NewReader(logs+"\nsolo"), &bytes.Buffer{}, nil)
	if err != nil || p.Name != "solo" {
		t.Fatalf("got %+v %v", p, err)
	}
}

func TestPromptBlankAndBadAnswers(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	write(t, filepath.Join(logs, "ckpool.log"), goodLine)
	write(t, filepath.Join(root, "ckpool.conf"), "{}")
	var out bytes.Buffer
	// blank folder, out-of-range number (taken as a path), a good folder, then
	// an invalid name, a blank name (falls back to main)
	in := "\n9\n" + logs + "\nbad name!\n\n"
	p, err := Prompt(strings.NewReader(in), &out, []string{logs})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "main" || p.Logs != logs || p.Conf != filepath.Join(root, "ckpool.conf") {
		t.Fatalf("got %+v", p)
	}
	for _, want := range []string{"no folder given", "letters, digits", "Using pool conf", "number or path"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPromptNoConfMessage(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")
	write(t, filepath.Join(logs, "ckpool.log"), goodLine)
	var out bytes.Buffer
	if _, err := Prompt(strings.NewReader(logs+"\n\n"), &out, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No pool conf found") {
		t.Fatalf("output: %s", out.String())
	}
}

func TestPromptExpandsHomeAndSuggestionNumber(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	write(t, filepath.Join(home, "pool", "logs", "ckpool.log"), goodLine)
	p, err := Prompt(strings.NewReader("~/pool/logs\nm\n"), &bytes.Buffer{}, nil)
	if err != nil || p.Logs != filepath.Join(home, "pool", "logs") {
		t.Fatalf("got %+v %v", p, err)
	}
}

func TestPromptGivesUpAfterFiveTries(t *testing.T) {
	var out bytes.Buffer
	_, err := Prompt(strings.NewReader(strings.Repeat("/nope\n", 10)), &out, nil)
	if err == nil || !strings.Contains(err.Error(), "after 5 tries") {
		t.Fatalf("got %v", err)
	}
	if n := strings.Count(out.String(), "logs folder /nope"); n != 5 {
		t.Fatalf("asked %d times, want 5", n)
	}
}
