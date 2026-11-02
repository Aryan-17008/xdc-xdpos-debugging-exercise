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

package legacypool

import (
	"errors"
	"math"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func keyedFrameTestConfig() *params.ChainConfig {
	config := *eip1559Config
	bogota := uint64(0)
	config.BogotaTime = &bogota
	return &config
}

func keyedFrameTestTx(config *params.ChainConfig, sender common.Address, keys []*uint256.Int, seq uint64, tip, feeCap *uint256.Int) *types.Transaction {
	return types.NewTx(&types.FrameTx{
		ChainID:   uint256.MustFromBig(config.ChainID),
		NonceKeys: keys,
		NonceSeq:  seq,
		Sender:    sender,
		Frames: []types.Frame{
			{Mode: types.FrameModeVerify, Flags: types.FrameFlagApproveScopeMask, GasLimit: 500000, Data: []byte{0x01}},
		},
		GasTipCap:      tip,
		GasFeeCap:      feeCap,
		BlobFeeCap:     new(uint256.Int),
		RecentRootRefs: nil,
	})
}

func setNonceSlot(pool *LegacyPool, sender common.Address, key uint64, value uint64) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.currentState.SetState(params.NonceManagerAddress, types.NonceManagerSlot(sender, uint256.NewInt(key)), common.BigToHash(new(big.Int).SetUint64(value)))
}

func TestKeyedFrameTxAccepted(t *testing.T) {
	t.Parallel()

	config := keyedFrameTestConfig()
	pool, _ := setupPoolWithConfig(config)
	defer pool.Close()

	sender := common.HexToAddress("0x1111")
	testAddBalance(pool, sender, big.NewInt(1e18))
	setNonceSlot(pool, sender, 7, 5)

	tx := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 5, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(tx); err != nil {
		t.Fatalf("failed to add keyed frame tx: %v", err)
	}
	if !pool.Has(tx.Hash()) {
		t.Fatal("keyed frame tx not tracked")
	}
	if pending, queued := pool.Stats(); pending != 1 || queued != 0 {
		t.Fatalf("stats mismatch: pending %d, queued %d", pending, queued)
	}
	if got := pool.pendingNonces.get(sender); got != 0 {
		t.Fatalf("keyed frame tx advanced account nonce: got %d", got)
	}
	if err := validatePoolInternals(pool); err != nil {
		t.Fatalf("pool internals invalid: %v", err)
	}
	// A sender may have only one pending frame transaction.
	setNonceSlot(pool, sender, 8, 5)
	other := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(8)}, 5, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(other); !errors.Is(err, txpool.ErrFrameTxInflightLimit) {
		t.Fatalf("want ErrFrameTxInflightLimit, got %v", err)
	}
}

func TestKeyedFrameTxNonceValidation(t *testing.T) {
	t.Parallel()

	config := keyedFrameTestConfig()
	pool, _ := setupPoolWithConfig(config)
	defer pool.Close()

	sender := common.HexToAddress("0x2222")
	testAddBalance(pool, sender, big.NewInt(1e18))

	future := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 1, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(future); !errors.Is(err, core.ErrNonceTooHigh) {
		t.Fatalf("want ErrNonceTooHigh, got %v", err)
	}
	setNonceSlot(pool, sender, 7, 1)
	stale := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 0, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(stale); !errors.Is(err, core.ErrNonceTooLow) {
		t.Fatalf("want ErrNonceTooLow, got %v", err)
	}
	// Single-use keys must still be unused.
	single := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, math.MaxUint64, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(single); !errors.Is(err, core.ErrNonceTooLow) {
		t.Fatalf("want ErrNonceTooLow for used single-use key, got %v", err)
	}
}

func TestKeyedFrameTxReplacement(t *testing.T) {
	t.Parallel()

	config := keyedFrameTestConfig()
	pool, _ := setupPoolWithConfig(config)
	defer pool.Close()

	sender := common.HexToAddress("0x3333")
	testAddBalance(pool, sender, big.NewInt(1e18))

	old := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 0, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(old); err != nil {
		t.Fatalf("failed to add original keyed frame tx: %v", err)
	}
	underpriced := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 0, uint256.NewInt(1), uint256.NewInt(1e9+1))
	if err := pool.addRemoteSync(underpriced); !errors.Is(err, txpool.ErrReplaceUnderpriced) {
		t.Fatalf("want ErrReplaceUnderpriced, got %v", err)
	}
	newer := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 0, uint256.NewInt(2), uint256.NewInt(2e9))
	if err := pool.addRemoteSync(newer); err != nil {
		t.Fatalf("failed to replace keyed frame tx: %v", err)
	}
	if pool.Has(old.Hash()) {
		t.Fatal("old keyed frame tx still tracked")
	}
	if !pool.Has(newer.Hash()) {
		t.Fatal("replacement keyed frame tx not tracked")
	}
	if pending, _ := pool.Stats(); pending != 1 {
		t.Fatalf("pending count after replacement: got %d, want 1", pending)
	}
}

func TestKeyedFrameTxDemotedAfterInclusion(t *testing.T) {
	t.Parallel()

	config := keyedFrameTestConfig()
	pool, _ := setupPoolWithConfig(config)
	defer pool.Close()

	sender := common.HexToAddress("0x4444")
	testAddBalance(pool, sender, big.NewInt(1e18))

	tx := keyedFrameTestTx(config, sender, []*uint256.Int{uint256.NewInt(7)}, 0, uint256.NewInt(1), uint256.NewInt(1e9))
	if err := pool.addRemoteSync(tx); err != nil {
		t.Fatalf("failed to add keyed frame tx: %v", err)
	}
	setNonceSlot(pool, sender, 7, 1)

	pool.mu.Lock()
	pool.demoteKeyedFrames()
	pool.mu.Unlock()

	if pool.Has(tx.Hash()) {
		t.Fatal("included keyed frame tx still tracked")
	}
	if pending, _ := pool.Stats(); pending != 0 {
		t.Fatalf("pending count after demotion: got %d, want 0", pending)
	}
}
