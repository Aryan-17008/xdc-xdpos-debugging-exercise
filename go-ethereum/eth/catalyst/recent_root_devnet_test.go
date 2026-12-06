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

package catalyst

import (
	"context"
	"crypto/ecdsa"
	"encoding/binary"
	"fmt"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/beacon/engine"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func TestEIP8272RecentRootDevnetE2E(t *testing.T) {
	zero := uint64(0)
	genesis := core.DeveloperGenesisBlock(30_000_000, &testAddr)
	genesis.Config.AmsterdamTime = &zero
	genesis.Config.BogotaTime = &zero
	genesis.Alloc[params.RecentRootAddress] = types.Account{Nonce: 1, Code: params.RecentRootCode}

	n, ethservice := startEthService(t, genesis, []*types.Block{})
	defer n.Close()

	api := &testingAPI{eth: ethservice}
	ctx := context.Background()
	salt := common.Hash{}
	root := common.HexToHash("0x02")
	sourceID := crypto.Keccak256Hash(testAddr.Bytes(), salt.Bytes())
	sink := common.HexToAddress("0x000000000000000000000000000000000000beef")

	writeData := append(append([]byte{}, salt.Bytes()...), root.Bytes()...)
	writeTx := types.MustSignNewTx(testKey, types.NewBogotaSigner(genesis.Config.ChainID), &types.LegacyTx{
		Nonce: 0, To: &params.RecentRootAddress, Gas: 300_000,
		GasPrice: big.NewInt(10_000_000_000), Data: writeData,
	})

	writeSlot := uint64(1)
	writeAttrs := engine.PayloadAttributes{
		Timestamp:             ethservice.BlockChain().CurrentBlock().Time + 1,
		Random:                crypto.Keccak256Hash([]byte("eip8272-write")),
		SuggestedFeeRecipient: testAddr,
		BeaconRoot:            &common.Hash{},
		SlotNumber:            &writeSlot,
	}
	writeEnc, err := writeTx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	writeTxs := []hexutil.Bytes{writeEnc}
	writeHash, err := api.CommitBlockV1(ctx, writeAttrs, &writeTxs, nil)
	if err != nil {
		t.Fatalf("commit write block: %v", err)
	}
	writeBlock := ethservice.BlockChain().GetBlockByHash(writeHash)
	if writeBlock == nil || writeBlock.SlotNumber() == nil || *writeBlock.SlotNumber() != 1 {
		t.Fatalf("write block slot = %v, want 1", slotString(writeBlock.SlotNumber()))
	}
	if receipts := ethservice.BlockChain().GetReceiptsByHash(writeHash); len(receipts) != 1 || receipts[0].Status != types.ReceiptStatusSuccessful {
		t.Fatalf("write receipt = %+v", receipts)
	}

	frameTx := signRecentRootFrameDevnet(t, genesis.Config, testKey, testAddr, sourceID, 1, root, sink)
	frameEnc, err := frameTx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	frameTxs := []hexutil.Bytes{frameEnc}
	verifySlot := uint64(2)
	verifyAttrs := engine.PayloadAttributes{
		Timestamp:             writeBlock.Time() + 1,
		Random:                crypto.Keccak256Hash([]byte("eip8272-verify")),
		SuggestedFeeRecipient: testAddr,
		BeaconRoot:            &common.Hash{},
		SlotNumber:            &verifySlot,
	}
	verifyHash, err := api.CommitBlockV1(ctx, verifyAttrs, &frameTxs, nil)
	if err != nil {
		t.Fatalf("commit verify block: %v", err)
	}
	verifyBlock := ethservice.BlockChain().GetBlockByHash(verifyHash)
	if verifyBlock == nil || verifyBlock.SlotNumber() == nil || *verifyBlock.SlotNumber() != 2 {
		t.Fatalf("verify block slot = %v, want 2", slotString(verifyBlock.SlotNumber()))
	}
	receipts := ethservice.BlockChain().GetReceiptsByHash(verifyHash)
	if len(receipts) != 1 || receipts[0].Status != types.ReceiptStatusSuccessful {
		t.Fatalf("frame receipt = %+v", receipts)
	}
	if len(receipts[0].FrameReceipts) != 3 {
		t.Fatalf("frame receipts = %+v", receipts[0].FrameReceipts)
	}
	for i, fr := range receipts[0].FrameReceipts {
		if fr.Status != types.FrameReceiptStatusSuccessful {
			t.Fatalf("frame %d status = %d", i, fr.Status)
		}
	}
	state, err := ethservice.BlockChain().StateAt(verifyBlock.Header())
	if err != nil {
		t.Fatal(err)
	}
	storageKey := types.RecentRootStorageKey(sourceID, 1)
	entryHash := types.RecentRootEntryHash(sourceID, 1, root)
	if got := state.GetState(params.RecentRootAddress, storageKey); got != entryHash {
		t.Fatalf("stored entry = %s, want %s", got.Hex(), entryHash.Hex())
	}
	fmt.Printf("PASS EIP-8272 devnet e2e: source_id=%s slot=1 root=%s storage_key=%s entry_hash=%s\n",
		sourceID.Hex(), root.Hex(), storageKey.Hex(), entryHash.Hex())
}

func signRecentRootFrameDevnet(t *testing.T, config *params.ChainConfig, key *ecdsa.PrivateKey, sender common.Address, sourceID common.Hash, slot uint64, root common.Hash, sink common.Address) *types.Transaction {
	t.Helper()
	data := make([]byte, params.RecentRootTupleBytes)
	copy(data[:32], sourceID.Bytes())
	binary.BigEndian.PutUint64(data[32:40], slot)
	copy(data[40:72], root.Bytes())
	verifier := params.RecentRootAddress
	ftx := &types.FrameTx{
		ChainID:  uint256.MustFromBig(config.ChainID),
		NonceSeq: 1,
		Sender:   sender,
		Frames: []types.Frame{
			{Mode: types.FrameModeVerify, Target: &verifier, GasLimit: 300_000, Data: data},
			{Mode: types.FrameModeVerify, Flags: 3, GasLimit: 50_000},
			{Mode: types.FrameModeSender, Target: &sink, GasLimit: 50_000},
		},
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(10_000_000_000),
		BlobFeeCap: new(uint256.Int),
	}
	signed, err := types.SignFrameTx(types.NewTx(ftx), types.NewBogotaSigner(config.ChainID), key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func slotString(slot *uint64) interface{} {
	if slot == nil {
		return "nil"
	}
	return *slot
}
