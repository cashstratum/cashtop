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

package cashaddr

import (
	"bytes"
	"crypto/sha256"
	"math/big"
	"testing"
)

// base58Check builds a legacy address from a version byte and a 20-byte hash.
func base58Check(version byte, hash []byte) string {
	raw := append([]byte{version}, hash...)
	first := sha256.Sum256(raw)
	second := sha256.Sum256(first[:])
	raw = append(raw, second[:4]...)
	n := new(big.Int).SetBytes(raw)
	radix := big.NewInt(58)
	mod := new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, radix, mod)
		out = append([]byte{base58Alphabet[mod.Int64()]}, out...)
	}
	for _, b := range raw {
		if b != 0 {
			break
		}
		out = append([]byte{'1'}, out...)
	}
	return string(out)
}

func TestDecodeLegacyVersionBytes(t *testing.T) {
	hash := bytes.Repeat([]byte{0x42}, 20)
	cases := []struct {
		version byte
		prefix  string
		typ     byte
		wantErr bool
	}{
		{0x00, DefaultPrefix, TypeP2PKH, false},
		{0x05, DefaultPrefix, TypeP2SH, false},
		{0x6f, TestnetPrefix, TypeP2PKH, false},
		{0xc4, TestnetPrefix, TypeP2SH, false},
		{0x80, "", 0, true},
	}
	for _, c := range cases {
		p, typ, h, err := DecodeLegacy(base58Check(c.version, hash))
		if c.wantErr {
			if err == nil {
				t.Errorf("version %#x: want error", c.version)
			}
			continue
		}
		if err != nil || p != c.prefix || typ != c.typ || !bytes.Equal(h, hash) {
			t.Errorf("version %#x: got %q %d %x %v", c.version, p, typ, h, err)
		}
	}
}
