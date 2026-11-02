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

package core

import (
	"math"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func keyedNonceFrameTx(config *params.ChainConfig, sender common.Address, keys []*uint256.Int, seq uint64) *types.FrameTx {
	return &types.FrameTx{
		ChainID:   uint256.NewInt(config.ChainID.Uint64()),
		NonceKeys: keys,
		NonceSeq:  seq,
		Sender:    sender,
		Frames: []types.Frame{
			{Mode: types.FrameModeVerify, Flags: 3, Target: nil, GasLimit: 500000, Data: []byte{0x01}},
		},
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(uint64(params.InitialBaseFee)),
		BlobFeeCap: new(uint256.Int),
	}
}

func applyKeyedNonceTx(t *testing.T, evm *vm.EVM, statedb *state.StateDB, config *params.ChainConfig, ftx *types.FrameTx) (*ExecutionResult, error) {
	t.Helper()
	return applyFrameTx(evm, config, makeFrameMsg(ftx, config, big.NewInt(params.InitialBaseFee)))
}

func newKeyedNonceEnv(t *testing.T) (*vm.EVM, *state.StateDB, *params.ChainConfig, common.Address) {
	t.Helper()
	evm, statedb, config := newFrameTestEnv()
	sender := common.HexToAddress("0x1111")
	statedb.CreateAccount(sender)
	statedb.SetCode(sender, approveBothCode, tracing.CodeChangeUnspecified)
	statedb.SetBalance(sender, uint256.NewInt(1e18), tracing.BalanceChangeUnspecified)
	return evm, statedb, config, sender
}

func nonceSlotValue(statedb *state.StateDB, sender common.Address, key uint64) uint64 {
	stored := statedb.GetState(params.NonceManagerAddress, types.NonceManagerSlot(sender, uint256.NewInt(key)))
	return stored.Big().Uint64()
}

func TestFrameTxKeyedNonceConsumesAndRejectsReplay(t *testing.T) {
	evm, statedb, config, sender := newKeyedNonceEnv(t)

	ftx := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 0)
	result, err := applyKeyedNonceTx(t, evm, statedb, config, ftx)
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if result.Failed() {
		t.Fatalf("execution failed: %v", result.Err)
	}
	if got := nonceSlotValue(statedb, sender, 7); got != 1 {
		t.Fatalf("keyed nonce: got %d, want 1", got)
	}
	if got := statedb.GetNonce(sender); got != 0 {
		t.Fatalf("legacy nonce changed: got %d, want 0", got)
	}
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, ftx); err == nil {
		t.Fatal("expected replay to be rejected")
	}
}

func TestFrameTxKeyedNonceMultipleDomains(t *testing.T) {
	evm, statedb, config, sender := newKeyedNonceEnv(t)

	ftx := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(3), uint256.NewInt(9)}, 0)
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, ftx); err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if got := nonceSlotValue(statedb, sender, 3); got != 1 {
		t.Fatalf("key 3: got %d, want 1", got)
	}
	if got := nonceSlotValue(statedb, sender, 9); got != 1 {
		t.Fatalf("key 9: got %d, want 1", got)
	}
	// Reusing an already consumed key at the same sequence must fail.
	reuse := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(3), uint256.NewInt(10)}, 0)
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, reuse); err == nil {
		t.Fatal("expected reused key to be rejected")
	}
	// A fresh disjoint key at the same sequence succeeds.
	next := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(10)}, 0)
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, next); err != nil {
		t.Fatalf("fresh key rejected: %v", err)
	}
}

func TestFrameTxKeyedNonceSingleUse(t *testing.T) {
	evm, statedb, config, sender := newKeyedNonceEnv(t)

	ftx := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(11)}, math.MaxUint64)
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, ftx); err != nil {
		t.Fatalf("single-use execute failed: %v", err)
	}
	if got := nonceSlotValue(statedb, sender, 11); got != math.MaxUint64 {
		t.Fatalf("single-use nonce: got %d, want %d", got, uint64(math.MaxUint64))
	}
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, ftx); err == nil {
		t.Fatal("expected single-use replay to be rejected")
	}
}

func TestFrameTxEmptyNonceKeysUseLegacyNonce(t *testing.T) {
	evm, statedb, config, sender := newKeyedNonceEnv(t)

	ftx := keyedNonceFrameTx(config, sender, nil, 0)
	result, err := applyKeyedNonceTx(t, evm, statedb, config, ftx)
	if err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if result.Failed() {
		t.Fatalf("execution failed: %v", result.Err)
	}
	if got := statedb.GetNonce(sender); got != 1 {
		t.Fatalf("legacy nonce: got %d, want 1", got)
	}
}

func TestFrameTxTxParamKeyedNonceSelectors(t *testing.T) {
	evm, statedb, config, sender := newKeyedNonceEnv(t)

	// TXPARAM(0x10=nonce_key_0) -> SSTORE(0)
	// TXPARAM(0x0e=nonce_key_count) -> SSTORE(1)
	// TXPARAM(0x0c=recent_root_ref_count) -> SSTORE(2)
	code := []byte{
		0x60, 0x10, 0xb0, 0x60, 0x00, 0x55,
		0x60, 0x0e, 0xb0, 0x60, 0x01, 0x55,
		0x60, 0x0c, 0xb0, 0x60, 0x02, 0x55,
		0x60, 0x00, 0x60, 0x00, 0xf3,
	}
	target := common.HexToAddress("0x2222")
	statedb.CreateAccount(target)
	statedb.SetCode(target, code, tracing.CodeChangeUnspecified)

	ftx := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(42)}, 0)
	ftx.Frames = append(ftx.Frames, types.Frame{Mode: types.FrameModeSender, Target: &target, GasLimit: 100000})
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, ftx); err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if got := statedb.GetState(target, common.Hash{}); got != common.BigToHash(big.NewInt(42)) {
		t.Fatalf("nonce_key_0: got %v", got)
	}
	if got := statedb.GetState(target, common.BigToHash(big.NewInt(1))).Big().Uint64(); got != 1 {
		t.Fatalf("nonce_key_count: got %d, want 1", got)
	}
	if got := statedb.GetState(target, common.BigToHash(big.NewInt(2))).Big().Uint64(); got != 0 {
		t.Fatalf("recent_root_ref_count: got %d, want 0", got)
	}
}

func TestFrameTxNonceKeyZeroIsKeyed(t *testing.T) {
	evm, statedb, config, sender := newKeyedNonceEnv(t)

	ftx := keyedNonceFrameTx(config, sender, []*uint256.Int{uint256.NewInt(0)}, 0)
	if _, err := applyKeyedNonceTx(t, evm, statedb, config, ftx); err != nil {
		t.Fatalf("execute failed: %v", err)
	}
	if got := nonceSlotValue(statedb, sender, 0); got != 1 {
		t.Fatalf("key 0 nonce: got %d, want 1", got)
	}
	if got := statedb.GetNonce(sender); got != 0 {
		t.Fatalf("legacy nonce changed: got %d, want 0", got)
	}
}
