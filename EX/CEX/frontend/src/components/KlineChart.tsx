import React, { useEffect, useRef, useState } from 'react'
import { createChart, IChartApi, IPriceLine, ISeriesApi, LineStyle, UTCTimestamp } from 'lightweight-charts'
import { apiGet, exchangeWS } from '../services/api'
import { Candle, Order, OrderBookSnapshot, Position } from '../types/exchange'
import { useExchange } from '../context/ExchangeContext'

const INTERVALS = ['1m', '3m', '5m', '15m', '30m', '1H', '4H', '1D', '1W']

interface KlineChartProps {
  instId: string
  priceDec: number
  book: OrderBookSnapshot | null
  positions?: Position[]
  openOrders?: Order[]
}

function calcMA(candles: Candle[], period: number) {
  const out: { time: UTCTimestamp; value: number }[] = []
  let sum = 0
  for (let i = 0; i < candles.length; i++) {
    sum += candles[i].c
    if (i >= period) sum -= candles[i - period].c
    if (i >= period - 1) out.push({ time: candles[i].ts as UTCTimestamp, value: sum / period })
  }
  return out
}

function calcEMA(candles: Candle[], period: number) {
  const out: { time: UTCTimestamp; value: number }[] = []
  if (!candles.length) return out
  const k = 2 / (period + 1)
  let ema = candles[0].c
  for (let i = 0; i < candles.length; i++) {
    ema = i === 0 ? candles[i].c : candles[i].c * k + ema * (1 - k)
    if (i >= period - 1) out.push({ time: candles[i].ts as UTCTimestamp, value: ema })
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

export const KlineChart: React.FC<KlineChartProps> = ({
  instId,
  priceDec,
  book,
  positions = [],
  openOrders = [],
}) => {
  const { darkMode, asiaColors, t } = useExchange()
  const containerRef = useRef<HTMLDivElement | null>(null)
  const chartRef = useRef<IChartApi | null>(null)
  const mainSeriesRef = useRef<ISeriesApi<'Candlestick'> | ISeriesApi<'Area'> | null>(null)
  const volSeriesRef = useRef<ISeriesApi<'Histogram'> | null>(null)
  const priceLinesRef = useRef<IPriceLine[]>([])
  const lastCandleRef = useRef<Candle | null>(null)

  const [interval, setIntervalState] = useState<string>('15m')
  const [viewMode, setViewMode] = useState<'candle' | 'area' | 'depth'>('candle')
  const [showMA, setShowMA] = useState<boolean>(true)
  const [showEMA, setShowEMA] = useState<boolean>(false)
  const [showBoll, setShowBoll] = useState<boolean>(false)
  const [ohlcHover, setOhlcHover] = useState<Candle | null>(null)

  const upColor = asiaColors ? '#f6465d' : '#00b865'
  const downColor = asiaColors ? '#00b865' : '#f6465d'

  useEffect(() => {
    if (viewMode === 'depth' || !containerRef.current) return

    const el = containerRef.current
    const chart = createChart(el, {
      width: el.clientWidth,
      height: el.clientHeight || 440,
      layout: {
        background: { color: darkMode ? '#0b0b0b' : '#ffffff' },
        textColor: darkMode ? '#7a7a7a' : '#555555',
        fontFamily: 'Inter, -apple-system, sans-serif',
        fontSize: 11,
      },
      grid: {
        vertLines: { color: darkMode ? '#161616' : '#f1f3f5' },
        horzLines: { color: darkMode ? '#161616' : '#f1f3f5' },
      },
      crosshair: {
        mode: 0,
        vertLine: { color: '#555', style: 2, labelBackgroundColor: '#222' },
        horzLine: { color: '#555', style: 2, labelBackgroundColor: '#222' },
      },
      rightPriceScale: {
        borderColor: darkMode ? '#1f1f1f' : '#e5e7eb',
        scaleMargins: { top: 0.08, bottom: 0.22 },
      },
      timeScale: {
        borderColor: darkMode ? '#1f1f1f' : '#e5e7eb',
        timeVisible: true,
        secondsVisible: false,
      },
    })
    chartRef.current = chart
    priceLinesRef.current = []

    const prec = Math.min(8, Math.max(1, priceDec))
    const priceFormat = { type: 'price' as const, precision: prec, minMove: Math.pow(10, -prec) }

    let mainSeries: ISeriesApi<'Candlestick'> | ISeriesApi<'Area'>
    if (viewMode === 'area') {
      mainSeries = chart.addAreaSeries({
        lineColor: '#3b82f6',
        topColor: 'rgba(59,130,246,0.28)',
        bottomColor: 'rgba(59,130,246,0.01)',
        lineWidth: 2,
        priceFormat,
      })
    } else {
      mainSeries = chart.addCandlestickSeries({
        upColor,
        downColor,
        borderUpColor: upColor,
        borderDownColor: downColor,
        wickUpColor: upColor,
        wickDownColor: downColor,
        priceFormat,
      })
    }
    mainSeriesRef.current = mainSeries

    const volSeries = chart.addHistogramSeries({
      priceFormat: { type: 'volume' },
      priceScaleId: '',
    })
    volSeries.priceScale().applyOptions({ scaleMargins: { top: 0.82, bottom: 0 } })
    volSeriesRef.current = volSeries

    const ma7 = showMA ? chart.addLineSeries({ color: '#f5b841', lineWidth: 1, priceLineVisible: false, lastValueVisible: false }) : null
    const ma25 = showMA ? chart.addLineSeries({ color: '#c084fc', lineWidth: 1, priceLineVisible: false, lastValueVisible: false }) : null
    const ma99 = showMA ? chart.addLineSeries({ color: '#38bdf8', lineWidth: 1, priceLineVisible: false, lastValueVisible: false }) : null
    const ema12 = showEMA ? chart.addLineSeries({ color: '#22d3ee', lineWidth: 1, priceLineVisible: false, lastValueVisible: false }) : null
    const ema26 = showEMA ? chart.addLineSeries({ color: '#fb7185', lineWidth: 1, priceLineVisible: false, lastValueVisible: false }) : null
    const bollUp = showBoll ? chart.addLineSeries({ color: '#a3e635', lineWidth: 1, lineStyle: 2, priceLineVisible: false, lastValueVisible: false }) : null
    const bollDn = showBoll ? chart.addLineSeries({ color: '#a3e635', lineWidth: 1, lineStyle: 2, priceLineVisible: false, lastValueVisible: false }) : null

    let alive = true
    apiGet<Candle[]>(`/api/v5/market/candles?instId=${encodeURIComponent(instId)}&bar=${interval}&limit=240`)
      .then((bars) => {
        if (!alive || !bars.length) return
        if (viewMode === 'area') {
          ;(mainSeries as ISeriesApi<'Area'>).setData(bars.map((b) => ({ time: b.ts as UTCTimestamp, value: b.c })))
        } else {
          ;(mainSeries as ISeriesApi<'Candlestick'>).setData(
            bars.map((b) => ({ time: b.ts as UTCTimestamp, open: b.o, high: b.h, low: b.l, close: b.c }))
          )
        }
        volSeries.setData(
          bars.map((b) => ({
            time: b.ts as UTCTimestamp,
            value: b.vol,
            color: b.c >= b.o ? `${upColor}44` : `${downColor}44`,
          }))
        )
        if (ma7) ma7.setData(calcMA(bars, 7))
        if (ma25) ma25.setData(calcMA(bars, 25))
        if (ma99) ma99.setData(calcMA(bars, 99))
        if (ema12) ema12.setData(calcEMA(bars, 12))
        if (ema26) ema26.setData(calcEMA(bars, 26))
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
      const d = param.seriesData.get(mainSeries) as any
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
      mainSeriesRef.current = null
      volSeriesRef.current = null
      priceLinesRef.current = []
    }
  }, [instId, interval, viewMode, darkMode, asiaColors, showMA, showEMA, showBoll, priceDec, upColor, downColor])

  // Plot LIVE Position Entry, Liquidation, TP/SL & Open Order Price Lines RIGHT ON THE CHART (OKX Pro signature!)
  useEffect(() => {
    const series = mainSeriesRef.current
    if (!series || viewMode === 'depth') return

    for (const pl of priceLinesRef.current) {
      try {
        series.removePriceLine(pl)
      } catch {}
    }
    priceLinesRef.current = []

    const instPositions = positions.filter((p) => p.instId === instId)
    for (const p of instPositions) {
      const col = p.posSide === 'long' ? upColor : downColor
      priceLinesRef.current.push(
        series.createPriceLine({
          price: p.avgPx,
          color: col,
          lineWidth: 1,
          lineStyle: LineStyle.Solid,
          axisLabelVisible: true,
          title: `${p.posSide.toUpperCase()} ${p.lever}x (${p.upl >= 0 ? '+' : ''}$${p.upl.toFixed(1)})`,
        })
      )
      if (p.liqPx > 0) {
        priceLinesRef.current.push(
          series.createPriceLine({
            price: p.liqPx,
            color: '#f59e0b',
            lineWidth: 1,
            lineStyle: LineStyle.Dashed,
            axisLabelVisible: true,
            title: 'LIQ',
          })
        )
      }
      if (p.tpTriggerPx && p.tpTriggerPx > 0) {
        priceLinesRef.current.push(
          series.createPriceLine({
            price: p.tpTriggerPx,
            color: '#00b865',
            lineWidth: 1,
            lineStyle: LineStyle.Dotted,
            axisLabelVisible: true,
            title: 'TP',
          })
        )
      }
      if (p.slTriggerPx && p.slTriggerPx > 0) {
        priceLinesRef.current.push(
          series.createPriceLine({
            price: p.slTriggerPx,
            color: '#f6465d',
            lineWidth: 1,
            lineStyle: LineStyle.Dotted,
            axisLabelVisible: true,
            title: 'SL',
          })
        )
      }
    }

    const instOrders = openOrders.filter((o) => o.instId === instId && (o.px > 0 || (o.triggerPx || 0) > 0))
    for (const o of instOrders.slice(0, 6)) {
      const px = o.px > 0 ? o.px : o.triggerPx || 0
      priceLinesRef.current.push(
        series.createPriceLine({
          price: px,
          color: o.side === 'buy' ? upColor : downColor,
          lineWidth: 1,
          lineStyle: LineStyle.LargeDashed,
          axisLabelVisible: true,
          title: `${o.side.toUpperCase()} ${o.sz}`,
        })
      )
    }
  }, [instId, positions, openOrders, viewMode, upColor, downColor])

  // Real-time WebSocket live trade updates latest candle tick-by-tick
  useEffect(() => {
    const off = exchangeWS.onMessage((msg) => {
      if (msg.arg.channel === 'trades' && msg.arg.instId === instId && mainSeriesRef.current && lastCandleRef.current) {
        const px = Number(msg.data?.px)
        const sz = Number(msg.data?.sz || 0)
        if (!px) return
        const secMap: Record<string, number> = {
          '1m': 60, '3m': 180, '5m': 300, '15m': 900, '30m': 1800, '1H': 3600, '4H': 14400, '1D': 86400, '1W': 604800,
        }
        const step = secMap[interval] || 900
        const bucket = Math.floor(Date.now() / 1000 / step) * step
        const cur = lastCandleRef.current
        const next: Candle =
          bucket > cur.ts
            ? { ts: bucket, o: cur.c, h: Math.max(cur.c, px), l: Math.min(cur.c, px), c: px, vol: sz }
            : { ts: cur.ts, o: cur.o, h: Math.max(cur.h, px), l: Math.min(cur.l, px), c: px, vol: cur.vol + sz }
        lastCandleRef.current = next
        if (viewMode === 'area') {
          ;(mainSeriesRef.current as ISeriesApi<'Area'>).update({ time: next.ts as UTCTimestamp, value: next.c })
        } else {
          ;(mainSeriesRef.current as ISeriesApi<'Candlestick'>).update({
            time: next.ts as UTCTimestamp,
            open: next.o,
            high: next.h,
            low: next.l,
            close: next.c,
          })
        }
        volSeriesRef.current?.update({
          time: next.ts as UTCTimestamp,
          value: next.vol,
          color: next.c >= next.o ? `${upColor}44` : `${downColor}44`,
        })
      }
    })
    return off
  }, [instId, interval, viewMode, upColor, downColor])

  return (
    <div className="flex flex-col h-full bg-[var(--bg-lv0)]">
      {/* Slim OKX Chart Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 border-b border-[var(--border-subtle)] text-[11px]">
        <div className="flex items-center gap-0.5 overflow-x-auto">
          {INTERVALS.map((iv) => (
            <button
              key={iv}
              onClick={() => {
                if (viewMode === 'depth') setViewMode('candle')
                setIntervalState(iv)
              }}
              className={`px-2 py-0.5 rounded font-semibold transition ${
                viewMode !== 'depth' && interval === iv
                  ? 'bg-white/15 text-[var(--text-primary)]'
                  : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {iv}
            </button>
          ))}
          <span className="mx-1.5 h-3 w-[1px] bg-[var(--border-strong)]" />
          <button onClick={() => setShowMA((v) => !v)} className={`px-1.5 py-0.5 rounded font-semibold ${showMA ? 'text-[#f5b841]' : 'text-[var(--text-tertiary)]'}`}>MA</button>
          <button onClick={() => setShowEMA((v) => !v)} className={`px-1.5 py-0.5 rounded font-semibold ${showEMA ? 'text-[#22d3ee]' : 'text-[var(--text-tertiary)]'}`}>EMA</button>
          <button onClick={() => setShowBoll((v) => !v)} className={`px-1.5 py-0.5 rounded font-semibold ${showBoll ? 'text-[#a3e635]' : 'text-[var(--text-tertiary)]'}`}>BOLL</button>
        </div>

        <div className="flex items-center gap-1">
          <button
            onClick={() => setViewMode('candle')}
            className={`px-2 py-0.5 rounded font-semibold ${viewMode === 'candle' ? 'bg-white/15 text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}
          >
            {t('K线', 'Candles')}
          </button>
          <button
            onClick={() => setViewMode('area')}
            className={`px-2 py-0.5 rounded font-semibold ${viewMode === 'area' ? 'bg-white/15 text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}
          >
            {t('分时', 'Line')}
          </button>
          <button
            onClick={() => setViewMode('depth')}
            className={`px-2 py-0.5 rounded font-semibold ${viewMode === 'depth' ? 'bg-white/15 text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}
          >
            {t('深度图', 'Depth')}
          </button>
        </div>
      </div>

      {/* OHLC Legend Strip */}
      {viewMode !== 'depth' && ohlcHover && (
        <div className="px-3 py-1 text-[11px] font-mono tabular-nums flex flex-wrap items-center gap-3 text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]/50">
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

      {/* Main Chart Body */}
      <div className="flex-1 min-h-[360px] relative">
        {viewMode !== 'depth' ? (
          <div ref={containerRef} className="w-full h-full min-h-[360px]" />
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
    return <div className="h-full flex items-center justify-center text-xs text-[var(--text-tertiary)]">Loading real global depth...</div>
  }
  const bids = [...book.bids].reverse()
  const asks = book.asks
  const maxTot = Math.max(bids[0]?.total || 1, asks[asks.length - 1]?.total || 1)
  const W = 820
  const H = 360
  const midX = W / 2

  const bidPts = bids
    .map((b, i) => {
      const x = (i / Math.max(1, bids.length - 1)) * (midX - 10)
      const y = H - 28 - (b.total / maxTot) * (H - 56)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  const askPts = asks
    .map((a, i) => {
      const x = midX + 10 + (i / Math.max(1, asks.length - 1)) * (midX - 10)
      const y = H - 28 - (a.total / maxTot) * (H - 56)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  return (
    <div className="w-full h-full p-3 flex flex-col justify-between bg-[var(--bg-lv0)]">
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full h-full">
        <defs>
          <linearGradient id="bidGrad2" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={upColor} stopOpacity="0.32" />
            <stop offset="100%" stopColor={upColor} stopOpacity="0.02" />
          </linearGradient>
          <linearGradient id="askGrad2" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={downColor} stopOpacity="0.32" />
            <stop offset="100%" stopColor={downColor} stopOpacity="0.02" />
          </linearGradient>
        </defs>
        <polygon points={`0,${H - 28} ${bidPts} ${midX - 10},${H - 28}`} fill="url(#bidGrad2)" />
        <polyline points={bidPts} fill="none" stroke={upColor} strokeWidth="2" />
        <polygon points={`${midX + 10},${H - 28} ${askPts} ${W},${H - 28}`} fill="url(#askGrad2)" />
        <polyline points={askPts} fill="none" stroke={downColor} strokeWidth="2" />
        <line x1={midX} y1="12" x2={midX} y2={H - 28} stroke="#333" strokeDasharray="3 3" />
        <text x={midX} y={H - 8} textAnchor="middle" fill="#a3a3a3" fontSize="12" fontFamily="monospace">
          Mid {book.midPx.toFixed(priceDec)} · Spread {book.spreadBps.toFixed(2)} bps
        </text>
      </svg>
    </div>
  )
}
