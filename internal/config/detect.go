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
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// logLineRe matches the timestamp prefix CKPool and CashStratum write.
var logLineRe = regexp.MustCompile(`^\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3}\] `)

// firstLineMatches reports whether the first non-empty line of the file has
// the pool log format.
func firstLineMatches(path string) bool {
	fh, err := os.Open(path)
	if err != nil {
		return false
	}
	defer fh.Close()
	r := bufio.NewReaderSize(fh, 64*1024)
	for i := 0; i < 64; i++ {
		line, err := r.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) != "" {
			return logLineRe.MatchString(line)
		}
		if err != nil {
			return false
		}
	}
	return false
}

// FindLog returns the pool log inside logsDir: a <name>.log whose first
// non-empty line looks like `[YYYY-MM-DD HH:MM:SS.mmm] ...`. It prefers
// cashstratum.log, then ckpool.log, then any other matching *.log.
func FindLog(logsDir string) (string, error) {
	st, err := os.Stat(logsDir)
	if err != nil {
		return "", fmt.Errorf("logs folder %s: %w", logsDir, err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%s is not a folder", logsDir)
	}
	matches, _ := filepath.Glob(filepath.Join(logsDir, "*.log"))
	sort.Strings(matches)
	ordered := make([]string, 0, len(matches))
	for _, pref := range []string{"cashstratum.log", "ckpool.log"} {
		for _, m := range matches {
			if filepath.Base(m) == pref {
				ordered = append(ordered, m)
			}
		}
	}
	for _, m := range matches {
		if b := filepath.Base(m); b != "cashstratum.log" && b != "ckpool.log" {
			ordered = append(ordered, m)
		}
	}
	for _, m := range ordered {
		if firstLineMatches(m) {
			return m, nil
		}
	}
	return "", fmt.Errorf("no pool log found in %s: expected a *.log (such as cashstratum.log or ckpool.log) whose lines start like \"[2026-01-31 12:00:00.123] \"", logsDir)
}

// GuessConf looks in the parent folder of logsDir for the pool conf: first
// <log-stem>.conf, then cashstratum.conf, then ckpool.conf, then any single
// other *.conf. It returns "" when there is none.
func GuessConf(logsDir string) string {
	parent := filepath.Dir(filepath.Clean(logsDir))
	var names []string
	if lp, err := FindLog(logsDir); err == nil {
		base := filepath.Base(lp)
		names = append(names, strings.TrimSuffix(base, filepath.Ext(base))+".conf")
	}
	names = append(names, "cashstratum.conf", "ckpool.conf")
	for _, n := range names {
		p := filepath.Join(parent, n)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	others, _ := filepath.Glob(filepath.Join(parent, "*.conf"))
	sort.Strings(others)
	if len(others) > 0 {
		return others[0]
	}
	return ""
}

const promptMaxTries = 5

// Prompt runs the interactive first-run setup over in/out. suggestions are
// auto-detected logs folders offered as numbered choices; the user may pick a
// number or type a path. The folder must pass FindLog, with up to five tries.
// It then asks for a pool name (default "main") and returns the Pool with
// Conf from GuessConf.
func Prompt(in io.Reader, out io.Writer, suggestions []string) (Pool, error) {
	rd := bufio.NewReader(in)
	ask := func(q string) (string, error) {
		fmt.Fprint(out, q)
		s, err := rd.ReadString('\n')
		if err != nil && strings.TrimSpace(s) == "" {
			if errors.Is(err, io.EOF) {
				return "", errors.New("setup cancelled: input ended")
			}
			return "", err
		}
		return strings.TrimSpace(s), nil
	}

	fmt.Fprintln(out, "cashtop needs to know where your pool writes its logs.")
	fmt.Fprintln(out, "The answer is saved to cashtop.conf so you are only asked once.")
	if len(suggestions) > 0 {
		fmt.Fprintln(out, "\nFound these pool log folders:")
		for i, s := range suggestions {
			fmt.Fprintf(out, "  %d) %s\n", i+1, s)
		}
	}
	q := "\nLogs folder (path): "
	if len(suggestions) > 0 {
		q = "\nLogs folder (number or path): "
	}

	var logs string
	for try := 1; ; try++ {
		ans, err := ask(q)
		if err != nil {
			return Pool{}, err
		}
		cand := ans
		if n, err := strconv.Atoi(ans); err == nil && n >= 1 && n <= len(suggestions) {
			cand = suggestions[n-1]
		}
		cand = expandHome(cand)
		if cand == "" {
			err = errors.New("no folder given")
		} else {
			_, err = FindLog(cand)
		}
		if err == nil {
			logs = filepath.Clean(cand)
			break
		}
		fmt.Fprintf(out, "  %v\n", err)
		if try >= promptMaxTries {
			return Pool{}, fmt.Errorf("no valid logs folder after %d tries", promptMaxTries)
		}
	}

	name, err := ask("Pool name [main]: ")
	if err != nil {
		return Pool{}, err
	}
	if name == "" {
		name = "main"
	}
	for !nameRe.MatchString(name) {
		fmt.Fprintln(out, "  Use letters, digits, _ or - only.")
		if name, err = ask("Pool name [main]: "); err != nil {
			return Pool{}, err
		}
		if name == "" {
			name = "main"
		}
	}
	p := newPool(name)
	p.Logs = logs
	p.Conf = GuessConf(logs)
	if p.Conf != "" {
		fmt.Fprintf(out, "Using pool conf %s for node RPC and ZMQ.\n", p.Conf)
	} else {
		fmt.Fprintln(out, "No pool conf found next to the logs; node panels stay hidden.")
	}
	return p, nil
}
