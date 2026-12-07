import React, { useEffect, useRef, useState } from 'react'
import { createChart, IChartApi, ISeriesApi, UTCTimestamp } from 'lightweight-charts'
import { apiGet, exchangeWS } from '../services/api'
import { Candle, OrderBookSnapshot } from '../types/exchange'
import { useExchange } from '../context/ExchangeContext'

const INTERVALS = ['1s', '1m', '5m', '15m', '30m', '1H', '4H', '1D', '1W']

interface KlineChartProps {
  instId: string
  priceDec: number
  book: OrderBookSnapshot | null
}

function calcMA(candles: Candle[], period: number) {
  const out: { time: UTCTimestamp; value: number }[] = []
  let sum = 0
  for (let i = 0; i < candles.length; i++) {
    sum += candles[i].c
    if (i >= period) sum -= candles[i - period].c
    if (i >= period - 1) {
      out.push({ time: candles[i].ts as UTCTimestamp, value: sum / period })
    }
  }
  return out
}

function calcBoll(candles: Candle[], period = 20, mult = 2) {
  const upper: { time: UTCTimestamp; value: number }[] = []
  const lower: { time: UTCTimestamp; value: number }[] = []
  for (let i = period - 1; i < candles.length; i++) {
    let mean = 0
    for (let j = i - period + 1; j <= i; j++) mean += candles[j].c
    mean /= period
    let variance = 0
    for (let j = i - period + 1; j <= i; j++) {
      const d = candles[j].c - mean
      variance += d * d
    }
    const std = Math.sqrt(variance / period)
    upper.push({ time: candles[i].ts as UTCTimestamp, value: mean + mult * std })
    lower.push({ time: candles[i].ts as UTCTimestamp, value: mean - mult * std })
  }
  return { upper, lower }
}

export const KlineChart: React.FC<KlineChartProps> = ({ instId, priceDec, book }) => {
  const { darkMode, asiaColors, t } = useExchange()
  const containerRef = useRef<HTMLDivElement | null>(null)
  const chartRef = useRef<IChartApi | null>(null)
  const candleSeriesRef = useRef<ISeriesApi<'Candlestick'> | null>(null)
  const volSeriesRef = useRef<ISeriesApi<'Histogram'> | null>(null)
  const lastCandleRef = useRef<Candle | null>(null)

  const [interval, setIntervalState] = useState<string>('15m')
  const [viewMode, setViewMode] = useState<'kline' | 'depth'>('kline')
  const [showMA, setShowMA] = useState<boolean>(true)
  const [showBoll, setShowBoll] = useState<boolean>(false)
  const [ohlcHover, setOhlcHover] = useState<Candle | null>(null)

  const upColor = asiaColors ? '#eb4b6d' : '#25a750'
  const downColor = asiaColors ? '#25a750' : '#eb4b6d'

  useEffect(() => {
    if (viewMode !== 'kline' || !containerRef.current) return

    const el = containerRef.current
    const chart = createChart(el, {
      width: el.clientWidth,
      height: el.clientHeight || 420,
      layout: {
        background: { color: darkMode ? '#0d0d0d' : '#ffffff' },
        textColor: darkMode ? '#8a8a8a' : '#555555',
        fontFamily: 'Inter, -apple-system, sans-serif',
        fontSize: 11,
      },
      grid: {
        vertLines: { color: darkMode ? '#181818' : '#f0f0f0' },
        horzLines: { color: darkMode ? '#181818' : '#f0f0f0' },
      },
      crosshair: {
        mode: 0,
        vertLine: { color: '#555', style: 2 },
        horzLine: { color: '#555', style: 2 },
      },
      rightPriceScale: {
        borderColor: darkMode ? '#222' : '#e5e5e5',
        scaleMargins: { top: 0.1, bottom: 0.24 },
      },
      timeScale: {
        borderColor: darkMode ? '#222' : '#e5e5e5',
        timeVisible: true,
        secondsVisible: interval === '1s',
      },
    })
    chartRef.current = chart

    const candleSeries = chart.addCandlestickSeries({
      upColor,
      downColor,
      borderUpColor: upColor,
      borderDownColor: downColor,
      wickUpColor: upColor,
      wickDownColor: downColor,
      priceFormat: {
        type: 'price',
        precision: Math.min(8, Math.max(1, priceDec)),
        minMove: Math.pow(10, -Math.min(8, Math.max(1, priceDec))),
      },
    })
    candleSeriesRef.current = candleSeries

    const volSeries = chart.addHistogramSeries({
      priceFormat: { type: 'volume' },
      priceScaleId: '',
    })
    volSeries.priceScale().applyOptions({
      scaleMargins: { top: 0.8, bottom: 0 },
    })
    volSeriesRef.current = volSeries

    const ma7 = showMA ? chart.addLineSeries({ color: '#f5b841', lineWidth: 1, priceLineVisible: false }) : null
    const ma25 = showMA ? chart.addLineSeries({ color: '#c084fc', lineWidth: 1, priceLineVisible: false }) : null
    const ma99 = showMA ? chart.addLineSeries({ color: '#38bdf8', lineWidth: 1, priceLineVisible: false }) : null
    const bollUp = showBoll ? chart.addLineSeries({ color: '#bcff2f', lineWidth: 1, lineStyle: 2, priceLineVisible: false }) : null
    const bollDn = showBoll ? chart.addLineSeries({ color: '#bcff2f', lineWidth: 1, lineStyle: 2, priceLineVisible: false }) : null

    let alive = true
    apiGet<Candle[]>(`/api/v5/market/candles?instId=${encodeURIComponent(instId)}&bar=${interval}&limit=200`)
      .then((bars) => {
        if (!alive || !bars.length) return
        candleSeries.setData(
          bars.map((b) => ({
            time: b.ts as UTCTimestamp,
            open: b.o,
            high: b.h,
            low: b.l,
            close: b.c,
          }))
        )
        volSeries.setData(
          bars.map((b) => ({
            time: b.ts as UTCTimestamp,
            value: b.vol,
            color: b.c >= b.o ? `${upColor}55` : `${downColor}55`,
          }))
        )
        if (ma7) ma7.setData(calcMA(bars, 7))
        if (ma25) ma25.setData(calcMA(bars, 25))
        if (ma99) ma99.setData(calcMA(bars, 99))
        if (bollUp && bollDn) {
          const bl = calcBoll(bars, 20, 2)
          bollUp.setData(bl.upper)
          bollDn.setData(bl.lower)
        }
        lastCandleRef.current = bars[bars.length - 1]
        setOhlcHover(bars[bars.length - 1])
        chart.timeScale().fitContent()
      })
      .catch(() => {})

    chart.subscribeCrosshairMove((param) => {
      if (!param.time) return
      const d = param.seriesData.get(candleSeries) as any
      if (d && d.open !== undefined) {
        setOhlcHover({ ts: Number(param.time), o: d.open, h: d.high, l: d.low, c: d.close, vol: 0 })
      }
    })

    const ro = new ResizeObserver(() => {
      if (el.clientWidth > 0 && el.clientHeight > 0) {
        chart.applyOptions({ width: el.clientWidth, height: el.clientHeight })
      }
    })
    ro.observe(el)

    return () => {
      alive = false
      ro.disconnect()
      chart.remove()
      chartRef.current = null
      candleSeriesRef.current = null
      volSeriesRef.current = null
    }
  }, [instId, interval, viewMode, darkMode, asiaColors, showMA, showBoll, priceDec, upColor, downColor])

  // Real-time WebSocket tick updating latest candle smoothly
  useEffect(() => {
    const off = exchangeWS.onMessage((msg) => {
      if (msg.arg.channel === 'trades' && msg.arg.instId === instId && candleSeriesRef.current && lastCandleRef.current) {
        const px = Number(msg.data?.px)
        const sz = Number(msg.data?.sz || 0)
        if (!px) return
        const secMap: Record<string, number> = {
          '1s': 1, '1m': 60, '5m': 300, '15m': 900, '30m': 1800, '1H': 3600, '4H': 14400, '1D': 86400, '1W': 604800,
        }
        const step = secMap[interval] || 900
        const bucket = Math.floor(Date.now() / 1000 / step) * step
        const cur = lastCandleRef.current
        const next: Candle =
          bucket > cur.ts
            ? { ts: bucket, o: cur.c, h: Math.max(cur.c, px), l: Math.min(cur.c, px), c: px, vol: sz }
            : { ts: cur.ts, o: cur.o, h: Math.max(cur.h, px), l: Math.min(cur.l, px), c: px, vol: cur.vol + sz }
        lastCandleRef.current = next
        candleSeriesRef.current.update({
          time: next.ts as UTCTimestamp,
          open: next.o,
          high: next.h,
          low: next.l,
          close: next.c,
        })
        volSeriesRef.current?.update({
          time: next.ts as UTCTimestamp,
          value: next.vol,
          color: next.c >= next.o ? `${upColor}55` : `${downColor}55`,
        })
      }
    })
    return off
  }, [instId, interval, upColor, downColor])

  return (
    <div className="flex flex-col h-full">
      {/* OKX Chart Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 border-b border-[var(--border-subtle)] text-xs">
        <div className="flex items-center gap-1 overflow-x-auto">
          {INTERVALS.map((iv) => (
            <button
              key={iv}
              onClick={() => {
                setViewMode('kline')
                setIntervalState(iv)
              }}
              className={`px-2 py-0.5 rounded font-medium transition ${
                viewMode === 'kline' && interval === iv
                  ? 'bg-[#bcff2f]/20 text-[#bcff2f]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {iv}
            </button>
          ))}
          <span className="mx-1 h-3 w-[1px] bg-[var(--border-strong)]" />
          <button
            onClick={() => setShowMA((v) => !v)}
            className={`px-2 py-0.5 rounded font-medium ${showMA ? 'text-[#f5b841] bg-[#f5b841]/10' : 'text-[var(--text-tertiary)]'}`}
          >
            MA
          </button>
          <button
            onClick={() => setShowBoll((v) => !v)}
            className={`px-2 py-0.5 rounded font-medium ${showBoll ? 'text-[#bcff2f] bg-[#bcff2f]/10' : 'text-[var(--text-tertiary)]'}`}
          >
            BOLL
          </button>
        </div>

        <div className="flex items-center gap-1">
          <button
            onClick={() => setViewMode('kline')}
            className={`px-2.5 py-0.5 rounded font-medium ${
              viewMode === 'kline' ? 'bg-[var(--bg-lv3)] text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'
            }`}
          >
            {t('专业K线', 'TradingView')}
          </button>
          <button
            onClick={() => setViewMode('depth')}
            className={`px-2.5 py-0.5 rounded font-medium ${
              viewMode === 'depth' ? 'bg-[var(--bg-lv3)] text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'
            }`}
          >
            {t('深度图', 'Depth')}
          </button>
        </div>
      </div>

      {/* OHLC Legend Strip */}
      {viewMode === 'kline' && ohlcHover && (
        <div className="px-3 py-1 text-[11px] font-mono tabular-nums flex flex-wrap items-center gap-3 text-[var(--text-secondary)] bg-[var(--bg-lv0)] border-b border-[var(--border-subtle)]/50">
          <span>O <b className="text-[var(--text-primary)]">{ohlcHover.o.toFixed(priceDec)}</b></span>
          <span>H <b className="text-up">{ohlcHover.h.toFixed(priceDec)}</b></span>
          <span>L <b className="text-down">{ohlcHover.l.toFixed(priceDec)}</b></span>
          <span>C <b className={ohlcHover.c >= ohlcHover.o ? 'text-up' : 'text-down'}>{ohlcHover.c.toFixed(priceDec)}</b></span>
          {showMA && (
            <span className="hidden sm:inline text-[10px]">
              <span className="text-[#f5b841] mr-2">MA7</span>
              <span className="text-[#c084fc] mr-2">MA25</span>
              <span className="text-[#38bdf8]">MA99</span>
            </span>
          )}
        </div>
      )}

      {/* Main Chart / Depth Body */}
      <div className="flex-1 min-h-[340px] relative">
        {viewMode === 'kline' ? (
          <div ref={containerRef} className="w-full h-full min-h-[340px]" />
        ) : (
          <DepthChartSVG book={book} upColor={upColor} downColor={downColor} priceDec={priceDec} />
        )}
      </div>
    </div>
  )
}

const DepthChartSVG: React.FC<{
  book: OrderBookSnapshot | null
  upColor: string
  downColor: string
  priceDec: number
}> = ({ book, upColor, downColor, priceDec }) => {
  if (!book || (!book.bids.length && !book.asks.length)) {
    return <div className="h-full flex items-center justify-center text-sm text-[var(--text-tertiary)]">Loading Order Book Depth...</div>
  }
  const bids = [...book.bids].reverse()
  const asks = book.asks
  const maxTot = Math.max(bids[0]?.total || 1, asks[asks.length - 1]?.total || 1)
  const W = 800
  const H = 340
  const midX = W / 2

  const bidPts = bids
    .map((b, i) => {
      const x = (i / Math.max(1, bids.length - 1)) * (midX - 12)
      const y = H - 28 - (b.total / maxTot) * (H - 56)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  const askPts = asks
    .map((a, i) => {
      const x = midX + 12 + (i / Math.max(1, asks.length - 1)) * (midX - 12)
      const y = H - 28 - (a.total / maxTot) * (H - 56)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  return (
    <div className="w-full h-full p-3 flex flex-col justify-between bg-[var(--bg-lv0)]">
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full h-full">
        <defs>
          <linearGradient id="bidGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={upColor} stopOpacity="0.38" />
            <stop offset="100%" stopColor={upColor} stopOpacity="0.02" />
          </linearGradient>
          <linearGradient id="askGrad" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={downColor} stopOpacity="0.38" />
            <stop offset="100%" stopColor={downColor} stopOpacity="0.02" />
          </linearGradient>
        </defs>
        <polygon points={`0,${H - 28} ${bidPts} ${midX - 12},${H - 28}`} fill="url(#bidGrad)" />
        <polyline points={bidPts} fill="none" stroke={upColor} strokeWidth="2" />
        <polygon points={`${midX + 12},${H - 28} ${askPts} ${W},${H - 28}`} fill="url(#askGrad)" />
        <polyline points={askPts} fill="none" stroke={downColor} strokeWidth="2" />
        <line x1={midX} y1="12" x2={midX} y2={H - 28} stroke="#444" strokeDasharray="4 4" />
        <text x={midX} y={H - 8} textAnchor="middle" fill="#bcff2f" fontSize="12" fontFamily="monospace">
          Mid: {book.midPx.toFixed(priceDec)} (Spread {book.spreadBps.toFixed(2)} bps)
        </text>
      </svg>
    </div>
  )
}
