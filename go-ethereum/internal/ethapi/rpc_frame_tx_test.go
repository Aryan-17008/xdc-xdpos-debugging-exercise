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

package ethapi

import (
	"encoding/json"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus/XDPoS/engines/engine_v2"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// frameRPCSignerConfig returns a chain config whose Bogota gate is active from
// block 0, so MakeSigner selects the Bogota signer used by frame txs.
func frameRPCSignerConfig() *params.ChainConfig {
	return &params.ChainConfig{
		ChainID:     big.NewInt(8141),
		LondonBlock: big.NewInt(0),
		BogotaBlock: big.NewInt(0),
	}
}

// buildSignedFrameRPCTestTx builds the canonical EOA-pattern frame tx
// (VERIFY approval frame first, then a SENDER-mode frame), signed with a
// fresh key. keyed=true selects the EIP-8250 keyed nonce domain.
func buildSignedFrameRPCTestTx(t *testing.T, keyed bool) (*types.Transaction, common.Address) {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	sender := crypto.PubkeyToAddress(key.PublicKey)
	chainID := big.NewInt(8141)

	var nonceKeys []*uint256.Int
	if keyed {
		nonceKeys = []*uint256.Int{uint256.NewInt(3)}
	}
	tx := types.NewTx(&types.FrameTx{
		ChainID:   uint256.MustFromBig(chainID),
		NonceKeys: nonceKeys,
		NonceSeq:  7,
		Sender:    sender,
		Frames: []types.Frame{
			{Mode: types.FrameModeVerify, Flags: types.FrameFlagApproveScopeMask, GasLimit: 100000},
			{Mode: types.FrameModeSender, GasLimit: 250000, Value: uint256.NewInt(1)},
		},
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(1000),
		BlobFeeCap: new(uint256.Int),
	})
	signer := types.NewBogotaSigner(chainID)
	signed, err := types.SignFrameTx(tx, signer, key)
	if err != nil {
		t.Fatalf("SignFrameTx: %v", err)
	}
	return signed, sender
}

// TestFrameTxRPCViewCanonicalShape is the Phase 2 shared-vector anchor for
// type 0x06: the eth_getTransactionByHash view must carry frames/nonceSeq/
// signatures/sender explicitly, must NOT carry zeroed v/r/s, and must
// round-trip through types.Transaction.UnmarshalJSON (the original defect:
// the node's own RPC output was rejected by its own parser).
func TestFrameTxRPCViewCanonicalShape(t *testing.T) {
	for _, keyed := range []bool{false, true} {
		tx, sender := buildSignedFrameRPCTestTx(t, keyed)
		blockHash := common.HexToHash("0x1234")
		baseFee := big.NewInt(12_500_000_000)
		view := newRPCTransaction(tx, blockHash, 99, 1700000000, 2, baseFee, frameRPCSignerConfig())

		raw, err := json.Marshal(view)
		if err != nil {
			t.Fatalf("marshal RPC view (keyed=%v): %v", keyed, err)
		}
		var fields map[string]interface{}
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatalf("re-unmarshal view JSON (keyed=%v): %v", keyed, err)
		}

		// v/r/s/yParity must be absent for frame txs.
		for _, k := range []string{"v", "r", "s", "yParity"} {
			if _, ok := fields[k]; ok {
				t.Errorf("keyed=%v: field %q must be omitted from the frame tx view", keyed, k)
			}
		}
		// Canonical fields must be present.
		for _, k := range []string{"chainId", "nonceSeq", "sender", "frames", "signatures", "recentRootReferences", "maxFeePerGas", "maxPriorityFeePerGas"} {
			if _, ok := fields[k]; !ok {
				t.Errorf("keyed=%v: canonical field %q missing from view", keyed, k)
			}
		}
		if _, ok := fields["nonceKeys"]; ok != keyed {
			t.Errorf("keyed=%v: nonceKeys presence = %v, want %v", keyed, ok, keyed)
		}
		if fields["type"] != "0x6" {
			t.Errorf("keyed=%v: type = %v, want 0x6", keyed, fields["type"])
		}

		// The view must feed back into the node's own tx parser.
		var back types.Transaction
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("keyed=%v: RPC view does not round-trip: %v", keyed, err)
		}
		if back.Hash() != tx.Hash() {
			t.Errorf("keyed=%v: round-trip hash mismatch: got %s want %s", keyed, back.Hash(), tx.Hash())
		}
		ftx := back.GetFrameTx()
		if ftx == nil {
			t.Fatalf("keyed=%v: GetFrameTx nil after round-trip", keyed)
		}
		if ftx.Sender != sender {
			t.Errorf("keyed=%v: sender mismatch: got %s want %s", keyed, ftx.Sender, sender)
		}
		if ftx.NonceSeq != 7 {
			t.Errorf("keyed=%v: nonceSeq = %d, want 7", keyed, ftx.NonceSeq)
		}
		if len(ftx.Frames) != 2 || len(ftx.Signatures) != 1 {
			t.Errorf("keyed=%v: frames=%d sigs=%d, want 2/1", keyed, len(ftx.Frames), len(ftx.Signatures))
		}
		if len(ftx.NonceKeys) > 0 != keyed {
			t.Errorf("keyed=%v: nonceKeys round-trip mismatch", keyed)
		}
		if err := ftx.Validate(); err != nil {
			t.Errorf("keyed=%v: round-tripped tx fails Validate: %v", keyed, err)
		}
	}
}

// TestFrameTxRPCViewPending checks the pool-side (unmined) view: no block
// fields, gasPrice falls back to the fee cap, and the same round-trip holds.
func TestFrameTxRPCViewPending(t *testing.T) {
	tx, _ := buildSignedFrameRPCTestTx(t, false)
	view := newRPCTransaction(tx, common.Hash{}, 0, 0, 0, nil, frameRPCSignerConfig())
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, k := range []string{"blockHash", "blockNumber", "transactionIndex"} {
		if v, ok := fields[k]; ok && v != nil {
			t.Errorf("pending view must omit %q, got %v", k, v)
		}
	}
	var back types.Transaction
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("pending view does not round-trip: %v", err)
	}
	if back.Hash() != tx.Hash() {
		t.Errorf("pending round-trip hash mismatch")
	}
}

// TestRPCMarshalHeaderXDCRound pins the Phase 2 observability contract for
// block JSON: v2-format extraData yields the consensus round; undecodable
// (v1-format) extra omits the field rather than erroring.
func TestRPCMarshalHeaderXDCRound(t *testing.T) {
	header := &types.Header{Number: big.NewInt(100), Difficulty: big.NewInt(1)}

	// No versioned extraData — round must be omitted, not zero-padded.
	m := RPCMarshalHeaderXDC(header)
	if _, ok := m["round"]; ok {
		t.Errorf("round must be omitted for non-v2 extraData")
	}

	extra, err := (&types.ExtraFields_v2{
		Round: 42,
		QuorumCert: &types.QuorumCert{
			ProposedBlockInfo: &types.BlockInfo{Hash: common.HexToHash("0x99"), Round: 41, Number: big.NewInt(99)},
			Signatures:        []types.Signature{{}},
			GapNumber:         0,
		},
	}).EncodeToBytes()
	if err != nil {
		t.Fatalf("EncodeToBytes: %v", err)
	}
	header.Extra = extra
	var decoded types.ExtraFields_v2
	if err := engine_v2.DecodeExtraFields(extra, &decoded); err != nil {
		t.Fatalf("DecodeExtraFields round-trip: %v (extra=%x)", err, extra)
	}
	m = RPCMarshalHeaderXDC(header)
	if m["round"] != hexutil.Uint64(42) {
		t.Errorf("round = %v, want 0x2a", m["round"])
	}
}
