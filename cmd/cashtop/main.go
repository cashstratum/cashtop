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

// Command cashtop is a terminal dashboard for a CashStratum pool.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/app"
	"github.com/cashstratum/cashtop/v2/internal/config"
	"github.com/cashstratum/cashtop/v2/internal/demo"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
	"github.com/cashstratum/cashtop/v2/internal/ui"
)

const version = "2.0.0"

type options struct {
	showVersion     bool
	demo            bool
	demoProfile     string
	quiet           bool
	ascii           bool
	noColor         bool
	notify          string
	reduceMotion    bool
	replayLastBlock bool
	conf            string
	root            string
	logPath         string
	snapshotOnce    bool
	snapshotWait    time.Duration
	renderFrame     string
	size            string
	theme           string

	once bool   // index: one pass, then exit
	cmd  string // "", cmdInit, cmdIndex or cmdVersion
	pool string // pool name from cashtop.conf
}

// Subcommands. A pool in cashtop.conf named like one of them cannot be
// opened by name.
const (
	cmdInit    = "init"
	cmdIndex   = "index"
	cmdVersion = "version"
	cmdHelp    = "help"
)

// demoFlag accepts --demo and --demo=<profile>.
type demoFlag struct{ o *options }

func (f demoFlag) String() string {
	if f.o == nil || !f.o.demo {
		return "false"
	}
	if f.o.demoProfile == "" {
		return "true"
	}
	return f.o.demoProfile
}

func (f demoFlag) IsBoolFlag() bool { return true }

func (f demoFlag) Set(v string) error {
	switch v {
	case "true", "1", "t", "T", "TRUE", "True":
		f.o.demo, f.o.demoProfile = true, ""
	case "false", "0", "f", "F", "FALSE", "False":
		f.o.demo, f.o.demoProfile = false, ""
	case "showcase":
		f.o.demo, f.o.demoProfile = true, v
	default:
		return fmt.Errorf("unknown demo profile %q (want showcase)", v)
	}
	return nil
}

// parseSize reads "WxH".
func parseSize(s string) (int, int, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(s), "x")
	w, err1 := strconv.Atoi(ws)
	h, err2 := strconv.Atoi(hs)
	if !ok || err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("invalid --size %q (want WxH, e.g. 120x36)", s)
	}
	return w, h, nil
}

func parseFlags(args []string) (options, error) { return parseArgs(args, nil) }

// parseArgs parses the command line; out, when set, receives the usage text.
func parseArgs(args []string, out io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("cashtop", flag.ContinueOnError)
	if out != nil {
		fs.SetOutput(out)
	}
	fs.BoolVar(&o.showVersion, "version", false, "print version and exit")
	fs.Var(demoFlag{&o}, "demo", "run against generated demo data; --demo=showcase for a busy sample pool")
	fs.BoolVar(&o.quiet, "quiet", false, "suppress celebrations and notifications")
	fs.BoolVar(&o.ascii, "ascii", false, "use ASCII-only glyphs")
	fs.BoolVar(&o.noColor, "no-color", false, "disable colour output")
	fs.StringVar(&o.notify, "notify", "auto", "notification mode: auto|bell|osc9|osc777|off")
	fs.BoolVar(&o.reduceMotion, "reduce-motion", false, "disable animations")
	fs.BoolVar(&o.replayLastBlock, "replay-last-block", false, "replay the most recent block celebration")
	fs.StringVar(&o.conf, "conf", "", "path to the pool configuration file")
	fs.StringVar(&o.root, "root", "", "pool root directory")
	fs.StringVar(&o.logPath, "log", "", "pool log file; default <logdir>/<name>.log from the conf, else <root>/logs/cashstratum.log")
	fs.BoolVar(&o.once, "once", false, "with index: sync every pool once, run one maintenance pass and exit")
	fs.BoolVar(&o.snapshotOnce, "snapshot-once", false, "")
	fs.DurationVar(&o.snapshotWait, "snapshot-wait", 0, "")
	fs.StringVar(&o.renderFrame, "render-frame", "", "")
	fs.StringVar(&o.size, "size", "120x36", "")
	fs.StringVar(&o.theme, "theme", "cashgreen", "colour theme: cashgreen|mono")
	fs.Usage = func() { usage(fs) }
	// The flag package stops at the first word that is not a flag, so the
	// words are taken out one by one and the flags after them parsed too:
	// "cashtop prop --ascii" and "cashtop --ascii prop" mean the same.
	var words []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return o, err
		}
		rest = fs.Args()
		if len(rest) == 0 {
			break
		}
		words, rest = append(words, rest[0]), rest[1:]
	}
	switch len(words) {
	case 0:
	case 1:
		switch w := words[0]; w {
		case cmdInit, cmdIndex, cmdVersion, cmdHelp:
			o.cmd = w
		default:
			o.pool = w
		}
	default:
		return o, fmt.Errorf("too many arguments: %s", strings.Join(words, " "))
	}
	if o.once && o.cmd != cmdIndex {
		return o, fmt.Errorf("--once only applies to cashtop index")
	}
	if (o.cmd == cmdIndex || o.cmd == cmdInit) && (o.demo || o.snapshotOnce || o.renderFrame != "") {
		return o, fmt.Errorf("--demo, --snapshot-once and --render-frame do not apply to cashtop %s", o.cmd)
	}
	switch o.notify {
	case "auto", "bell", "osc9", "osc777", "off":
	default:
		return o, fmt.Errorf("invalid --notify value %q", o.notify)
	}
	if _, err := ui.ThemeNamed(o.theme); err != nil {
		return o, err
	}
	if o.renderFrame != "" && !o.demo {
		return o, fmt.Errorf("--render-frame needs --demo or --demo=showcase")
	}
	return o, nil
}

func usage(fs *flag.FlagSet) {
	w := fs.Output()
	fmt.Fprintln(w, `Usage:
  cashtop [flags]              open the default pool from cashtop.conf (or auto-detect one)
  cashtop <pool> [flags]       open a named pool from cashtop.conf
  cashtop init                 add or update a pool in cashtop.conf
  cashtop index [--once]       keep the cache of every configured pool warm; rotate logs
  cashtop version              print the version

Flags:`)
	fs.VisitAll(func(f *flag.Flag) {
		if f.Usage != "" {
			fmt.Fprintf(w, "  --%s\n    \t%s\n", f.Name, f.Usage)
		}
	})
	fmt.Fprintln(w, "\nEnvironment: CASHTOP_CONFIG (config path), XDG_CONFIG_HOME, XDG_CACHE_HOME.")
}

// printFrame writes one fully rendered frame of the demo data to stdout.
func printFrame(o options, caps termcap.Caps, stdout io.Writer) error {
	w, h, err := parseSize(o.size)
	if err != nil {
		return err
	}
	th, err := ui.ThemeNamed(o.theme)
	if err != nil {
		return err
	}
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	var prov ui.Provider = demo.New(demo.Options{Seed: 1, Now: now})
	if o.demoProfile == "showcase" {
		prov = demo.Showcase(demo.Options{Seed: 7, Now: now})
	}
	caps.Glyphs, caps.NoColor, caps.Quiet, caps.Notify = termcap.UTF8, false, true, termcap.NotifyOff
	if o.ascii {
		caps.Glyphs = termcap.ASCII
	}
	frame, err := ui.RenderFrame(prov, ui.Options{Caps: caps, Theme: &th, Now: func() time.Time { return now }, Motion: !o.reduceMotion},
		o.renderFrame, w, h)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, frame+"\n")
	return err
}

// env is what run needs from the process: tests substitute every part.
type env struct {
	getenv func(string) string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	// tty reports that stdin and stdout are a terminal, so the first-run
	// setup may ask questions.
	tty bool
	// signals ends a long-running command; nil means SIGINT and SIGTERM.
	signals func(context.Context) (context.Context, context.CancelFunc)
	// programOpts are extra bubbletea options (input, output, context);
	// tests use them to run the dashboard without a terminal.
	programOpts []tea.ProgramOption
	// onProgram, when set, receives the dashboard program before it runs.
	onProgram func(*tea.Program)
}

// target is a resolved pool: what the dashboard and the indexer open. Both
// resolve a pool the same way, so they share one cache (it is keyed by root).
type target struct {
	name string
	root string
	logs string // logs folder; empty means <root>/logs
	conf string
	log  string // empty resolves it from root and conf
}

// configPath is where cashtop.conf lives: $CASHTOP_CONFIG, else
// $XDG_CONFIG_HOME/cashtop/cashtop.conf, else ~/.config/cashtop/cashtop.conf.
// It is empty when none of them is known.
func configPath(getenv func(string) string) string {
	if p := getenv("CASHTOP_CONFIG"); p != "" {
		return p
	}
	if x := getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "cashtop", "cashtop.conf")
	}
	if h := getenv("HOME"); h != "" {
		return filepath.Join(h, ".config", "cashtop", "cashtop.conf")
	}
	return ""
}

// loadConfig reads cashtop.conf; a missing file is not an error (nil File).
func loadConfig(path string) (*config.File, error) {
	if path == "" {
		return nil, nil
	}
	f, err := config.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return f, err
}

// poolNames lists the configured pools for error messages.
func poolNames(f *config.File) string {
	var n []string
	for _, p := range f.Pools {
		n = append(n, p.Name)
	}
	if len(n) == 0 {
		return "none"
	}
	return strings.Join(n, ", ")
}

// pickPool returns the named pool, or an error that lists the configured ones.
func pickPool(f *config.File, path, name string) (config.Pool, error) {
	if f == nil {
		return config.Pool{}, fmt.Errorf("pool %q not found: there is no %s (run cashtop init to create it)", name, displayPath(path))
	}
	p, err := f.Pool(name)
	if err != nil {
		return config.Pool{}, fmt.Errorf("pool %q not found in %s; configured pools: %s", name, f.Path, poolNames(f))
	}
	return p, nil
}

func displayPath(p string) string {
	if p == "" {
		return "cashtop.conf"
	}
	return p
}

// poolTarget maps a configured pool onto what cashtop opens: the log found
// in the logs folder, the folder above it as the root, and the pool conf
// (the configured one, else one found beside the logs folder).
func poolTarget(p config.Pool) (target, error) {
	logs := p.Logs
	if abs, err := filepath.Abs(logs); err == nil {
		logs = abs
	}
	logs = filepath.Clean(logs)
	lp, err := config.FindLog(logs)
	if err != nil {
		// Right after a rotation the live log does not exist until the pool
		// reopens it; its rotated siblings still name it.
		var ok bool
		if lp, ok = rotatedLive(logs); !ok {
			return target{}, fmt.Errorf("pool %s: %w", p.Name, err)
		}
	}
	conf := p.Conf
	if conf == "" {
		conf = config.GuessConf(logs)
	}
	return target{name: p.Name, root: filepath.Dir(logs), logs: logs, conf: conf, log: lp}, nil
}

// rotatedRe matches a rotated log name: <name>.log.YYYYMMDD[.N][.gz].
var rotatedRe = regexp.MustCompile(`^(.+\.log)\.\d{8}(\.\d+)?(\.gz)?$`)

// rotatedLive returns the live log path that the newest rotated log in logs
// was renamed from, preferring the stock names.
func rotatedLive(logs string) (string, bool) {
	ents, err := os.ReadDir(logs)
	if err != nil {
		return "", false
	}
	newest := map[string]string{} // live name -> newest rotated name
	for _, e := range ents {
		if m := rotatedRe.FindStringSubmatch(e.Name()); m != nil && e.Type().IsRegular() && e.Name() > newest[m[1]] {
			newest[m[1]] = e.Name()
		}
	}
	for _, n := range []string{"cashstratum.log", "ckpool.log"} {
		if newest[n] != "" {
			return filepath.Join(logs, n), true
		}
	}
	names := make([]string, 0, len(newest))
	for n := range newest {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "", false
	}
	return filepath.Join(logs, names[0]), true
}

// explicit reports whether the pool was named by flags.
func (o options) explicit() bool { return o.root != "" || o.conf != "" || o.logPath != "" }

// override applies --root, --conf and --log over a configured pool.
func (o options) override(t target) target {
	if o.root != "" {
		t.root = o.root
		t.logs = ""
		if o.logPath == "" {
			t.log = ""
		}
	}
	if o.conf != "" {
		t.conf = o.conf
	}
	if o.logPath != "" {
		t.log = o.logPath
	}
	return t
}

// detectTarget finds a pool from the flags and the standard locations, as
// cashtop always has (see app.ResolveRoot).
func detectTarget(o options, getenv func(string) string) (target, error) {
	rootArg := o.root
	if rootArg == "" && o.conf == "" && o.logPath != "" {
		// The log lives in <root>/<logdir>/, so a lone --log names its tree.
		if abs, err := filepath.Abs(o.logPath); err == nil {
			rootArg = filepath.Dir(filepath.Dir(abs))
		}
	}
	root, conf, err := app.ResolveRoot(rootArg, o.conf, getenv)
	if err != nil {
		return target{}, err
	}
	return target{name: filepath.Base(root), root: root, conf: conf, log: o.logPath}, nil
}

// suggestLogs lists folders that look like a pool's logs, for the setup.
func suggestLogs(getenv func(string) string) []string {
	var out []string
	var globs []string
	if h := getenv("HOME"); h != "" {
		globs = append(globs, filepath.Join(h, "*", "logs"))
	}
	globs = append(globs, "/var/log/ckpool", "/var/log/cashstratum")
	for _, g := range globs {
		ms, _ := filepath.Glob(g)
		for _, m := range ms {
			if _, err := config.FindLog(m); err == nil {
				out = append(out, m)
			}
		}
	}
	return out
}

// setup asks for a pool, adds it to cashtop.conf (f may be nil) and saves it.
func setup(f *config.File, path string, e env) (config.Pool, error) {
	if path == "" {
		return config.Pool{}, errors.New("cannot tell where to save cashtop.conf: set CASHTOP_CONFIG or HOME")
	}
	stdin := e.stdin
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	p, err := config.Prompt(stdin, e.stdout, suggestLogs(e.getenv))
	if err != nil {
		return config.Pool{}, err
	}
	if f == nil {
		f = &config.File{}
	}
	f.Upsert(p)
	if err := f.Save(path); err != nil {
		return config.Pool{}, err
	}
	fmt.Fprintf(e.stdout, "Saved %s. Run `cashtop %s` to open this pool.\n", path, p.Name)
	return p, nil
}

// resolveTUI picks the pool the dashboard opens. A named pool comes from
// cashtop.conf, with the flags overriding its fields. Without a name, flags
// that name a pool win over the config's default pool; with neither, the
// default pool is opened, else a pool is auto-detected, else (on a
// terminal) the setup asks once and saves the answer.
func resolveTUI(o options, e env) (target, error) {
	cp := configPath(e.getenv)
	f, err := loadConfig(cp)
	if err != nil {
		return target{}, err
	}
	if o.pool != "" {
		p, err := pickPool(f, cp, o.pool)
		if err != nil {
			return target{}, err
		}
		t, err := poolTarget(p)
		if err != nil {
			return target{}, err
		}
		return o.override(t), nil
	}
	if f != nil && len(f.Pools) > 0 && !o.explicit() {
		p, err := f.Pool("")
		if err != nil {
			return target{}, err
		}
		return poolTarget(p)
	}
	t, err := detectTarget(o, e.getenv)
	if errors.Is(err, app.ErrNoRoot) && !o.explicit() && e.tty {
		p, err := setup(f, cp, e)
		if err != nil {
			return target{}, err
		}
		return poolTarget(p)
	}
	return t, err
}

// openLive opens the live data source for a pool. Diagnostics go to a file
// in the cache directory, never to the terminal. With background, the
// dashboard starts from the cached state and the index catches up behind it.
func openLive(t target, caps termcap.Caps, background bool) (*app.App, func(), error) {
	lg := log.New(io.Discard, "", log.LstdFlags)
	closeLog := func() {}
	dir := poolindex.CacheDirFor(t.root)
	if err := os.MkdirAll(dir, 0o700); err == nil {
		if f, err := os.OpenFile(filepath.Join(dir, "cashtop.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			lg.SetOutput(f)
			closeLog = func() { f.Close() }
		}
	}
	log.SetOutput(lg.Writer())
	a, err := app.Open(app.Config{Root: t.root, LogsDir: t.logs, Conf: t.conf, LogPath: t.log, Caps: caps, Log: lg, Background: background})
	if err != nil {
		closeLog()
		return nil, nil, err
	}
	return a, func() {
		if err := a.Close(); err != nil {
			lg.Printf("closing the index: %v", err)
		}
		closeLog()
	}, nil
}

// indexTargets lists the pools the indexer serves: the one named by flags,
// else every pool in cashtop.conf, else the auto-detected pool. A configured
// pool whose logs cannot be found is reported and skipped.
func indexTargets(o options, e env) ([]app.ServicePool, error) {
	if o.explicit() {
		t, err := detectTarget(o, e.getenv)
		if err != nil {
			return nil, err
		}
		return []app.ServicePool{servicePool(t, config.Pool{})}, nil
	}
	cp := configPath(e.getenv)
	f, err := loadConfig(cp)
	if err != nil {
		return nil, err
	}
	if f == nil || len(f.Pools) == 0 {
		t, err := detectTarget(o, e.getenv)
		if err != nil {
			return nil, err
		}
		return []app.ServicePool{servicePool(t, config.Pool{})}, nil
	}
	var out []app.ServicePool
	for _, p := range f.Pools {
		t, err := poolTarget(p)
		if err != nil {
			fmt.Fprintf(e.stderr, "cashtop index: pool=%s skipped: %v\n", p.Name, err)
			continue
		}
		out = append(out, servicePool(t, p))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no configured pool has a readable log (%s)", f.Path)
	}
	return out, nil
}

func servicePool(t target, p config.Pool) app.ServicePool {
	rot, comp := p.Rotate, p.Compress
	if rot == "" {
		rot = config.RotateOff
	}
	if comp == "" {
		comp = config.CompressGzip
	}
	return app.ServicePool{Name: t.name, Root: t.root, LogsDir: t.logs, Conf: t.conf, LogPath: t.log,
		Rotate: rot, Compress: comp, KeepDays: p.KeepDays}
}

// runIndex is `cashtop index`: one line per event on stderr, so journald
// keeps a readable log. Exit 2 when there is nothing to index, 1 when no
// pool could be opened.
func runIndex(o options, e env) int {
	pools, err := indexTargets(o, e)
	if err != nil {
		fmt.Fprintln(e.stderr, "cashtop index:", err)
		return 2
	}
	var mu sync.Mutex
	logf := func(format string, args ...any) {
		line := strings.ReplaceAll(fmt.Sprintf(format, args...), "\n", " ")
		mu.Lock()
		fmt.Fprintln(e.stderr, "cashtop index: "+line)
		mu.Unlock()
	}
	signals := e.signals
	if signals == nil {
		signals = func(ctx context.Context) (context.Context, context.CancelFunc) {
			return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		}
	}
	ctx, stop := signals(context.Background())
	defer stop()
	start := time.Now()
	if err := app.RunService(ctx, app.ServiceOptions{Pools: pools, Once: o.once, Logf: logf}); err != nil {
		logf("%v", err)
		return 1
	}
	if o.once {
		logf("done in %s", time.Since(start).Round(time.Millisecond))
	}
	return 0
}

// runInit is `cashtop init`: ask for a pool and add or update it.
func runInit(e env) int {
	cp := configPath(e.getenv)
	f, err := loadConfig(cp)
	if err != nil {
		fmt.Fprintln(e.stderr, "cashtop:", err)
		return 2
	}
	if _, err := setup(f, cp, e); err != nil {
		fmt.Fprintln(e.stderr, "cashtop:", err)
		return 1
	}
	return 0
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	return runEnv(args, env{getenv: getenv, stdout: stdout, stderr: stderr})
}

func runEnv(args []string, e env) int {
	o, err := parseFlags(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(e.stderr, "cashtop:", err)
		return 2
	}
	switch {
	case o.showVersion || o.cmd == cmdVersion:
		fmt.Fprintln(e.stdout, "cashtop", version)
		return 0
	case o.cmd == cmdHelp:
		fmt.Fprintln(e.stdout, "cashtop", version)
		_, _ = parseArgs([]string{"-h"}, e.stdout)
		return 0
	case o.cmd == cmdInit:
		return runInit(e)
	case o.cmd == cmdIndex:
		return runIndex(o, e)
	}
	caps := termcap.Detect(e.getenv, termcap.Flags{ASCII: o.ascii, NoColor: o.noColor, Quiet: o.quiet, Notify: o.notify})

	if o.renderFrame != "" {
		if err := printFrame(o, caps, e.stdout); err != nil {
			fmt.Fprintln(e.stderr, "cashtop:", err)
			return 2
		}
		return 0
	}

	var (
		prov    ui.Provider
		live    *app.App
		cleanup func()
		poll    time.Duration
	)
	if o.demo {
		if o.demoProfile == "showcase" {
			prov = demo.Showcase(demo.Options{Seed: 7, Now: time.Now()})
		} else {
			prov = demo.New(demo.Options{Seed: 1, Now: time.Now()})
		}
		poll = 2 * time.Second
	} else {
		t, err := resolveTUI(o, e)
		if err != nil {
			fmt.Fprintln(e.stderr, "cashtop:", err)
			return 2
		}
		// A one-shot snapshot must print complete data, so it waits for the
		// catch-up; the dashboard draws first and catches up behind.
		live, cleanup, err = openLive(t, caps, !o.snapshotOnce)
		if err != nil {
			fmt.Fprintln(e.stderr, "cashtop:", err)
			return 2
		}
		defer cleanup()
		prov = live
	}

	if o.snapshotOnce {
		if live != nil {
			live.RefreshNode(context.Background())
			if o.snapshotWait > 0 {
				waitForRewards(live, o.snapshotWait)
			}
		}
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(prov.Snapshot().Clean()); err != nil {
			fmt.Fprintln(e.stderr, "cashtop:", err)
			return 1
		}
		return 0
	}
	m := ui.New(prov, ui.Options{Caps: caps, Motion: !o.reduceMotion, PollInterval: poll})
	p := tea.NewProgram(m, append(termcap.ProgramOptions(caps, nil), e.programOpts...)...)
	if e.onProgram != nil {
		e.onProgram(p)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if live != nil {
		done := make(chan struct{})
		go func() { live.Run(ctx, p.Send); close(done) }()
		// Runs before cleanup: stop the loops and wait for them, so the index
		// is closed only after the last enrichment has been written.
		defer func() { cancel(); <-done }()
	}
	if o.replayLastBlock {
		// The same path as ":test-celebrate": with no block yet it shows a
		// stand-in at the current height.
		replay := ui.ReplayCmd(caps, prov.Snapshot(), time.Now())
		go func() { p.Send(replay()) }()
	}
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(e.stderr, "cashtop:", err)
		return 1
	}
	return 0
}

// isTerminal reports whether f is a character device (a terminal).
func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// osExit is os.Exit; tests replace it to run main.
var osExit = os.Exit

func main() {
	osExit(runEnv(os.Args[1:], env{getenv: os.Getenv, stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		tty: isTerminal(os.Stdin) && isTerminal(os.Stdout)}))
}

// waitForRewards runs the live loops until every accepted block has a reward
// or d has passed, whichever comes first.
func waitForRewards(a *app.App, d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	done := make(chan struct{})
	go func() {
		a.Run(ctx, func(tea.Msg) {})
		close(done)
	}()
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-t.C:
			if a.RewardsComplete() {
				cancel()
				break loop
			}
		}
	}
	<-done
}
