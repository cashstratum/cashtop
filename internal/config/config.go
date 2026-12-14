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

// Package config reads and writes cashtop.conf, the file that names the pools
// cashtop can open, and provides the helpers behind the first-run setup.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Rotation and compression values accepted in a pool section.
const (
	RotateOff    = "off"
	RotateDaily  = "daily"
	CompressGzip = "gzip"
	CompressNone = "none"
)

// Pool is one [pool <name>] section.
type Pool struct {
	Name     string
	Logs     string // directory holding the pool's *.log files
	Conf     string // optional pool conf; node RPC and ZMQ come from it
	Rotate   string // off | daily
	Compress string // gzip | none
	KeepDays int    // 0 = never delete rotated logs
}

// File is a parsed cashtop.conf.
type File struct {
	Default string // name of the default pool; empty means the first pool
	Pools   []Pool
	Path    string // where the file was loaded from or last saved to
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// DefaultPath returns $CASHTOP_CONFIG, else $XDG_CONFIG_HOME/cashtop/cashtop.conf,
// else ~/.config/cashtop/cashtop.conf.
func DefaultPath() string {
	if p := os.Getenv("CASHTOP_CONFIG"); p != "" {
		return p
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "cashtop", "cashtop.conf")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "cashtop", "cashtop.conf")
}

// newPool returns a pool carrying the documented defaults.
func newPool(name string) Pool {
	return Pool{Name: name, Rotate: RotateOff, Compress: CompressGzip}
}

// expandHome replaces a leading ~ with the user's home directory.
func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// stripComment removes a full-line or trailing comment. A comment marker
// inside a value only counts when preceded by whitespace.
func stripComment(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '#' || s[i] == ';' {
			if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' {
				return s[:i]
			}
		}
	}
	return s
}

// Load reads and parses the file at path. A missing file returns an error
// for which errors.Is(err, os.ErrNotExist) is true.
func Load(path string) (*File, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	f, err := Parse(fh)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	f.Path = path
	return f, nil
}

// Parse reads cashtop.conf syntax from r and validates the result. Unknown
// keys are errors that carry the line number.
func Parse(r io.Reader) (*File, error) {
	f := &File{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	cur := -1
	ln := 0
	for sc.Scan() {
		ln++
		line := strings.TrimSpace(stripComment(sc.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return nil, fmt.Errorf("line %d: unterminated section header %q", ln, line)
			}
			fields := strings.Fields(line[1 : len(line)-1])
			if len(fields) != 2 || fields[0] != "pool" || !nameRe.MatchString(fields[1]) {
				return nil, fmt.Errorf("line %d: bad section %q (want [pool <name>], name of letters, digits, _ or -)", ln, line)
			}
			f.Pools = append(f.Pools, newPool(fields[1]))
			cur = len(f.Pools) - 1
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected key = value, got %q", ln, line)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if cur < 0 {
			if k != "default" {
				return nil, fmt.Errorf("line %d: unknown key %q outside a [pool] section", ln, k)
			}
			f.Default = v
			continue
		}
		p := &f.Pools[cur]
		switch k {
		case "logs":
			p.Logs = expandHome(v)
		case "conf":
			p.Conf = expandHome(v)
		case "rotate":
			p.Rotate = v
		case "compress":
			p.Compress = v
		case "keep_days":
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("line %d: keep_days must be a whole number, got %q", ln, v)
			}
			p.KeepDays = n
		default:
			return nil, fmt.Errorf("line %d: unknown key %q in [pool %s]", ln, k, p.Name)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return f, nil
}

// Validate checks unique pool names, enum values, keep_days >= 0, non-empty
// logs and that Default (when set) names an existing pool.
func (f *File) Validate() error {
	seen := map[string]bool{}
	for _, p := range f.Pools {
		if !nameRe.MatchString(p.Name) {
			return fmt.Errorf("pool name %q: use letters, digits, _ or -", p.Name)
		}
		if seen[p.Name] {
			return fmt.Errorf("duplicate pool %q", p.Name)
		}
		seen[p.Name] = true
		if p.Logs == "" {
			return fmt.Errorf("pool %q: logs is required", p.Name)
		}
		if p.Rotate != RotateOff && p.Rotate != RotateDaily {
			return fmt.Errorf("pool %q: rotate must be off or daily, got %q", p.Name, p.Rotate)
		}
		if p.Compress != CompressGzip && p.Compress != CompressNone {
			return fmt.Errorf("pool %q: compress must be gzip or none, got %q", p.Name, p.Compress)
		}
		if p.KeepDays < 0 {
			return fmt.Errorf("pool %q: keep_days must be 0 or more, got %d", p.Name, p.KeepDays)
		}
	}
	if f.Default != "" && !seen[f.Default] {
		return fmt.Errorf("default pool %q is not defined", f.Default)
	}
	return nil
}

// Pool returns the named pool; an empty name selects the default pool, or the
// first pool when no default is set.
func (f *File) Pool(name string) (Pool, error) {
	if name == "" {
		name = f.Default
	}
	if name == "" {
		if len(f.Pools) == 0 {
			return Pool{}, errors.New("no pools configured")
		}
		return f.Pools[0], nil
	}
	for _, p := range f.Pools {
		if p.Name == name {
			return p, nil
		}
	}
	return Pool{}, fmt.Errorf("pool %q not found", name)
}

// Upsert replaces the pool with the same name, or appends it. Empty Rotate or
// Compress take the defaults.
func (f *File) Upsert(p Pool) {
	if p.Rotate == "" {
		p.Rotate = RotateOff
	}
	if p.Compress == "" {
		p.Compress = CompressGzip
	}
	for i := range f.Pools {
		if f.Pools[i].Name == p.Name {
			f.Pools[i] = p
			return
		}
	}
	f.Pools = append(f.Pools, p)
}

// Save validates and writes the file atomically (temp file + rename) with mode
// 0600, creating the directory with mode 0700. The output re-parses to the
// same content.
func (f *File) Save(path string) error {
	if err := f.Validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".cashtop.conf.*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(f.render()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	f.Path = path
	return nil
}

// render produces the commented file text.
func (f *File) render() string {
	var b strings.Builder
	b.WriteString("# cashtop.conf\n")
	b.WriteString("# One [pool <name>] section per pool. Run `cashtop <name>` to open one.\n")
	if f.Default != "" {
		fmt.Fprintf(&b, "default = %s\n", f.Default)
	} else {
		b.WriteString("# default = main    # pool opened by a bare `cashtop`; first pool when unset\n")
	}
	for _, p := range f.Pools {
		fmt.Fprintf(&b, "\n[pool %s]\n", p.Name)
		fmt.Fprintf(&b, "logs      = %s\n", p.Logs)
		if p.Conf != "" {
			fmt.Fprintf(&b, "conf      = %s\n", p.Conf)
		} else {
			b.WriteString("# conf    = /path/to/pool.conf   # optional: node RPC and ZMQ come from here\n")
		}
		fmt.Fprintf(&b, "rotate    = %s    # off | daily\n", p.Rotate)
		fmt.Fprintf(&b, "compress  = %s   # gzip | none\n", p.Compress)
		fmt.Fprintf(&b, "keep_days = %d    # 0 = never delete rotated logs\n", p.KeepDays)
	}
	return b.String()
}
