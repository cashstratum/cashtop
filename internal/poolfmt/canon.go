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

import (
	"strings"
	"sync/atomic"

	"github.com/cashstratum/cashtop/v2/internal/cashaddr"
)

// legacyVerbatim keeps Base58 addresses as written instead of re-encoding them
// as CashAddr. A Bitcoin (non-BCH) pool sets it, since there a "1..." address
// is a Bitcoin address and must match the users/<address> file name as is.
var legacyVerbatim atomic.Bool

// SetLegacyVerbatim chooses whether CanonicalAddress leaves Base58 (1.../3...)
// addresses unconverted. The default, false, converts them to CashAddr.
func SetLegacyVerbatim(on bool) { legacyVerbatim.Store(on) }

// IsBitcoinAddress reports whether s is certainly not a Bitcoin Cash address:
// a bech32 SegWit/Taproot address, which has no CashAddr counterpart.
func IsBitcoinAddress(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, "bc1") || strings.HasPrefix(s, "tb1") || strings.HasPrefix(s, "bcrt1")
}

// CanonicalAddress is the single spelling used to key per-address data: the
// bare, lower-case CashAddr payload, with any network prefix dropped and a
// legacy Base58 address converted. Two spellings of one address (prefixed or
// not, upper or lower case, legacy or CashAddr) map to the same string.
//
// A string that is not a decodable address comes back as NormalizeAddress
// returns it, so plain usernames keep their own identity.
func CanonicalAddress(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, cand := range []string{s, strings.ToLower(s)} {
		if _, _, _, err := cashaddr.Decode(cand); err == nil {
			return bareBody(strings.ToLower(cand))
		}
	}
	if legacyVerbatim.Load() {
		return NormalizeAddress(s)
	}
	if prefix, typ, hash, err := cashaddr.DecodeLegacy(NormalizeAddress(s)); err == nil {
		if enc, err := cashaddr.Encode(prefix, typ, hash); err == nil {
			return bareBody(enc)
		}
	}
	return NormalizeAddress(s)
}

func bareBody(addr string) string {
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		return addr[i+1:]
	}
	return addr
}
