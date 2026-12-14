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

// Package rotate rotates a mining pool's log file by renaming it to a dated
// sibling, compresses old rotations once the daemon has reopened its log, and
// optionally prunes old ones.
//
// The pool daemon reopens <logdir>/<name>.log by path about once a minute, so a
// rename is safe: lines keep landing in the renamed file for up to a minute and
// the daemon then creates a fresh live file by itself. Nothing here ever copies
// or truncates the live file, and nothing creates it.
package rotate

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Policy and compression names accepted in Config.
const (
	PolicyOff    = "off"
	PolicyDaily  = "daily"
	CompressGzip = "gzip"
	CompressNone = "none"
)

// Errors returned by Rotate.
var (
	// ErrForeignRotator means a logrotate configuration already covers the file.
	ErrForeignRotator = errors.New("rotate: another rotator (logrotate) covers this log file")
	// ErrPolicyOff means rotation is disabled by configuration.
	ErrPolicyOff = errors.New("rotate: rotation policy is off")
	// ErrNotDue means the live file holds nothing older than today.
	ErrNotDue = errors.New("rotate: log file is not due for rotation")
)

// Config describes one log file and how it is rotated.
type Config struct {
	// Path is the live log file, e.g. /var/log/pool/cashstratum.log.
	Path string
	// Policy is "off" or "daily".
	Policy string
	// Compress is "gzip" or "none".
	Compress string
	// KeepDays deletes rotated files older than this many days; 0 never deletes.
	KeepDays int
	// LogrotateDirs lists logrotate config files and directories to inspect.
	// Empty means /etc/logrotate.d and /etc/logrotate.conf.
	LogrotateDirs []string
	// ReopenWait is how long after the last write a rotated file is left alone,
	// so the daemon has reopened its log. Zero means 65 seconds.
	ReopenWait time.Duration
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

// Result describes a completed rotation.
type Result struct {
	// Rotated is the full path the live file was renamed to.
	Rotated string
	// Inode is the inode of the rotated file (0 where unsupported).
	Inode uint64
	// At is when the rename happened.
	At time.Time
}

func (c Config) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c Config) reopenWait() time.Duration {
	if c.ReopenWait > 0 {
		return c.ReopenWait
	}
	return 65 * time.Second
}

func (c Config) logrotateDirs() []string {
	if len(c.LogrotateDirs) > 0 {
		return c.LogrotateDirs
	}
	return []string{"/etc/logrotate.d", "/etc/logrotate.conf"}
}

// today returns the current UTC date as YYYY-MM-DD.
func (c Config) today() string {
	return c.now().UTC().Format("2006-01-02")
}

// lineDate extracts the YYYY-MM-DD date from a log line that starts with
// "[YYYY-MM-DD HH:MM:SS". It reports false for any other line.
func lineDate(line []byte) (string, bool) {
	if len(line) < 20 || line[0] != '[' {
		return "", false
	}
	d := string(line[1:11])
	if _, err := time.Parse("2006-01-02", d); err != nil {
		return "", false
	}
	if line[11] != ' ' {
		return "", false
	}
	return d, true
}

// firstDate returns the date of the first line of the file, if it has one.
func firstDate(f *os.File) (string, bool, error) {
	r := bufio.NewReaderSize(io.NewSectionReader(f, 0, 1<<20), 4096)
	line, err := r.ReadBytes('\n')
	if err != nil && err != io.EOF {
		return "", false, err
	}
	d, ok := lineDate(line)
	return d, ok, nil
}

// lastDateBefore scans the file backwards in chunks and returns the date of the
// newest line dated strictly before limit (YYYY-MM-DD).
func lastDateBefore(f *os.File, size int64, limit string) (string, bool, error) {
	const chunk = 256 << 10
	var carry []byte
	pos := size
	for pos > 0 {
		n := int64(chunk)
		if n > pos {
			n = pos
		}
		pos -= n
		buf := make([]byte, n+int64(len(carry)))
		if _, err := f.ReadAt(buf[:n], pos); err != nil && err != io.EOF {
			return "", false, err
		}
		copy(buf[n:], carry)
		lines := bytes.Split(buf, []byte{'\n'})
		start := 1
		if pos == 0 {
			start = 0
		} else {
			// The first segment may be the tail of a line that began earlier.
			carry = append(carry[:0], lines[0]...)
		}
		for i := len(lines) - 1; i >= start; i-- {
			if d, ok := lineDate(lines[i]); ok && d < limit {
				return d, true, nil
			}
		}
		if pos == 0 {
			break
		}
	}
	return "", false, nil
}

// Due reports whether the live file should be rotated now and the name it
// should be rotated to. It is due when the policy is daily and the first line
// is dated before today 00:00 UTC. The target is <base>.YYYYMMDD using the date
// of the newest line dated before today; if that name (or its .gz) exists a
// numeric suffix .N is appended. Existing files are never overwritten.
func Due(cfg Config) (bool, string, error) {
	if cfg.Policy != PolicyDaily {
		return false, "", nil
	}
	f, err := os.Open(cfg.Path)
	if err != nil {
		return false, "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false, "", err
	}
	if fi.Size() == 0 {
		return false, "", nil
	}
	today := cfg.today()
	first, ok, err := firstDate(f)
	if err != nil {
		return false, "", err
	}
	if !ok || first >= today {
		return false, "", nil
	}
	last, ok, err := lastDateBefore(f, fi.Size(), today)
	if err != nil {
		return false, "", err
	}
	if !ok {
		last = first
	}
	name := cfg.Path + "." + strings.ReplaceAll(last, "-", "")
	return true, freeName(name), nil
}

// freeName returns name, or name.N for the first N whose plain and .gz forms
// both do not exist.
func freeName(name string) string {
	taken := func(p string) bool {
		for _, c := range []string{p, p + ".gz"} {
			if _, err := os.Lstat(c); err == nil {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for n := 1; ; n++ {
		c := name + "." + strconv.Itoa(n)
		if !taken(c) {
			return c
		}
	}
}

// ForeignRotator reports whether a logrotate configuration names the log path,
// or a glob that matches it, and returns the configuration file that does.
func ForeignRotator(cfg Config) (string, bool) {
	target := filepath.Clean(cfg.Path)
	for _, p := range cfg.logrotateDirs() {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		var files []string
		if fi.IsDir() {
			ents, err := os.ReadDir(p)
			if err != nil {
				continue
			}
			for _, e := range ents {
				if !e.IsDir() {
					files = append(files, filepath.Join(p, e.Name()))
				}
			}
		} else {
			files = []string{p}
		}
		for _, file := range files {
			if logrotateNames(file, target) {
				return file, true
			}
		}
	}
	return "", false
}

// logrotateNames parses the stanza headers of one logrotate file and reports
// whether any path or glob in them matches target.
func logrotateNames(file, target string) bool {
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	depth := 0
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if depth == 0 {
			head := line
			if i := strings.Index(head, "{"); i >= 0 {
				head = head[:i]
			}
			for _, tok := range strings.Fields(head) {
				tok = strings.Trim(tok, `"'`)
				if !strings.HasPrefix(tok, "/") {
					continue
				}
				if filepath.Clean(tok) == target {
					return true
				}
				if ok, err := filepath.Match(tok, target); err == nil && ok {
					return true
				}
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth < 0 {
			depth = 0
		}
	}
	return false
}

// Rotate renames the live file to its dated name. It refuses when another
// rotator covers the file, when the policy is off, or when the file is not due.
// The live file is never copied or truncated, and is not recreated.
func Rotate(cfg Config) (Result, error) {
	if cfg.Policy != PolicyDaily {
		return Result{}, ErrPolicyOff
	}
	if who, ok := ForeignRotator(cfg); ok {
		return Result{}, fmt.Errorf("%w: %s", ErrForeignRotator, who)
	}
	due, target, err := Due(cfg)
	if err != nil {
		return Result{}, err
	}
	if !due {
		return Result{}, ErrNotDue
	}
	fi, err := os.Stat(cfg.Path)
	if err != nil {
		return Result{}, err
	}
	if _, err := os.Lstat(target); err == nil {
		return Result{}, fmt.Errorf("rotate: %s already exists", target)
	}
	if err := os.Rename(cfg.Path, target); err != nil {
		return Result{}, err
	}
	return Result{Rotated: target, Inode: inodeOf(fi), At: cfg.now()}, nil
}

// rotatedRe matches rotated siblings of base; gz selects whether the optional
// .gz suffix is allowed.
func rotatedRe(base string, gz bool) *regexp.Regexp {
	s := `^` + regexp.QuoteMeta(base) + `\.\d{8}(\.\d+)?`
	if gz {
		s += `(\.gz)?`
	}
	return regexp.MustCompile(s + `$`)
}

// sizeStable reports whether the file size is unchanged across two stats taken
// at least a second apart. Tests replace it.
var sizeStable = func(path string) (bool, error) {
	a, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	time.Sleep(time.Second)
	b, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return a.Size() == b.Size(), nil
}

// CompressReady gzips every uncompressed rotated sibling that the daemon is
// done writing: its mtime is older than ReopenWait and its size is stable. The
// .gz keeps the original mtime and the plain file is removed afterwards. It
// returns the names (not paths) that were compressed.
func CompressReady(cfg Config) ([]string, error) {
	if cfg.Compress == CompressNone {
		return nil, nil
	}
	dir, base := filepath.Split(cfg.Path)
	if dir == "" {
		dir = "."
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	re := rotatedRe(base, false)
	cutoff := cfg.now().Add(-cfg.reopenWait())
	var done []string
	var errs []error
	for _, e := range ents {
		if !re.MatchString(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		src := filepath.Join(dir, e.Name())
		fi, err := os.Stat(src)
		if err != nil || !fi.ModTime().Before(cutoff) {
			continue
		}
		if _, err := os.Lstat(src + ".gz"); err == nil {
			continue
		}
		stable, err := sizeStable(src)
		if err != nil || !stable {
			continue
		}
		if err := gzipFile(src, fi.ModTime()); err != nil {
			errs = append(errs, err)
			continue
		}
		done = append(done, e.Name())
	}
	sort.Strings(done)
	return done, errors.Join(errs...)
}

// gzipFile writes src.gz through a temporary file, then removes src.
func gzipFile(src string, mtime time.Time) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := src + ".gz.tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		out.Close()
		os.Remove(tmp)
		return err
	}
	zw := gzip.NewWriter(out)
	zw.Name = filepath.Base(src)
	zw.ModTime = mtime
	if _, err := io.Copy(zw, in); err != nil {
		return fail(err)
	}
	if err := zw.Close(); err != nil {
		return fail(err)
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chtimes(tmp, mtime, mtime); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, src+".gz"); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Remove(src)
}

// Prune removes rotated siblings (plain or .gz) older than KeepDays. It does
// nothing when KeepDays is 0 and never touches the live file or other names.
// It returns the names that were removed.
func Prune(cfg Config) ([]string, error) {
	if cfg.KeepDays <= 0 {
		return nil, nil
	}
	dir, base := filepath.Split(cfg.Path)
	if dir == "" {
		dir = "."
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	re := rotatedRe(base, true)
	cutoff := cfg.now().Add(-time.Duration(cfg.KeepDays) * 24 * time.Hour)
	var gone []string
	var errs []error
	for _, e := range ents {
		if !re.MatchString(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		p := filepath.Join(dir, e.Name())
		fi, err := os.Stat(p)
		if err != nil || !fi.ModTime().Before(cutoff) {
			continue
		}
		if err := os.Remove(p); err != nil {
			errs = append(errs, err)
			continue
		}
		gone = append(gone, e.Name())
	}
	sort.Strings(gone)
	return gone, errors.Join(errs...)
}
