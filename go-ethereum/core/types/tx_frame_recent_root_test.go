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

package types

import (
	"encoding/binary"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func recentRootTuple(sourceID common.Hash, slot uint64, root common.Hash) []byte {
	data := make([]byte, params.RecentRootTupleBytes)
	copy(data[:32], sourceID.Bytes())
	binary.BigEndian.PutUint64(data[32:40], slot)
	copy(data[40:72], root.Bytes())
	return data
}

func recentRootVerifyFrame(data []byte) Frame {
	return Frame{
		Mode:     FrameModeVerify,
		Target:   &params.RecentRootAddress,
		GasLimit: 300000,
		Data:     data,
	}
}

func TestRecentRootSpecVector(t *testing.T) {
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	data := recentRootTuple(sourceID, 1, root)
	gotSource, gotRoot, gotSlot, ok := DecodeRecentRootTuple(data)
	if !ok || gotSource != sourceID || gotRoot != root || gotSlot != 1 {
		t.Fatalf("tuple decode mismatch: %v %v %v %v", gotSource, gotRoot, gotSlot, ok)
	}
	if got := RecentRootEntryHash(sourceID, 1, root); got != common.HexToHash("0x0a0d1254c851be5a133b4c9a9e300f5602fc0f43dbe65aa6a66930d4ca0a51b8") {
		t.Fatalf("entry hash: got %s", got.Hex())
	}
	if got := RecentRootStorageKey(sourceID, 1); got != common.HexToHash("0x5f027aa1cbe2df279bf6518edd4b44ea5409fd800189ec35224e10ab05e574c3") {
		t.Fatalf("storage key: got %s", got.Hex())
	}
}

func TestIsFrameRecentRootVerifier(t *testing.T) {
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	data := recentRootTuple(sourceID, 1, root)
	frame := recentRootVerifyFrame(data)

	if !IsFrameRecentRootVerifier(frame, params.RecentRootAddress) {
		t.Fatal("canonical recent root frame not recognized")
	}
	if IsFrameRecentRootVerifier(frame, common.HexToAddress("0x2222")) {
		t.Fatal("wrong target recognized")
	}
	badMode := frame
	badMode.Mode = FrameModeDefault
	if IsFrameRecentRootVerifier(badMode, params.RecentRootAddress) {
		t.Fatal("wrong mode recognized")
	}
	badFlags := frame
	badFlags.Flags = 1
	if IsFrameRecentRootVerifier(badFlags, params.RecentRootAddress) {
		t.Fatal("nonzero flags recognized")
	}
	badValue := frame
	badValue.Value = uint256.NewInt(1)
	if IsFrameRecentRootVerifier(badValue, params.RecentRootAddress) {
		t.Fatal("nonzero value recognized")
	}
	for _, length := range []int{0, 71, 73, params.RecentRootTupleBytes * 17} {
		badData := frame
		badData.Data = make([]byte, length)
		if IsFrameRecentRootVerifier(badData, params.RecentRootAddress) {
			t.Fatalf("invalid data length %d recognized", length)
		}
	}
	multi := frame
	multi.Data = append(append([]byte{}, data...), data...)
	if !IsFrameRecentRootVerifier(multi, params.RecentRootAddress) {
		t.Fatal("two valid tuples not recognized")
	}
}

func TestFrameTxRecentRootVerifierValidation(t *testing.T) {
	sourceID := common.HexToHash("0xb9382d35273c75a50631a3e84d3c75ec9266e2b18c35a627e16cdbf26a18ca85")
	root := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000002")
	data := recentRootTuple(sourceID, 1, root)
	approve := Frame{Mode: FrameModeVerify, Flags: 3, GasLimit: 100000}
	expiry := Frame{
		Mode:     FrameModeVerify,
		Target:   &params.FrameExpiryVerifierAddress,
		GasLimit: 100000,
		Data:     make([]byte, params.FrameExpiryDataLength),
	}

	tx := validFrameTxForNonce(nil, 0)
	tx.Frames = []Frame{recentRootVerifyFrame(data), approve}
	if err := tx.Validate(); err != nil {
		t.Fatalf("frame 0 rejected: %v", err)
	}

	tx.Frames = []Frame{expiry, recentRootVerifyFrame(data), approve}
	if err := tx.Validate(); err != nil {
		t.Fatalf("frame 1 after expiry rejected: %v", err)
	}

	tx.Frames = []Frame{approve, recentRootVerifyFrame(data), approve}
	if err := tx.Validate(); err == nil {
		t.Fatal("frame 1 without expiry accepted")
	}

	tx.Frames = []Frame{approve, approve, recentRootVerifyFrame(data)}
	if err := tx.Validate(); err == nil {
		t.Fatal("frame 2 accepted")
	}

	tx.Frames = []Frame{recentRootVerifyFrame(data), recentRootVerifyFrame(data), approve}
	if err := tx.Validate(); err == nil {
		t.Fatal("duplicate verifier accepted")
	}

	badData := recentRootVerifyFrame(data[:71])
	tx.Frames = []Frame{badData, approve}
	if err := tx.Validate(); err != nil {
		t.Fatalf("malformed verifier rejected as a regular VERIFY frame: %v", err)
	}
}
