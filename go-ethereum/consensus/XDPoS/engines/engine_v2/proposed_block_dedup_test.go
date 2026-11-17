package engine_v2

import (
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/core/types"
)

// TestProposedBlockHandler_DuplicateSkipped verifies the proposedHeaders
// dedup: a second ProposedBlockHandler call for a header hash already in the
// cache must short-circuit with nil WITHOUT touching the chain argument.
// Regression guard for the double invocation of HandleProposedBlock per
// imported block (NewBlock gossip path + xdcSyncer batch bookkeeping), which
// used to re-run the whole decode + processQC + vote-rule path and log an
// "Already voted this round" refusal for every block.
func TestProposedBlockHandler_DuplicateSkipped(t *testing.T) {
	eng := createEngine(minimalChainConfig(), nil, nil, nil)

	// Garbage extra data: if the handler proceeds past the dedup guard,
	// getExtraFields fails on this header and returns a non-nil error. A nil
	// error therefore proves the short-circuit fired.
	hdr := &types.Header{Number: big.NewInt(100), Extra: []byte{0xde, 0xad}}

	eng.proposedHeaders.Add(hdr.Hash(), time.Now())
	if _, seen := eng.proposedHeaders.Get(hdr.Hash()); !seen {
		t.Fatalf("setup: header hash not in proposedHeaders cache")
	}

	if err := eng.ProposedBlockHandler(nil, hdr); err != nil {
		t.Fatalf("duplicate invocation must short-circuit with nil, got err: %v", err)
	}
}

// TestProposedBlockHandler_ErrorNotCached verifies that a FAILED processing
// attempt (malformed extra data -> getExtraFields error) does NOT record the
// header in proposedHeaders, so a later retry is still possible.
func TestProposedBlockHandler_ErrorNotCached(t *testing.T) {
	eng := createEngine(minimalChainConfig(), nil, nil, nil)

	hdr := &types.Header{Number: big.NewInt(101), Extra: []byte{0xde, 0xad}}
	if err := eng.ProposedBlockHandler(nil, hdr); err == nil {
		t.Fatalf("malformed extra data must return an error")
	}
	if eng.proposedHeaders.Contains(hdr.Hash()) {
		t.Fatalf("errored invocation must NOT be cached (retry must stay possible)")
	}
	if eng.proposedHeaders.Len() != 0 {
		t.Fatalf("cache must be empty after errored invocation, has %d entries", eng.proposedHeaders.Len())
	}
}
