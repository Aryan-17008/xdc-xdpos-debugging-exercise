// vectorrebuild deterministically reconstructs the two Phase-3 golden
// vectors (atomic-batch revert, sponsored payment) from their published
// field values and prints their raw RLP forms. Each reconstruction is
// verified against the on-chain tx hash before printing.
package main

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"os"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/holiman/uint256"
)

var chainID = big.NewInt(20118)

func rebuild(name, keyHex, wantHash string, nonceSeq uint64, frames []types.Frame) {
	key, err := crypto.ToECDSA(common.FromHex(keyHex))
	if err != nil {
		fmt.Printf("%s: FAIL key: %v\n", name, err)
		os.Exit(1)
	}
	sender := crypto.PubkeyToAddress(key.PublicKey)
	tx := types.NewTx(&types.FrameTx{
		ChainID:   uint256.MustFromBig(chainID),
		NonceSeq:  nonceSeq,
		Sender:    sender,
		Frames:    frames,
		GasTipCap: uint256.NewInt(1e9),
		GasFeeCap: uint256.NewInt(20e9),
		BlobFeeCap: new(uint256.Int),
	})
	signed, err := types.SignFrameTx(tx, types.NewBogotaSigner(chainID), key)
	if err != nil {
		fmt.Printf("%s: FAIL sign: %v\n", name, err)
		os.Exit(1)
	}
	if signed.Hash().Hex() != wantHash {
		fmt.Printf("%s: FAIL hash mismatch: got %s want %s\n", name, signed.Hash().Hex(), wantHash)
		fmt.Printf("  sender=%s gas=%d sigs=%d frames=%d feeCap=%s tip=%s\n",
			sender.Hex(), signed.Gas(), len(signed.GetFrameTx().Signatures), len(frames),
			signed.GetFrameTx().GasFeeCap, signed.GetFrameTx().GasTipCap)
		os.Exit(1)
	}
	raw, _ := signed.MarshalBinary()
	fmt.Printf("%s: hash verified %s\nrawTx: 0x%s\n", name, signed.Hash().Hex(), hex.EncodeToString(raw))
}

func main() {
	addr := func(s string) *common.Address {
		a := common.HexToAddress(s)
		return &a
	}
	// Vector: atomic-batch revert (sender 0x5Bb03a79..., block 996).
	rebuild("atomic-batch-revert",
		"1174ec6a8e3d8022ddf5d2da0ea6911dad3f4b9b65d1ba173d759a1d0dcc8f5b",
		"0x77aa400bd45a5d0bfa0ba207e7d871d6ae9504c064901245891dc755431a6f12",
		4,
		[]types.Frame{
			{Mode: types.FrameModeVerify, Flags: 3, Target: nil, GasLimit: 100000},
			{Mode: types.FrameModeSender, Flags: types.FrameFlagAtomicBatch, Target: addr("0xdD5241105A9322381BdB9199f71F6031641C9284"), GasLimit: 250000},
			{Mode: types.FrameModeSender, Flags: types.FrameFlagAtomicBatch, Target: addr("0x10702202cD8A8d23b22806514e81Ca59dE4557bA"), GasLimit: 100000},
			{Mode: types.FrameModeSender, Target: addr("0xa9890e9EB2722E8e72093Dc7ad852b32CA8Dc1F2"), GasLimit: 250000},
		})
	// Vector: sponsored payment (same sender, block 961).
	rebuild("sponsored-payment",
		"1174ec6a8e3d8022ddf5d2da0ea6911dad3f4b9b65d1ba173d759a1d0dcc8f5b",
		"0x3c907123c09fa683fbb1e4cf47c0105e33d68ade66227fe2c763cbed15fefa8c",
		5,
		[]types.Frame{
			{Mode: types.FrameModeVerify, Flags: 2, Target: nil, GasLimit: 100000},
			{Mode: types.FrameModeVerify, Flags: 1, Target: addr("0x868277d1394417E9b3881F9cE5e7783c84E939ce"), GasLimit: 100000},
			{Mode: types.FrameModeSender, Target: addr("0xdD5241105A9322381BdB9199f71F6031641C9284"), GasLimit: 250000},
		})
}
