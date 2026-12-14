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

package poolfmt

import "testing"

func TestFlavourDetector(t *testing.T) {
	var d FlavourDetector
	if d.Flavour() != FlavourUnknown {
		t.Fatal("zero value must be unknown")
	}
	d.ObserveEvent(ParseBody("Authorised client 1 192.0.2.1 worker a.b as user a"))
	if d.Flavour() != FlavourCKPool {
		t.Fatalf("authorised without diff: %v", d.Flavour())
	}
	d.ObserveEvent(ParseBody("Client 1 set difficulty to 500 via password parameter"))
	if d.Flavour() != FlavourCashStratum {
		t.Fatalf("CashStratum-only line must win: %v", d.Flavour())
	}
	d.ObserveEvent(ParseBody("Authorised client 2 192.0.2.1 worker a.b as user a"))
	if d.Flavour() != FlavourCashStratum {
		t.Fatal("CashStratum evidence is final")
	}
}

func TestFlavourDetectorSources(t *testing.T) {
	cases := []struct {
		name string
		feed func(*FlavourDetector)
		want Flavour
	}{
		{"log name ckpool", func(d *FlavourDetector) { d.ObserveLogName("/x/logs/ckpool.log") }, FlavourCKPool},
		{"log name cashstratum", func(d *FlavourDetector) { d.ObserveLogName("cashstratum.log") }, FlavourCashStratum},
		{"custom name", func(d *FlavourDetector) { d.ObserveLogName("pool7.log") }, FlavourUnknown},
		{"startup line", func(d *FlavourDetector) { d.ObserveEvent(ParseBody("ckpool stratifier starting")) }, FlavourCKPool},
		{"zmq no endpoint", func(d *FlavourDetector) {
			d.ObserveEvent(ParseBody("ZMQ block hash " + string(make([]byte, 0)) + "0000000000000000000000000000000000000000000000000000000000000001"))
		}, FlavourCKPool},
		{"pool luck", func(d *FlavourDetector) { d.ObservePool(PoolStatus{Luck: 12}) }, FlavourCashStratum},
		{"user reject", func(d *FlavourDetector) { d.ObserveUser(UserStats{Reject: RejectStats{Present: true}}) }, FlavourCashStratum},
		{"worker connects", func(d *FlavourDetector) { d.ObserveWorker(WorkerStats{Connects: some(int64(1))}) }, FlavourCashStratum},
		{"plain user", func(d *FlavourDetector) { d.ObserveUser(UserStats{Shares: 5}) }, FlavourUnknown},
		{"ckpool name overridden", func(d *FlavourDetector) {
			d.ObserveLogName("ckpool.log")
			d.ObservePool(PoolStatus{Luck: 1})
		}, FlavourCashStratum},
	}
	for _, c := range cases {
		var d FlavourDetector
		c.feed(&d)
		if d.Flavour() != c.want {
			t.Errorf("%s: %v, want %v", c.name, d.Flavour(), c.want)
		}
	}
}

func TestCanonicalAddressLegacyVerbatim(t *testing.T) {
	const legacy = "1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu"
	if got := CanonicalAddress(legacy); got == legacy {
		t.Fatalf("default must convert to CashAddr, got %q", got)
	}
	SetLegacyVerbatim(true)
	defer SetLegacyVerbatim(false)
	if got := CanonicalAddress(legacy); got != legacy {
		t.Errorf("verbatim mode: %q", got)
	}
	if got := CanonicalAddress("bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4"); got != "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4" {
		t.Errorf("bech32: %q", got)
	}
}

func TestIsBitcoinAddress(t *testing.T) {
	for s, want := range map[string]bool{
		"bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4":             true,
		"BC1QW508D6QEJXTDG4Y5R3ZARVARY0C5XW7KV8F3T4":             true,
		"1BpEi6DfDAUFd7GtittLSdBeYJvcoaVggu":                     false,
		"bitcoincash:qpm2qsznhks23z7629mms6s4cwef74vcwvy22gdx6a": false,
		"": false,
	} {
		if IsBitcoinAddress(s) != want {
			t.Errorf("IsBitcoinAddress(%q) != %v", s, want)
		}
	}
}
