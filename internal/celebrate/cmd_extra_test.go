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

package celebrate

import (
	"reflect"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/cashstratum/cashtop/v2/internal/termcap"
)

// TestCmdRunsDelayedSteps executes every command in the sequence, including
// the ticks that carry a delay, and checks each yields a raw write.
func TestCmdRunsDelayedSteps(t *testing.T) {
	c := termcap.Caps{Notify: termcap.NotifyBell}
	cmd := Cmd(c, blk)
	if cmd == nil {
		t.Fatal("Cmd = nil")
	}
	seq := reflect.ValueOf(cmd())
	if seq.Kind() != reflect.Slice || seq.Len() != len(Plan(c, blk)) {
		t.Fatalf("sequence = %v", seq)
	}
	msgs := make([]tea.Msg, seq.Len())
	var wg sync.WaitGroup
	for i := 0; i < seq.Len(); i++ {
		sub, ok := seq.Index(i).Interface().(tea.Cmd)
		if !ok {
			t.Fatalf("element %d is not a Cmd", i)
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			msgs[i] = sub()
		}(i)
	}
	wg.Wait()
	for i, m := range msgs {
		if m == nil {
			t.Errorf("step %d produced no message", i)
		}
	}
}
