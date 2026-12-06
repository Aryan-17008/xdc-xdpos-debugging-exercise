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
	"crypto/ecdsa"
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func TestEIP8272RecentRootChainE2E(t *testing.T) {
	key, err := crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
	if err != nil {
		t.Fatal(err)
	}
	sender := crypto.PubkeyToAddress(key.PublicKey)
	sink := common.HexToAddress("0x000000000000000000000000000000000000beef")
	salt := common.Hash{}
	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	sourceID := crypto.Keccak256Hash(sender.Bytes(), salt.Bytes())

	config := *params.MergedTestChainConfig
	zero := uint64(0)
	config.AmsterdamTime = &zero
	config.BogotaTime = &zero

	gspec := &Genesis{
		Config:   &config,
		GasLimit: 30_000_000,
		Alloc: types.GenesisAlloc{
			sender:                   {Balance: new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)},
			params.RecentRootAddress: {Nonce: 1, Code: params.RecentRootCode},
			sink:                     {},
		},
	}
	engine := beacon.New(ethash.NewFaker())

	writeData := append(append([]byte{}, salt.Bytes()...), root.Bytes()...)
	writeTx := types.MustSignNewTx(key, types.NewBogotaSigner(config.ChainID), &types.LegacyTx{
		Nonce:    0,
		To:       &params.RecentRootAddress,
		Gas:      300_000,
		GasPrice: big.NewInt(10_000_000_000),
		Data:     writeData,
	})
	frameTx := signRecentRootFrame(t, &config, key, sender, sourceID, 1, root, sink)

	db, blocks, receipts := GenerateChainWithGenesis(gspec, engine, 2, func(i int, b *BlockGen) {
		switch i {
		case 0:
			b.AddTx(writeTx)
		case 1:
			b.AddTx(frameTx)
		}
	})

	if blocks[0].Header().SlotNumber == nil || *blocks[0].Header().SlotNumber != 1 {
		t.Fatalf("block 1 slot = %v, want 1", blocks[0].Header().SlotNumber)
	}
	if blocks[1].Header().SlotNumber == nil || *blocks[1].Header().SlotNumber != 2 {
		t.Fatalf("block 2 slot = %v, want 2", blocks[1].Header().SlotNumber)
	}
	if receipts[0][0].Status != types.ReceiptStatusSuccessful {
		t.Fatalf("write receipt status = %d", receipts[0][0].Status)
	}
	if receipts[1][0].Status != types.ReceiptStatusSuccessful {
		t.Fatalf("frame receipt status = %d", receipts[1][0].Status)
	}
	if len(receipts[1][0].FrameReceipts) != 3 {
		t.Fatalf("frame receipts = %+v", receipts[1][0].FrameReceipts)
	}
	for i, fr := range receipts[1][0].FrameReceipts {
		if fr.Status != types.FrameReceiptStatusSuccessful {
			t.Fatalf("frame %d status = %d", i, fr.Status)
		}
	}
	storageKey := types.RecentRootStorageKey(sourceID, 1)
	entryHash := types.RecentRootEntryHash(sourceID, 1, root)
	chain, err := NewBlockChain(db, gspec, engine, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer chain.Stop()
	state, err := chain.StateAt(blocks[1].Header())
	if err != nil {
		t.Fatal(err)
	}
	if got := state.GetState(params.RecentRootAddress, storageKey); got != entryHash {
		t.Fatalf("stored entry = %s, want %s", got.Hex(), entryHash.Hex())
	}
	fmt.Printf("PASS EIP-8272 chain e2e: source_id=%s slot=1 root=%s storage_key=%s entry_hash=%s\n",
		sourceID.Hex(), root.Hex(), storageKey.Hex(), entryHash.Hex())
}

func TestEIP8272RecentRootChainRejects(t *testing.T) {
	cases := []struct {
		name string
		slot uint64
		root common.Hash
	}{
		{"wrong root", 1, common.HexToHash("0x03")},
		{"current slot", 2, common.HexToHash("0x02")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key, _ := crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
			sender := crypto.PubkeyToAddress(key.PublicKey)
			sink := common.HexToAddress("0x000000000000000000000000000000000000beef")
			salt := common.Hash{}
			sourceID := crypto.Keccak256Hash(sender.Bytes(), salt.Bytes())

			config := *params.MergedTestChainConfig
			zero := uint64(0)
			config.AmsterdamTime = &zero
			config.BogotaTime = &zero

			gspec := &Genesis{
				Config:   &config,
				GasLimit: 30_000_000,
				Alloc: types.GenesisAlloc{
					sender:                   {Balance: new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)},
					params.RecentRootAddress: {Nonce: 1, Code: params.RecentRootCode},
					sink:                     {},
				},
			}
			engine := beacon.New(ethash.NewFaker())
			writeData := append(append([]byte{}, salt.Bytes()...), common.HexToHash("0x02").Bytes()...)
			writeTx := types.MustSignNewTx(key, types.NewBogotaSigner(config.ChainID), &types.LegacyTx{
				Nonce: 0, To: &params.RecentRootAddress, Gas: 300_000,
				GasPrice: big.NewInt(10_000_000_000), Data: writeData,
			})
			frameTx := signRecentRootFrame(t, &config, key, sender, sourceID, tc.slot, tc.root, sink)

			defer func() {
				r := recover()
				if r == nil {
					t.Fatalf("expected rejection, transaction was accepted")
				}
				if !strings.Contains(fmt.Sprint(r), "verifier frame 0 failed") {
					t.Fatalf("unexpected panic: %v", r)
				}
				fmt.Printf("PASS EIP-8272 chain e2e reject (%s): %v\n", tc.name, r)
			}()
			GenerateChainWithGenesis(gspec, engine, 2, func(i int, b *BlockGen) {
				switch i {
				case 0:
					b.AddTx(writeTx)
				case 1:
					b.AddTx(frameTx)
				}
			})
		})
	}
}

func signRecentRootFrame(t *testing.T, config *params.ChainConfig, key *ecdsa.PrivateKey, sender common.Address, sourceID common.Hash, slot uint64, root common.Hash, sink common.Address) *types.Transaction {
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
