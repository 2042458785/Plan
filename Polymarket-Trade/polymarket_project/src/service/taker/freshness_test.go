package taker

import (
	"errors"
	"math"
	"testing"
	"time"

	"Polymarket/src/pkg/papermcp"
)

func TestQuietVerifiedBooksRemainEligible(t *testing.T) {
	now := time.Now()
	s := testSnapshot(now)
	oldA, oldB, receiveAge := now.Add(-time.Hour).UnixMilli(), now.Add(-20*time.Second).UnixMilli(), int64(20_000)
	s.Legs[0].ExchangeMS, s.Legs[1].ExchangeMS = &oldA, &oldB
	s.Legs[0].ReceiveAgeMS, s.Legs[1].ReceiveAgeMS = &receiveAge, &receiveAge
	skew, err := Sync(s)
	if err != nil || skew < time.Minute {
		t.Fatalf("independent update times must remain diagnostic: %v %v", skew, err)
	}
	if _, err := CalculateVWAP(s, d("5"), one, d("1000"), now, 2*time.Second); err != nil {
		t.Fatalf("verified, connected quiet book rejected: %v", err)
	}
}

func TestFreshnessProofFailsClosed(t *testing.T) {
	now := time.Now()
	ptr := func(v int64) *int64 { return &v }
	tests := []struct {
		name   string
		change func(*papermcp.Snapshot)
		want   error
	}{
		{"incomplete book", func(s *papermcp.Snapshot) { s.Legs[0].BookReady = false }, ErrUnverified},
		{"missing verification", func(s *papermcp.Snapshot) { s.Legs[0].VerifiedAgeMS = nil }, ErrUnverified},
		{"expired verification", func(s *papermcp.Snapshot) { s.Legs[0].VerifiedAgeMS = ptr(2001) }, ErrStale},
		{"negative verification", func(s *papermcp.Snapshot) { s.Legs[0].VerifiedAgeMS = ptr(-1) }, ErrStale},
		{"verification overflow", func(s *papermcp.Snapshot) { s.Legs[0].VerifiedAgeMS = ptr(math.MaxInt64) }, ErrStale},
		{"missing stream", func(s *papermcp.Snapshot) { s.StreamAgeMS = nil }, ErrStream},
		{"expired stream", func(s *papermcp.Snapshot) { s.StreamAgeMS = ptr(25001) }, ErrStream},
		{"negative stream", func(s *papermcp.Snapshot) { s.StreamAgeMS = ptr(-1) }, ErrStream},
		{"stream overflow", func(s *papermcp.Snapshot) { s.StreamAgeMS = ptr(math.MaxInt64) }, ErrStream},
		{"verification plus RPC time", func(s *papermcp.Snapshot) {
			s.RequestedAt = now.Add(-200 * time.Millisecond)
			s.Legs[0].VerifiedAgeMS = ptr(1900)
		}, ErrStale},
		{"stream plus RPC time", func(s *papermcp.Snapshot) {
			s.RequestedAt = now.Add(-200 * time.Millisecond)
			s.StreamAgeMS = ptr(24900)
		}, ErrStream},
		{"missing request time", func(s *papermcp.Snapshot) { s.RequestedAt = time.Time{} }, ErrStale},
		{"future request time", func(s *papermcp.Snapshot) { s.RequestedAt = now.Add(time.Second) }, ErrStale},
		{"missing exchange timestamp", func(s *papermcp.Snapshot) { s.Legs[0].ExchangeMS = nil }, ErrLocalTS},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := testSnapshot(now)
			tt.change(&s)
			if err := ValidateLeg(s, s.Legs[0], now, 2*time.Second); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReceivedBookWithoutExchangeTimeShowsTimestampWarning(t *testing.T) {
	s := testSnapshot(time.Now())
	s.Legs[1].BookReady = false
	s.Legs[1].ExchangeMS = nil
	if _, err := Sync(s); !errors.Is(err, ErrLocalTS) {
		t.Fatalf("missing timestamp in received book: %v", err)
	}
	s.Legs[1].ReceiveAgeMS = nil
	if _, err := Sync(s); !errors.Is(err, ErrUnverified) {
		t.Fatalf("no book received yet: %v", err)
	}
}
