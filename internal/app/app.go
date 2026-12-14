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

// Package app is the live data source: it reads a pool install read-only
// (log, users, pool status, sharelogs, solve records), asks the node over
// read-only RPC and ZMQ, and feeds the terminal UI.
package app

import (
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/celebrate"
	"github.com/cashstratum/cashtop/v2/internal/ckconf"
	"github.com/cashstratum/cashtop/v2/internal/events"
	"github.com/cashstratum/cashtop/v2/internal/feed"
	"github.com/cashstratum/cashtop/v2/internal/logset"
	"github.com/cashstratum/cashtop/v2/internal/poolfmt"
	"github.com/cashstratum/cashtop/v2/internal/poolindex"
	"github.com/cashstratum/cashtop/v2/internal/poolindex/tail"
	"github.com/cashstratum/cashtop/v2/internal/rpc"
	"github.com/cashstratum/cashtop/v2/internal/solvecheck"
	"github.com/cashstratum/cashtop/v2/internal/termcap"
	"github.com/cashstratum/cashtop/v2/internal/ui"
	"github.com/cashstratum/cashtop/v2/internal/zmqsub"
)

// Config configures an App.
type Config struct {
	Root string // pool install directory
	// LogsDir is the pool's logs folder (users/, pool/ and the sharelog
	// height directories); empty means <Root>/logs.
	LogsDir string
	Conf    string // pool configuration file; empty disables RPC and ZMQ
	// LogPath is the pool log to follow; empty resolves it from Root and
	// Conf (see ResolveLogPath).
	LogPath string
	Caps    termcap.Caps

	CacheDir string // index cache override
	Memory   bool   // keep the index in memory only

	Poll        time.Duration // log poll interval; default 500 ms
	StatsEvery  time.Duration // users / pool status / sharelog refresh; default 5 s
	RPCEvery    time.Duration // node refresh; default 15 s
	OrphanEvery int           // network blocks between orphan re-checks; default 6
	Backlog     int64         // bytes of log history shown in the feed at start; default 64 KiB

	NoNode bool // never contact the node (no RPC, no ZMQ)
	Now    func() time.Time

	// Mode is how the index relates to its cache; the zero value is
	// poolindex.ModeAuto.
	Mode poolindex.Mode
	// Background makes Open return as soon as the cached snapshot is
	// loaded: the index starts as a reader of the cache and the catch-up
	// with the log runs in the background, after which the App switches to
	// the up-to-date index (see CatchingUp). Ignored with Memory.
	Background bool
	// Headless opens only the index and the node: no feed, no events and
	// no pool file stats. The indexer service uses it.
	Headless bool

	// ProcNet is the directory holding the kernel TCP tables; empty means
	// /proc/net on Linux and no listener check elsewhere.
	ProcNet string
	Log     *log.Logger // diagnostics; nil discards. Never stdout.
}

const maxFeed = 2000

// App is a live ui.Provider.
type App struct {
	cfg        Config
	bestWarned map[string]bool
	logPath    string
	ixp        atomic.Pointer[poolindex.Index]
	tl         *tail.Tailer
	fe         *feed.Engine
	join       poolfmt.Joiner
	ev         *events.Engine

	node     *rpc.Client
	enricher events.Node     // reward and hash lookups; the node client unless replaced
	chain    solvecheck.Node // coinbase lookups for the ownership rule; the node client unless replaced
	owner    solvecheck.Owner
	zmqEP    string
	zmqSub   atomic.Pointer[zmqsub.Subscriber]
	kick     chan struct{}
	netBlks  atomic.Int64

	// The catch-up of a Background open: catching is true until it ends,
	// and caughtUp is closed then (nil without a background catch-up).
	// ixMu orders the swap to the caught-up index against Close.
	catching atomic.Bool
	caughtUp chan struct{}
	ixMu     sync.Mutex
	isClosed bool

	// Feed offsets are made monotonic across log rotations: each inode the
	// feed tailer reads gets a base, so a new file's lines always sort after
	// everything already seen (the events engine orders by offset).
	bases map[uint64]int64
	vEnd  int64

	closed  sync.Once
	mu      sync.Mutex
	feed    []ui.FeedRow
	stats   fileStats
	net     ui.NetworkInfo
	logNet  logNet
	nb      netTrack
	lastLog time.Time // newest timestamp seen on a parsed log line
	ports   []int     // stratum listen ports from the pool configuration
	rewards map[int64]int64
	retries map[int64]retryState // failed reward lookups by height
	hint    string
	flav    poolfmt.FlavourDetector // evidence of the daemon family; under mu
	btcPool bool                    // the pool address is bech32 Bitcoin

	prop     bool  // the pool pays its miners pro rata
	minersBP int64 // the miners' pot of a pro-rata pool, in basis points of the coinbase
	coinbase int64 // coinbase value of the node's current template; zero when unknown
}

// logNet is what the log itself says about the network and template.
type logNet struct {
	diff        float64
	zmq         time.Time
	tmpl        time.Time
	tmplTxs     int
	tipHash     string
	tipHashTime time.Time
}

// openIndex opens a pool index; tests replace it to hold an open back.
var openIndex = poolindex.Open

// Open opens the index, seeds the block-find dedupe set and positions the
// feed tailer at the end of the live log, so nothing already in the log is
// ever announced as new.
func Open(cfg Config) (*App, error) {
	if cfg.Poll <= 0 {
		cfg.Poll = 500 * time.Millisecond
	}
	if cfg.StatsEvery <= 0 {
		cfg.StatsEvery = 5 * time.Second
	}
	if cfg.RPCEvery <= 0 {
		cfg.RPCEvery = 15 * time.Second
	}
	if cfg.OrphanEvery <= 0 {
		cfg.OrphanEvery = 6
	}
	if cfg.Backlog <= 0 {
		cfg.Backlog = 64 << 10
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = log.New(io.Discard, "", 0)
	}
	a := &App{cfg: cfg, logPath: ResolveLogPath(cfg.Root, cfg.Conf, cfg.LogPath),
		kick: make(chan struct{}, 1), rewards: map[int64]int64{}, retries: map[int64]retryState{},
		bases: map[uint64]int64{}}

	if _, err := os.Stat(a.logPath); os.IsNotExist(err) {
		// Right after a rename rotation the live log is missing until the
		// daemon reopens it; the rotated siblings show that is the case.
		if rot, _ := logset.Rotated(a.logPath); len(rot) > 0 {
			cfg.Log.Printf("waiting for the pool to reopen %s after rotation", a.logPath)
		} else {
			cfg.Log.Printf("log file %s does not exist; if the daemon runs with another -n, pass --log", a.logPath)
		}
	}

	opt := poolindex.Options{Root: cfg.Root, LogsDir: cfg.logsDir(), LogPath: a.logPath, CacheDir: cfg.CacheDir,
		Memory: cfg.Memory, Tail: tail.Options{Poll: cfg.Poll}, Mode: cfg.Mode}
	background := cfg.Background && !cfg.Memory && !cfg.Headless && cfg.Mode != poolindex.ModeReader
	if background {
		// Reading the saved state is cheap; bringing it up to date with the
		// log is not, so the screen starts from the cache.
		opt.Mode = poolindex.ModeReader
	}
	ix, err := openIndex(opt)
	if err != nil {
		return nil, err
	}
	a.ixp.Store(ix)
	a.logOpen("open", ix)

	if !cfg.Headless {
		if err := a.openFeed(ix.Snapshot()); err != nil {
			ix.Close()
			return nil, err
		}
	}

	a.ports = stratumPorts(cfg.Conf)
	if !cfg.NoNode && cfg.Conf != "" {
		a.node, a.zmqEP = loadNode(cfg.Conf, cfg.Log)
		if a.node != nil {
			a.enricher = a.node
			a.chain = a.node
		}
	}
	a.mu.Lock()
	a.flav.ObserveLogName(a.logPath)
	a.btcPool = poolfmt.IsBitcoinAddress(ckconf.LoadPoolAddress(cfg.Conf))
	a.syncFlavourLocked()
	a.mu.Unlock()
	a.owner = solvecheck.LoadOwner(cfg.Conf)
	a.prop = cfg.Conf != "" && IsProp(cfg.Conf)
	a.minersBP = poolindex.DefaultMinersPotBP
	if a.prop {
		bp, err := MinersPotBP(cfg.Conf)
		if err != nil {
			cfg.Log.Printf("%v", err)
		}
		a.minersBP = bp
	}
	if !cfg.Headless {
		a.refreshFiles()
	}
	if background {
		a.caughtUp = make(chan struct{})
		a.catching.Store(true)
		opt.Mode = poolindex.ModeWriter
		go a.catchUp(opt)
	}
	return a, nil
}

// openFeed seeds the events engine and starts the feed tailer on the live
// log: the last Backlog bytes are shown at once, and everything after the
// current end of the file is new. The tailer follows the live log on its
// own, whatever file the index cursor is in, and drains a renamed log.
func (a *App) openFeed(v poolindex.View) error {
	seen := events.Heights(nil)
	for _, b := range v.Blocks {
		seen = append(seen, b.Height)
	}
	sources := []events.SeenSource{seen}
	if f, err := os.Open(filepath.Join(a.cfg.Root, "solved-heights.idx")); err == nil {
		sources = append(sources, events.SolvedHeightsSource(f))
		f.Close()
	}
	if f, err := os.Open(filepath.Join(a.cfg.Root, "solves", "INDEX.tsv")); err == nil {
		sources = append(sources, events.SolvesIndexSource(f))
		f.Close()
	}
	a.fe = feed.NewEngine(feed.Config{})

	f, err := os.Open(a.logPath)
	if err != nil {
		// No log yet: everything the tailer reads once it appears is new.
		a.ev = events.New(-1, sources...)
		a.ev.SeedLuck(v.LastLuck)
		tl, err := tail.New(a.logPath, nil, tail.Options{Poll: a.cfg.Poll})
		if err != nil {
			return err
		}
		a.tl = tl
		return nil
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	end := st.Size()
	if ino := fileInode(st); ino != 0 {
		a.bases[ino] = 0
	}
	a.vEnd = end
	// The engine treats events at or before its start offset as history;
	// the first new line starts at end, so the boundary is one byte earlier.
	a.ev = events.New(end-1, sources...)
	// The finder's own effort needs the last per-user luck before the solve,
	// which can sit far behind the backlog; the index remembers it.
	a.ev.SeedLuck(v.LastLuck)
	a.backlog(f, end)
	tl, err := tail.Follow(a.logPath, f, end, tail.Options{Poll: a.cfg.Poll})
	if err != nil {
		f.Close()
		return err
	}
	a.tl = tl
	return nil
}

// vOff maps a feed line's offset in its own file onto the monotonic feed
// offset. A file seen for the first time starts after everything read so far.
func (a *App) vOff(l tail.Line) int64 {
	if l.Inode == 0 {
		return l.Offset
	}
	base, ok := a.bases[l.Inode]
	if !ok {
		if len(a.bases) > 0 {
			base = a.vEnd
		}
		if len(a.bases) >= 4 {
			// Only the live file and the one being drained still matter.
			lowest, low := uint64(0), int64(-1)
			for ino, b := range a.bases {
				if low < 0 || b < low {
					lowest, low = ino, b
				}
			}
			delete(a.bases, lowest)
		}
		a.bases[l.Inode] = base
	}
	a.vEnd = max(a.vEnd, base+l.End)
	return base + l.Offset
}

// backlog reads the log tail before end from f so the feed and the network
// fields are populated at once. Its events can never announce a block: they
// sit at or before the engine's start offset.
func (a *App) backlog(f *os.File, end int64) {
	from := max(end-a.cfg.Backlog, 0)
	buf := make([]byte, end-from)
	n, _ := f.ReadAt(buf, from)
	buf = buf[:n]
	off := from
	if from > 0 {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			return
		}
		buf, off = buf[i+1:], from+int64(i+1)
	}
	for len(buf) > 0 {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			break
		}
		a.line(string(buf[:i]), off, nil)
		buf, off = buf[i+1:], off+int64(i+1)
	}
	// A split message still held by the Joiner completes with the first
	// tailed line; its offset stays before the start, so it never announces.
	a.mu.Lock()
	a.appendFeed(feedRows(a.fe.Flush()))
	a.mu.Unlock()
}

// line handles one raw log line. The feed engine rejoins split messages
// itself, so it gets the raw line; the events engine and the parser get the
// lines rejoined by the Joiner. Messages for the program are appended to
// out when it is non-nil.
func (a *App) line(text string, off int64, out *[]tea.Msg) {
	rows := feedRows(a.fe.Feed(text, off))
	a.mu.Lock()
	a.appendFeed(rows)
	a.mu.Unlock()
	if out != nil && len(rows) > 0 {
		*out = append(*out, ui.FeedRowsMsg{Rows: rows})
	}
	for _, j := range a.join.Feed(text, off) {
		a.event(j.Line, j.Offset, out)
	}
}

// event handles one logical (rejoined) log line.
func (a *App) event(text string, off int64, out *[]tea.Msg) {
	ev := poolfmt.ParseLine(text)
	if ev.HasTime {
		a.noteLog(ev.Time)
	}
	if ev.Kind == poolfmt.KindUnknown {
		return
	}
	a.mu.Lock()
	a.flav.ObserveEvent(ev)
	a.syncFlavourLocked()
	switch ev.Kind {
	case poolfmt.KindNetworkDiff:
		if ev.Diff > 0 {
			a.logNet.diff = ev.Diff
			a.noteLogDiff(ev.Diff, evTime(ev, a.cfg.Now))
		}
	case poolfmt.KindZMQBlock:
		a.logNet.zmq = evTime(ev, a.cfg.Now)
	case poolfmt.KindStoredWorkbase:
		a.logNet.tmpl, a.logNet.tmplTxs = evTime(ev, a.cfg.Now), int(ev.Count)
	case poolfmt.KindBlockHashChanged:
		a.logNet.tipHash, a.logNet.tipHashTime = ev.Hash, evTime(ev, a.cfg.Now)
	}
	a.mu.Unlock()
	for _, o := range a.ev.Feed(ev, off) {
		switch o := o.(type) {
		case events.BlockFound:
			if out != nil {
				*out = append(*out, ui.BlockFoundMsg{Block: blockRow(o)})
				if c := celebrate.Cmd(a.cfg.Caps, o); c != nil {
					*out = append(*out, cmdMsg{c})
				}
			}
			go a.enrich(o.Height)
		case events.BlockUpdate:
			if out != nil {
				*out = append(*out, ui.BlockUpdateMsg{
					Height: int(o.Height),
					Hash:   o.Hash,
					Luck:   o.LuckPct,
				})
			}
		case events.NetworkBlock:
			a.netBlks.Add(1)
			if m, ok := a.noteNetworkBlock(o.Hash, o.Time); ok && out != nil {
				*out = append(*out, m)
			}
			a.poke()
		}
	}
}

// cmdMsg defers running a command until the message is delivered, so its
// timers start when it is sent rather than when it is queued.
type cmdMsg struct{ cmd tea.Cmd }

func evTime(ev poolfmt.Event, now func() time.Time) time.Time {
	if ev.HasTime {
		return ev.Time
	}
	return now()
}

func (a *App) appendFeed(rows []ui.FeedRow) {
	a.feed = append(a.feed, rows...)
	if n := len(a.feed); n > maxFeed {
		a.feed = append([]ui.FeedRow(nil), a.feed[n-maxFeed:]...)
	}
}

// Step reads new log lines once and returns the messages they produce.
func (a *App) Step() []tea.Msg {
	var out []tea.Msg
	n := 0
	_ = a.tl.Poll(func(l tail.Line) { n++; a.line(l.Text, a.vOff(l), &out) })
	if n == 0 { // idle poll: release anything held waiting for a continuation
		if rows := feedRows(a.fe.Flush()); len(rows) > 0 {
			a.mu.Lock()
			a.appendFeed(rows)
			a.mu.Unlock()
			out = append(out, ui.FeedRowsMsg{Rows: rows})
		}
		for _, j := range a.join.Flush() {
			a.event(j.Line, j.Offset, &out)
		}
	}
	return out
}

// Run keeps everything current until ctx ends, delivering messages through
// send (normally tea.Program.Send).
func (a *App) Run(ctx context.Context, send func(tea.Msg)) {
	// Run returns only once its helpers have, so a caller that closes the
	// App next never races an enrichment that is still writing.
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() { a.indexLoop(ctx) })
	if a.node != nil {
		wg.Go(func() { a.nodeLoop(ctx, send) })
	}
	if a.zmqEP != "" {
		wg.Go(func() { a.zmqLoop(ctx) })
	}
	poll := time.NewTicker(a.cfg.Poll)
	stats := time.NewTicker(a.cfg.StatsEvery)
	progress := time.NewTicker(time.Second)
	defer poll.Stop()
	defer stats.Stop()
	defer progress.Stop()
	ready := a.caughtUp
	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
			msgs := a.Step()
			Deliver(msgs, send)
			if hasBlock(msgs) {
				_ = a.index().Sync()
				send(ui.SnapshotMsg{Snapshot: a.snapshot(false)})
			}
		case <-stats.C:
			a.refreshFiles()
			send(ui.SnapshotMsg{Snapshot: a.snapshot(false)})
		case <-progress.C:
			if a.catching.Load() {
				send(ui.SnapshotMsg{Snapshot: a.snapshot(false)})
			}
		case <-ready:
			ready = nil
			a.refreshFiles()
			send(ui.SnapshotMsg{Snapshot: a.snapshot(false)})
			a.poke()
		}
	}
}

// Snapshot implements ui.Provider; it includes the feed backlog.
func (a *App) Snapshot() ui.Snapshot { return a.snapshot(true) }

// Close releases the index lock and the log handle. A catch-up still
// running closes its index as soon as it ends.
func (a *App) Close() error {
	var err error
	a.closed.Do(func() {
		if a.tl != nil {
			a.tl.Close()
		}
		a.ixMu.Lock()
		a.isClosed = true
		ix := a.ixp.Load()
		a.ixMu.Unlock()
		err = ix.Close()
	})
	return err
}

func (a *App) poke() {
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func feedRows(rs []feed.Row) []ui.FeedRow {
	if len(rs) == 0 {
		return nil
	}
	out := make([]ui.FeedRow, 0, len(rs))
	for _, r := range rs {
		tag, colour := feedTag(r)
		// The view prints the time itself; drop the copy in the text.
		text := r.Text
		if r.Stamp != "" {
			text = strings.TrimPrefix(text, r.Stamp+" ")
		}
		out = append(out, ui.FeedRow{Time: r.Time, Style: tag, Text: text, Colour: colour})
	}
	return out
}

// feedTag maps a feed style onto a short tag and a theme palette index
// (0 text, 1 accent, 2 warn, 3 bad, 4 gold, 5 dim, 6 blue, 7 violet).
func feedTag(r feed.Row) (string, int) {
	switch r.Style {
	case feed.StyleConnect:
		return "AUTH", 1
	case feed.StyleDrop:
		return "DROP", 2
	case feed.StyleFlap:
		return "FLAP", 2
	case feed.StylePool:
		return "POOL", 0
	case feed.StylePoolAlert:
		return "POOL", 3
	case feed.StyleDim:
		return "", 5
	case feed.StyleBlockBad:
		return "BLOCK", 3
	case feed.StyleBlockGood:
		return "BLOCK", 4
	case feed.StyleNewBlock:
		return "NET", 6
	case feed.StyleNetDiff:
		return "DIFF", 6
	case feed.StyleError:
		return "ERR", 3
	case feed.StyleAddr:
		return "USER", 7
	}
	return "", 0
}

func protoLabel(p string) string {
	switch strings.ToUpper(strings.TrimSpace(p)) {
	case "SV2", "SV2/JD", "JD":
		return "SV2"
	}
	return "SV1"
}

func blockRow(b events.BlockFound) ui.BlockRow {
	r := ui.BlockRow{Height: int(b.Height), Hash: b.Hash, Finder: b.Finder, Proto: protoLabel(b.Proto),
		Time: b.Time, Luck: b.LuckPct, LuckOK: b.LuckPct > 0, Status: ui.BlockPending,
		FinderLuck: b.FinderLuck, FinderLuckOK: b.FinderLuckOK}
	if b.HasReward {
		r.Reward = int64(b.Reward*1e8 + 0.5)
	}
	return r
}

// Deliver sends msgs through send, running deferred commands.
func Deliver(msgs []tea.Msg, send func(tea.Msg)) {
	for _, m := range msgs {
		if c, ok := m.(cmdMsg); ok {
			go func() { send(c.cmd()) }()
			continue
		}
		send(m)
	}
}

func hasBlock(msgs []tea.Msg) bool {
	for _, m := range msgs {
		switch m.(type) {
		case ui.BlockFoundMsg, ui.BlockUpdateMsg:
			return true
		}
	}
	return false
}

// Flavour reports the daemon family detected so far; FlavourUnknown until
// there is decisive evidence.
func (a *App) Flavour() poolfmt.Flavour {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.flav.Flavour()
}

// syncFlavourLocked applies what the evidence implies for address keying:
// a CKPool or bech32-Bitcoin pool keeps Base58 addresses verbatim, since
// converting them to CashAddr would no longer match its users/<address>
// files. a.mu must be held.
func (a *App) syncFlavourLocked() {
	poolfmt.SetLegacyVerbatim(a.btcPool || a.flav.Flavour() == poolfmt.FlavourCKPool)
}

// logsDir is the folder holding the users, pool and sharelog data.
func (c Config) logsDir() string {
	if c.LogsDir != "" {
		return c.LogsDir
	}
	return filepath.Join(c.Root, "logs")
}
