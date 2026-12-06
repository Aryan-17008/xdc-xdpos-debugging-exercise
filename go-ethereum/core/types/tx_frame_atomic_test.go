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
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/holiman/uint256"
)

func atomicApprovalTestTx(frames []Frame) *FrameTx {
	return &FrameTx{
		ChainID:    uint256.NewInt(8141),
		NonceSeq:   0,
		Sender:     common.HexToAddress("0x1111"),
		Frames:     frames,
		GasTipCap:  uint256.NewInt(1),
		GasFeeCap:  uint256.NewInt(1000),
		BlobFeeCap: new(uint256.Int),
	}
}

func TestFrameTxValidateRejectsApproveInsideAtomicBatch(t *testing.T) {
	target := common.HexToAddress("0x2222")
	tests := []struct {
		name   string
		frames []Frame
	}{
		{
			name: "batch frame",
			frames: []Frame{
				{Mode: FrameModeSender, Flags: FrameFlagAtomicBatch | FrameFlagApproveExecution, GasLimit: 100000},
				{Mode: FrameModeSender, Target: &target, GasLimit: 100000},
			},
		},
		{
			name: "terminating frame",
			frames: []Frame{
				{Mode: FrameModeSender, Flags: FrameFlagAtomicBatch, Target: &target, GasLimit: 100000},
				{Mode: FrameModeSender, Flags: FrameFlagApprovePayment, Target: &target, GasLimit: 100000},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := atomicApprovalTestTx(tt.frames).Validate(); err == nil {
				t.Fatal("expected atomic-batch APPROVE scope flags to be rejected")
			}
		})
	}
}

func TestFrameTxValidateAllowsAtomicBatchWithoutApprove(t *testing.T) {
	target := common.HexToAddress("0x2222")
	tx := atomicApprovalTestTx([]Frame{
		{Mode: FrameModeSender, Flags: FrameFlagAtomicBatch, Target: &target, GasLimit: 100000},
		{Mode: FrameModeSender, Target: &target, GasLimit: 100000},
	})
	if err := tx.Validate(); err != nil {
		t.Fatalf("valid atomic batch rejected: %v", err)
	}
}
