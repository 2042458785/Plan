package engine

import (
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/ddy/cex-backend/internal/domain"
)

// IntervalSeconds maps OKX TradingView intervals (from OKTradingView/jsapi/period.js) to seconds.
var IntervalSeconds = map[string]int64{
	"1s":  1,
	"1m":  60,
	"3m":  180,
	"5m":  300,
	"15m": 900,
	"30m": 1800,
	"1H":  3600,
	"2H":  7200,
	"4H":  14400,
	"6H":  21600,
	"12H": 43200,
	"1D":  86400,
	"1W":  604800,
}

type CandleStore struct {
	mu      sync.RWMutex
	inst    domain.Instrument
	candles map[string][]domain.Candle // interval -> sorted candles
}

func NewCandleStore(inst domain.Instrument, seed int64) *CandleStore {
	cs := &CandleStore{
		inst:    inst,
		candles: make(map[string][]domain.Candle, len(IntervalSeconds)),
	}
	cs.seedHistory(seed)
	return cs
}

func (cs *CandleStore) seedHistory(seed int64) {
	rng := rand.New(rand.NewSource(seed))
	nowSec := time.Now().Unix()
	const barCount = 240

	for interval, sec := range IntervalSeconds {
		bars := make([]domain.Candle, barCount)
		// Walk backward from InitPrice so the final bar ends exactly at InitPrice
		prices := make([]float64, barCount+1)
		prices[barCount] = cs.inst.InitPrice
		scale := math.Sqrt(float64(sec) / 60.0)
		volStep := cs.inst.Volatility * math.Min(scale, 18.0)

		for i := barCount - 1; i >= 0; i-- {
			drift := (rng.NormFloat64()) * volStep
			prev := prices[i+1] / math.Exp(drift)
			if prev <= cs.inst.TickSize {
				prev = cs.inst.TickSize
			}
			prices[i] = prev
		}

		latestBucket := (nowSec / sec) * sec
		startBucket := latestBucket - int64(barCount-1)*sec
		baseVol := 120000.0 / math.Max(cs.inst.InitPrice, 0.00001)

		for i := 0; i < barCount; i++ {
			o := cs.roundPrice(prices[i])
			c := cs.roundPrice(prices[i+1])
			wick := math.Abs(c-o)*0.6 + o*volStep*(0.3+rng.Float64()*0.9)
			h := cs.roundPrice(math.Max(o, c) + wick*rng.Float64())
			l := cs.roundPrice(math.Max(cs.inst.TickSize, math.Min(o, c)-wick*rng.Float64()))
			v := baseVol * (0.4 + rng.Float64()*1.8) * math.Sqrt(float64(sec)/60.0)
			bars[i] = domain.Candle{
				Time:   startBucket + int64(i)*sec,
				Open:   o,
				High:   h,
				Low:    l,
				Close:  c,
				Volume: math.Round(v*1000) / 1000,
			}
		}
		cs.candles[interval] = bars
	}
}

func (cs *CandleStore) roundPrice(px float64) float64 {
	if cs.inst.TickSize <= 0 {
		return px
	}
	return math.Round(math.Round(px/cs.inst.TickSize)*cs.inst.TickSize*1e10) / 1e10
}

// OnTrade updates every timeframe candle with the incoming trade tick.
func (cs *CandleStore) OnTrade(px, qty float64, tsMs int64) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	tsSec := tsMs / 1000
	for interval, sec := range IntervalSeconds {
		bucket := (tsSec / sec) * sec
		bars := cs.candles[interval]
		if len(bars) == 0 {
			cs.candles[interval] = []domain.Candle{{
				Time: bucket, Open: px, High: px, Low: px, Close: px, Volume: qty,
			}}
			continue
		}
		last := &bars[len(bars)-1]
		if last.Time == bucket {
			if px > last.High {
				last.High = px
			}
			if px < last.Low {
				last.Low = px
			}
			last.Close = px
			last.Volume += qty
		} else if bucket > last.Time {
			bars = append(bars, domain.Candle{
				Time:   bucket,
				Open:   last.Close,
				High:   math.Max(last.Close, px),
				Low:    math.Min(last.Close, px),
				Close:  px,
				Volume: qty,
			})
			if len(bars) > 500 {
				bars = bars[len(bars)-500:]
			}
			cs.candles[interval] = bars
		}
	}
}

func (cs *CandleStore) GetCandles(interval string, limit int) []domain.Candle {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	bars, ok := cs.candles[interval]
	if !ok {
		bars = cs.candles["1m"]
	}
	if limit <= 0 || limit > len(bars) {
		limit = len(bars)
	}
	start := len(bars) - limit
	out := make([]domain.Candle, limit)
	copy(out, bars[start:])
	return out
}

func (cs *CandleStore) Sparkline24h() []float64 {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	bars := cs.candles["1H"]
	if len(bars) == 0 {
		return nil
	}
	n := 24
	if len(bars) < n {
		n = len(bars)
	}
	out := make([]float64, n)
	start := len(bars) - n
	for i := 0; i < n; i++ {
		out[i] = bars[start+i].Close
	}
	return out
}

func (cs *CandleStore) Stats24h() (open, high, low, vol float64) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	bars := cs.candles["1H"]
	if len(bars) == 0 {
		return cs.inst.InitPrice, cs.inst.InitPrice, cs.inst.InitPrice, 0
	}
	n := 24
	if len(bars) < n {
		n = len(bars)
	}
	start := len(bars) - n
	open = bars[start].Open
	high = bars[start].High
	low = bars[start].Low
	for i := start; i < len(bars); i++ {
		if bars[i].High > high {
			high = bars[i].High
		}
		if bars[i].Low < low {
			low = bars[i].Low
		}
		vol += bars[i].Volume
	}
	return
}
