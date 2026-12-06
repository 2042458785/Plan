package feeds

import (
	"math"
	"testing"
)

func TestBlackScholesAndWeatherMath(t *testing.T) {
	// At-the-money digital call with short expiry should be near 0.50 (slightly below due to -0.5*sigma^2*T drift).
	pATM := BinaryCallProb(100000, 100000, 0.55, 7.0/365.0)
	if math.Abs(pATM-0.485) > 0.03 {
		t.Fatalf("expected ATM digital prob ~0.485, got %.4f", pATM)
	}
	// Deep ITM should be > 0.90
	pITM := BinaryCallProb(120000, 90000, 0.50, 7.0/365.0)
	if pITM < 0.95 {
		t.Fatalf("expected deep ITM prob > 0.95, got %.4f", pITM)
	}

	// Weather Gaussian bucket centered at mean (72°F, bucket 71-73°F, sigma=2.8°F)
	pWx, ok := parseTempProb("71-73°F", 72.0, 2.8)
	if !ok || pWx < 0.35 || pWx > 0.55 {
		t.Fatalf("expected centered 3-deg bucket prob ~0.45, got %.4f (ok=%t)", pWx, ok)
	}
}
