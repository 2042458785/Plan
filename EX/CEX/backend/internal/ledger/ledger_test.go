package ledger

import (
	"testing"

	"github.com/ddy/cex-backend/internal/domain"
)

type stubOracle struct{}

func (stubOracle) GetUSDPrice(ccy string) float64 {
	switch ccy {
	case "BTC":
		return 97000
	case "ETH":
		return 3600
	case "USDT", "USDC":
		return 1
	default:
		return 10
	}
}

func TestLedgerDoubleEntryTransferAndPoR(t *testing.T) {
	l := NewLedger(stubOracle{})
	l.SeedDefaultBalances("user-1")

	beforeFund := l.Available("user-1", false, domain.BucketFunding, "USDT")
	beforeTrade := l.Available("user-1", false, domain.BucketTrading, "USDT")

	if err := l.Transfer("user-1", false, "USDT", domain.BucketFunding, domain.BucketTrading, 5000); err != nil {
		t.Fatalf("transfer failed: %v", err)
	}
	if got := l.Available("user-1", false, domain.BucketFunding, "USDT"); got != beforeFund-5000 {
		t.Fatalf("funding balance mismatch: got %.2f", got)
	}
	if got := l.Available("user-1", false, domain.BucketTrading, "USDT"); got != beforeTrade+5000 {
		t.Fatalf("trading balance mismatch: got %.2f", got)
	}

	// Verify freeze / unfreeze invariants
	if err := l.Freeze("user-1", false, domain.BucketTrading, "USDT", 2000); err != nil {
		t.Fatalf("freeze failed: %v", err)
	}
	l.Unfreeze("user-1", false, domain.BucketTrading, "USDT", 2000)
	if got := l.Available("user-1", false, domain.BucketTrading, "USDT"); got != beforeTrade+5000 {
		t.Fatalf("unfreeze did not restore exact available balance")
	}

	// Verify SHA-256 Merkle Proof of Reserves
	por := l.GenerateProofOfReserves("user-1")
	if !por.Verified {
		t.Fatalf("PoR Merkle inclusion proof failed verification!")
	}
	if len(por.MerklePath) < 3 {
		t.Fatalf("expected multi-level Merkle path, got %d", len(por.MerklePath))
	}
	if VerifyMerkleProof("tampered_hash", por.MerklePath, por.MerkleRoot) {
		t.Fatalf("tampered leaf hash must fail Merkle verification")
	}
}
