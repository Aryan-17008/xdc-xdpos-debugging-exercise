// Copyright 2026 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <http://www.gnu.org/licenses/>.

package core

import (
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

func newRecentRootTestEnv(t *testing.T) (*vm.EVM, *state.StateDB, *params.ChainConfig, common.Address) {
	t.Helper()
	config := *params.MergedTestChainConfig
	zero := uint64(0)
	config.AmsterdamTime = &zero
	config.BogotaTime = &zero
	statedb, _ := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())

	random := common.Hash{0x01}
	blockCtx := vm.BlockContext{
		CanTransfer: CanTransfer,
		Transfer:    Transfer,
		GetHash:     func(n uint64) common.Hash { return common.Hash{} },
		Coinbase:    common.HexToAddress("0xc014"),
		BlockNumber: big.NewInt(1),
		Time:        0,
		Difficulty:  big.NewInt(0),
		BaseFee:     big.NewInt(params.InitialBaseFee),
		BlobBaseFee: big.NewInt(1),
		Random:      &random,
		GasLimit:    30_000_000,
		SlotNum:     2,
	}
	evm := vm.NewEVM(blockCtx, statedb, &config, vm.Config{})

	sender := common.HexToAddress("0x1111")
	statedb.CreateAccount(sender)
	statedb.SetCode(sender, approveBothCode, tracing.CodeChangeUnspecified)
	statedb.SetBalance(sender, uint256.NewInt(1e18), tracing.BalanceChangeUnspecified)
	return evm, statedb, &config, sender
}

func recentRootTestTuple(slot uint64, root common.Hash) []byte {
	data := make([]byte, params.RecentRootTupleBytes)
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	copy(data[:32], sourceID.Bytes())
	data[32+7] = byte(slot)
	copy(data[40:72], root.Bytes())
	return data
}

func recentRootTestTx(config *params.ChainConfig, sender common.Address, data []byte) *types.Transaction {
	verifier := params.RecentRootAddress
	target := common.HexToAddress("0x2222")
	return types.NewTx(&types.FrameTx{
		ChainID:   uint256.MustFromBig(config.ChainID),
		NonceKeys: nil,
		NonceSeq:  0,
		Sender:    sender,
		Frames: []types.Frame{
			{Mode: types.FrameModeVerify, Target: &verifier, GasLimit: 300000, Data: data},
			{Mode: types.FrameModeVerify, Flags: 3, GasLimit: 50000},
			{Mode: types.FrameModeSender, Target: &target, GasLimit: 50000},
		},
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(uint64(params.InitialBaseFee)),
		BlobFeeCap: new(uint256.Int),
	})
}

func TestFrameTxRecentRootVerifierAcceptsReferenceVector(t *testing.T) {
	evm, statedb, config, sender := newRecentRootTestEnv(t)
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	entryHash := common.HexToHash("0x0a0d1254c851be5a133b4c9a9e300f5602fc0f43dbe65aa6a66930d4ca0a51b8")

	statedb.CreateAccount(params.RecentRootAddress)
	statedb.SetCode(params.RecentRootAddress, params.RecentRootCode, tracing.CodeChangeUnspecified)
	statedb.SetState(params.RecentRootAddress, types.RecentRootStorageKey(sourceID, 1), entryHash)
	target := common.HexToAddress("0x2222")
	statedb.CreateAccount(target)
	statedb.SetCode(target, returnCode, tracing.CodeChangeUnspecified)

	tx := recentRootTestTx(config, sender, recentRootTestTuple(1, root))
	receipt := applyFrameTxAndReceipt(t, evm, statedb, config, tx)
	if receipt.Status != types.ReceiptStatusSuccessful {
		t.Fatalf("recent root verification failed: status %d", receipt.Status)
	}
	if len(receipt.FrameReceipts) != 3 {
		t.Fatalf("unexpected frame receipts: %+v", receipt.FrameReceipts)
	}
	for i, frameReceipt := range receipt.FrameReceipts {
		if frameReceipt.Status != types.FrameReceiptStatusSuccessful {
			t.Fatalf("frame %d status %d", i, frameReceipt.Status)
		}
	}
}

func TestFrameTxRecentRootVerifierRejectsWrongRoot(t *testing.T) {
	evm, statedb, config, sender := newRecentRootTestEnv(t)
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	entryHash := common.HexToHash("0x0a0d1254c851be5a133b4c9a9e300f5602fc0f43dbe65aa6a66930d4ca0a51b8")
	statedb.CreateAccount(params.RecentRootAddress)
	statedb.SetCode(params.RecentRootAddress, params.RecentRootCode, tracing.CodeChangeUnspecified)
	statedb.SetState(params.RecentRootAddress, types.RecentRootStorageKey(sourceID, 1), entryHash)

	wrongRoot := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000003")
	tx := recentRootTestTx(config, sender, recentRootTestTuple(1, wrongRoot))
	msg := makeFrameMsg(tx.GetFrameTx(), config, big.NewInt(params.InitialBaseFee))
	if _, err := applyFrameTx(evm, config, msg); err == nil {
		t.Fatal("wrong root accepted")
	}
}

func TestFrameTxRecentRootVerifierRequiresCanonicalCode(t *testing.T) {
	evm, statedb, config, sender := newRecentRootTestEnv(t)
	statedb.CreateAccount(params.RecentRootAddress)
	statedb.SetCode(params.RecentRootAddress, returnCode, tracing.CodeChangeUnspecified)

	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	tx := recentRootTestTx(config, sender, recentRootTestTuple(1, root))
	msg := makeFrameMsg(tx.GetFrameTx(), config, big.NewInt(params.InitialBaseFee))
	if _, err := applyFrameTx(evm, config, msg); err == nil {
		t.Fatal("non-canonical recent root code accepted")
	}
}

func TestFrameTxRecentRootVerifierRejectsCurrentSlot(t *testing.T) {
	evm, statedb, config, sender := newRecentRootTestEnv(t)
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	entryHash := types.RecentRootEntryHash(sourceID, 2, root)

	statedb.CreateAccount(params.RecentRootAddress)
	statedb.SetCode(params.RecentRootAddress, params.RecentRootCode, tracing.CodeChangeUnspecified)
	statedb.SetState(params.RecentRootAddress, types.RecentRootStorageKey(sourceID, 2), entryHash)

	tx := recentRootTestTx(config, sender, recentRootTestTuple(2, root))
	msg := makeFrameMsg(tx.GetFrameTx(), config, big.NewInt(params.InitialBaseFee))
	if _, err := applyFrameTx(evm, config, msg); err == nil {
		t.Fatal("current-slot reference accepted")
	}
}
