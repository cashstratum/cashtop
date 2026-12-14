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

package zmqsub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-zeromq/zmq4"
)

// fakeSock stubs the four Socket methods runOnce uses; every other method
// would panic on the nil embedded interface, which the code under test never
// calls.
type fakeSock struct {
	zmq4.Socket
	optErr  error
	dialErr error
	recv    func() (zmq4.Msg, error)
	closed  *int
}

func (f *fakeSock) SetOption(name string, value interface{}) error { return f.optErr }
func (f *fakeSock) Dial(ep string) error                           { return f.dialErr }
func (f *fakeSock) Recv() (zmq4.Msg, error)                        { return f.recv() }
func (f *fakeSock) Close() error {
	if f.closed != nil {
		*f.closed++
	}
	return nil
}

type logSink struct {
	mu    sync.Mutex
	lines []string
}

func (l *logSink) logf(format string, args ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
	l.mu.Unlock()
}

func (l *logSink) joined() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func TestRunOnce_SetOptionError(t *testing.T) {
	boom := errors.New("opt")
	s := New("tcp://x", nil)
	closed := 0
	s.newSub = func(context.Context) zmq4.Socket { return &fakeSock{optErr: boom, closed: &closed} }
	connected, err := s.runOnce(context.Background())
	if connected || !errors.Is(err, boom) || closed != 1 {
		t.Fatalf("runOnce = (%v, %v, closed=%d)", connected, err, closed)
	}
}

func TestRunOnce_DialError(t *testing.T) {
	boom := errors.New("dial")
	s := New("tcp://x", nil)
	s.newSub = func(context.Context) zmq4.Socket { return &fakeSock{dialErr: boom} }
	connected, err := s.runOnce(context.Background())
	if connected || !errors.Is(err, boom) || s.Connected() {
		t.Fatalf("runOnce = (%v, %v), Connected=%v", connected, err, s.Connected())
	}
}

func TestRunOnce_DeliversHashesAndSkipsMalformed(t *testing.T) {
	hash := bytes.Repeat([]byte{0xab}, 32)
	msgs := []zmq4.Msg{
		{Frames: [][]byte{[]byte("hashblock"), []byte{1, 2}}}, // no 32-byte frame
		{Frames: [][]byte{[]byte("hashblock"), hash, {1, 0, 0, 0}}},
	}
	recvErr := errors.New("recv failed")
	i := 0
	var got []string
	sink := &logSink{}
	s := New("tcp://x", func(h string) { got = append(got, h) })
	s.Logf = sink.logf
	var sawConnected bool
	s.newSub = func(context.Context) zmq4.Socket {
		return &fakeSock{recv: func() (zmq4.Msg, error) {
			sawConnected = s.Connected()
			if i < len(msgs) {
				i++
				return msgs[i-1], nil
			}
			return zmq4.Msg{}, recvErr
		}}
	}
	connected, err := s.runOnce(context.Background())
	if !connected || !errors.Is(err, recvErr) || !sawConnected {
		t.Fatalf("runOnce = (%v, %v), sawConnected=%v", connected, err, sawConnected)
	}
	if len(got) != 1 || got[0] != strings.Repeat("ab", 32) {
		t.Fatalf("hashes = %v", got)
	}
	if !strings.Contains(sink.joined(), "no 32-byte frame (got 2 frames)") {
		t.Fatalf("log = %q", sink.joined())
	}
}

func TestRunOnce_NilCallbackAndCancelledContext(t *testing.T) {
	hash := bytes.Repeat([]byte{0x01}, 32)
	ctx, cancel := context.WithCancel(context.Background())
	s := New("tcp://x", nil)
	s.newSub = func(context.Context) zmq4.Socket {
		return &fakeSock{recv: func() (zmq4.Msg, error) {
			cancel() // the loop's next ctx check ends it cleanly
			return zmq4.Msg{Frames: [][]byte{hash}}, nil
		}}
	}
	connected, err := s.runOnce(ctx)
	if !connected || err != nil {
		t.Fatalf("runOnce = (%v, %v), want (true, nil)", connected, err)
	}
}

func TestRunOnce_AlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := New("tcp://x", nil)
	s.newSub = func(context.Context) zmq4.Socket { return &fakeSock{} }
	if connected, err := s.runOnce(ctx); !connected || err != nil {
		t.Fatalf("runOnce = (%v, %v)", connected, err)
	}
}

func shrinkBackoff(t *testing.T, initial, max time.Duration) {
	t.Helper()
	oi, om := zmqInitialBackoff, zmqMaxBackoff
	zmqInitialBackoff, zmqMaxBackoff = initial, max
	t.Cleanup(func() { zmqInitialBackoff, zmqMaxBackoff = oi, om })
}

func TestRun_ReturnsImmediatelyWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := New("tcp://x", nil)
	s.newSub = func(context.Context) zmq4.Socket {
		t.Error("newSub called after cancel")
		return &fakeSock{}
	}
	s.Run(ctx)
}

func TestRun_CancelDuringBackoff(t *testing.T) {
	shrinkBackoff(t, time.Hour, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	sink := &logSink{}
	s := New("tcp://x", nil)
	s.Logf = func(f string, a ...any) { sink.logf(f, a...); cancel() }
	s.newSub = func(context.Context) zmq4.Socket { return &fakeSock{dialErr: errors.New("refused")} }
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not stop on cancel during backoff")
	}
	if !strings.Contains(sink.joined(), "refused") {
		t.Fatalf("log = %q", sink.joined())
	}
}

// Failed dials grow the wait up to the cap; a connection that did succeed
// resets it. The loop is observed through the number of attempts made.
func TestRun_ReconnectsWithCappedBackoffAndReset(t *testing.T) {
	shrinkBackoff(t, time.Millisecond, 3*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	s := New("tcp://x", nil)
	s.Logf = func(string, ...any) {}
	s.newSub = func(context.Context) zmq4.Socket {
		attempts++
		switch {
		case attempts <= 4: // 2ms, 3ms (capped), 3ms, 3ms
			return &fakeSock{dialErr: errors.New("down")}
		case attempts == 5: // connects, then recv fails: backoff resets
			return &fakeSock{recv: func() (zmq4.Msg, error) { return zmq4.Msg{}, errors.New("eof") }}
		default:
			cancel()
			return &fakeSock{dialErr: errors.New("down")}
		}
	}
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not finish")
	}
	if attempts != 6 || s.Connected() {
		t.Fatalf("attempts = %d, Connected = %v", attempts, s.Connected())
	}
}

func TestLogf_DefaultsToStdLogger(t *testing.T) {
	// With Logf nil the call must not panic; output goes to the std logger.
	New("tcp://x", nil).logf("zmq test %d", 1)
}

func freeTCPAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("loopback unavailable: %v", err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

// An in-process PUB socket feeds a real Subscriber end to end.
func TestSubscriber_ReceivesFromRealPublisher(t *testing.T) {
	addr := freeTCPAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pub := zmq4.NewPub(ctx)
	defer pub.Close()
	if err := pub.Listen("tcp://" + addr); err != nil {
		t.Skipf("listen: %v", err)
	}

	got := make(chan string, 8)
	s := New("tcp://"+addr, func(h string) { got <- h })
	s.Logf = func(string, ...any) {}
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()

	hash := bytes.Repeat([]byte{0x5a}, 32)
	want := strings.Repeat("5a", 32)
	deadline := time.After(10 * time.Second)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
loop:
	for {
		select {
		case h := <-got:
			if h != want {
				t.Fatalf("hash = %s, want %s", h, want)
			}
			break loop
		case <-tick.C:
			// Publish repeatedly: a PUB drops messages sent before the
			// subscription has propagated.
			_ = pub.Send(zmq4.NewMsgFrom([]byte("hashblock"), hash, []byte{1, 0, 0, 0}))
		case <-deadline:
			t.Fatal("no hash received from publisher")
		}
	}
	if !s.Connected() {
		t.Error("Connected() = false while receiving")
	}
	cancel()
	pub.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}
