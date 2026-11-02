// Copyright 2026 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package types

import (
	"bytes"
	"math"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/holiman/uint256"
)

func nonceKeys(keys ...uint64) []*uint256.Int {
	out := make([]*uint256.Int, len(keys))
	for i, key := range keys {
		out[i] = uint256.NewInt(key)
	}
	return out
}

func TestValidateNonceKeys(t *testing.T) {
	tests := []struct {
		name string
		keys []*uint256.Int
		ok   bool
	}{
		{"empty legacy", nil, true},
		{"singleton zero keyed", nonceKeys(0), true},
		{"singleton keyed", nonceKeys(7), true},
		{"multiple keyed", nonceKeys(1, 2, 0xff), true},
		{"max keys", nonceKeys(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16), true},
		{"too many", nonceKeys(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17), false},
		{"duplicate", nonceKeys(4, 4), false},
		{"descending", nonceKeys(9, 3), false},
		{"nil key", []*uint256.Int{nil}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateNonceKeys(tt.keys)
			if tt.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.ok && err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func validFrameTxForNonce(keys []*uint256.Int, seq uint64) *FrameTx {
	return &FrameTx{
		ChainID:    uint256.NewInt(1),
		NonceKeys:  keys,
		NonceSeq:   seq,
		Sender:     common.HexToAddress("0x1111"),
		Frames:     []Frame{{Mode: FrameModeVerify, GasLimit: 100000}},
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(1),
		BlobFeeCap: new(uint256.Int),
	}
}

func TestFrameTxSingleUseNonceValidation(t *testing.T) {
	if err := validFrameTxForNonce(nil, math.MaxUint64).Validate(); err == nil {
		t.Fatal("empty key set accepted single-use sequence")
	}
	if err := validFrameTxForNonce(nonceKeys(0), math.MaxUint64).Validate(); err != nil {
		t.Fatalf("key 0 single-use sequence rejected: %v", err)
	}
	if err := validFrameTxForNonce(nonceKeys(5), math.MaxUint64).Validate(); err != nil {
		t.Fatalf("keyed single-use sequence rejected: %v", err)
	}
}

func TestFrameTxKeyedNonceGas(t *testing.T) {
	legacy := validFrameTxForNonce(nil, 3)
	keyed := validFrameTxForNonce(nonceKeys(9), 3)
	singleUse := validFrameTxForNonce(nonceKeys(9), math.MaxUint64)

	legacyGas, err := legacy.IntrinsicGas()
	if err != nil {
		t.Fatal(err)
	}
	keyedGas, err := keyed.IntrinsicGas()
	if err != nil {
		t.Fatal(err)
	}
	singleUseGas, err := singleUse.IntrinsicGas()
	if err != nil {
		t.Fatal(err)
	}
	if keyedGas <= legacyGas {
		t.Fatalf("keyed gas %d not above legacy gas %d", keyedGas, legacyGas)
	}
	if singleUseGas >= keyedGas {
		t.Fatalf("single-use gas %d not below sequenced gas %d", singleUseGas, keyedGas)
	}
}

func TestNonceManagerSlotDisjoint(t *testing.T) {
	senderA := common.HexToAddress("0x1111")
	senderB := common.HexToAddress("0x2222")

	slots := map[string]string{
		NonceManagerSlot(senderA, uint256.NewInt(1)).Hex(): "a/1",
		NonceManagerSlot(senderA, uint256.NewInt(2)).Hex(): "a/2",
		NonceManagerSlot(senderB, uint256.NewInt(1)).Hex(): "b/1",
	}
	if len(slots) != 3 {
		t.Fatalf("nonce manager slots collide: %v", slots)
	}
	if got, want := ComputeNonceKeysHash(nonceKeys(1, 2)), ComputeNonceKeysHash(nonceKeys(1, 2)); got != want {
		t.Fatalf("nonce keys hash not deterministic: %v != %v", got, want)
	}
	if ComputeNonceKeysHash(nonceKeys(1, 2)) == ComputeNonceKeysHash(nonceKeys(2, 1)) {
		t.Fatal("nonce keys hash does not commit to order")
	}
}

func TestFrameTxEmptyNonceKeysJSONRoundTrip(t *testing.T) {
	tx := NewTx(validFrameTxForNonce(nil, 0))
	blob, err := tx.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(blob, []byte(`"nonceKeys":[`)) {
		t.Fatalf("empty nonce key set encoded with elements: %s", blob)
	}
	var decoded Transaction
	if err := decoded.UnmarshalJSON(blob); err != nil {
		t.Fatal(err)
	}
	ftx := decoded.GetFrameTx()
	if ftx == nil {
		t.Fatal("decoded transaction is not a frame tx")
	}
	if !ftx.UsesLegacyNonce() {
		t.Fatalf("decoded nonce keys not legacy: %v", ftx.NonceKeys)
	}
}
