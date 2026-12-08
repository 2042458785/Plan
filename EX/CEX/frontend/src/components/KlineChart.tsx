import React, { useEffect, useRef, useState } from 'react'
import { createChart, IChartApi, IPriceLine, ISeriesApi, LineStyle, UTCTimestamp } from 'lightweight-charts'
import { Maximize2, Minimize2 } from 'lucide-react'
import { apiGet, exchangeWS } from '../services/api'
import { Candle, FundingHistoryPoint, LongShortPoint, Order, OrderBookSnapshot, Position } from '../types/exchange'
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

function calcMACD(candles: Candle[]) {
  const dif: { time: UTCTimestamp; value: number }[] = []
  const dea: { time: UTCTimestamp; value: number }[] = []
  const hist: { time: UTCTimestamp; value: number; color: string }[] = []
  if (candles.length < 26) return { dif, dea, hist }
  let ema12 = candles[0].c
  let ema26 = candles[0].c
  let deaVal = 0
  const k12 = 2 / 13
  const k26 = 2 / 27
  const k9 = 2 / 10
  for (let i = 0; i < candles.length; i++) {
    ema12 = i === 0 ? candles[i].c : candles[i].c * k12 + ema12 * (1 - k12)
    ema26 = i === 0 ? candles[i].c : candles[i].c * k26 + ema26 * (1 - k26)
    const d = ema12 - ema26
    deaVal = i === 0 ? d : d * k9 + deaVal * (1 - k9)
    const h = (d - deaVal) * 2
    if (i >= 25) {
      const ts = candles[i].ts as UTCTimestamp
      dif.push({ time: ts, value: d })
      dea.push({ time: ts, value: deaVal })
      hist.push({ time: ts, value: h, color: h >= 0 ? 'rgba(0,184,101,0.65)' : 'rgba(246,70,93,0.65)' })
    }
  }
  return { dif, dea, hist }
}

function calcRSI(candles: Candle[], period = 14) {
  const out: { time: UTCTimestamp; value: number }[] = []
  if (candles.length <= period) return out
  let avgGain = 0
  let avgLoss = 0
  for (let i = 1; i <= period; i++) {
    const chg = candles[i].c - candles[i - 1].c
    if (chg > 0) avgGain += chg
    else avgLoss -= chg
  }
  avgGain /= period
  avgLoss /= period
  for (let i = period; i < candles.length; i++) {
    if (i > period) {
      const chg = candles[i].c - candles[i - 1].c
      avgGain = (avgGain * (period - 1) + Math.max(0, chg)) / period
      avgLoss = (avgLoss * (period - 1) + Math.max(0, -chg)) / period
    }
    const rs = avgLoss === 0 ? 100 : avgGain / avgLoss
    out.push({ time: candles[i].ts as UTCTimestamp, value: 100 - 100 / (1 + rs) })
  }
  return out
}

function calcKDJ(candles: Candle[], period = 9) {
  const kArr: { time: UTCTimestamp; value: number }[] = []
  const dArr: { time: UTCTimestamp; value: number }[] = []
  const jArr: { time: UTCTimestamp; value: number }[] = []
  let K = 50
  let D = 50
  for (let i = period - 1; i < candles.length; i++) {
    let low = Infinity
    let high = -Infinity
    for (let j = i - period + 1; j <= i; j++) {
      if (candles[j].l < low) low = candles[j].l
      if (candles[j].h > high) high = candles[j].h
    }
    const rsv = high === low ? 50 : ((candles[i].c - low) / (high - low)) * 100
    K = (2 / 3) * K + (1 / 3) * rsv
    D = (2 / 3) * D + (1 / 3) * K
    const J = 3 * K - 2 * D
    const ts = candles[i].ts as UTCTimestamp
    kArr.push({ time: ts, value: K })
    dArr.push({ time: ts, value: D })
    jArr.push({ time: ts, value: J })
  }
  return { kArr, dArr, jArr }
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
  const subContainerRef = useRef<HTMLDivElement | null>(null)
  const chartRef = useRef<IChartApi | null>(null)
  const subChartRef = useRef<IChartApi | null>(null)
  const mainSeriesRef = useRef<ISeriesApi<'Candlestick'> | ISeriesApi<'Area'> | null>(null)
  const volSeriesRef = useRef<ISeriesApi<'Histogram'> | null>(null)
  const priceLinesRef = useRef<IPriceLine[]>([])
  const lastCandleRef = useRef<Candle | null>(null)

  const [interval, setIntervalState] = useState<string>('15m')
  const [viewMode, setViewMode] = useState<'candle' | 'area' | 'depth' | 'bigdata'>('candle')
  const [showMA, setShowMA] = useState<boolean>(true)
  const [showEMA, setShowEMA] = useState<boolean>(false)
  const [showBoll, setShowBoll] = useState<boolean>(false)
  const [subInd, setSubInd] = useState<'none' | 'MACD' | 'RSI' | 'KDJ'>('MACD')
  const [fullscreen, setFullscreen] = useState<boolean>(false)
  const [ohlcHover, setOhlcHover] = useState<Candle | null>(null)

  // Real OKX Big Data states
  const [fundingHist, setFundingHist] = useState<FundingHistoryPoint[]>([])
  const [lsRatio, setLsRatio] = useState<LongShortPoint[]>([])

  const upColor = asiaColors ? '#f6465d' : '#00b865'
  const downColor = asiaColors ? '#00b865' : '#f6465d'

  useEffect(() => {
    if (viewMode !== 'bigdata') return
    const baseCcy = instId.split('-')[0] || 'BTC'
    Promise.all([
      apiGet<FundingHistoryPoint[]>(`/api/v5/public/funding-history?instId=${encodeURIComponent(instId)}`),
      apiGet<LongShortPoint[]>(`/api/v5/public/long-short-ratio?ccy=${encodeURIComponent(baseCcy)}`),
    ])
      .then(([fh, ls]) => {
        setFundingHist(fh)
        setLsRatio(ls)
      })
      .catch(() => {})
  }, [viewMode, instId])

  useEffect(() => {
    if (viewMode === 'depth' || viewMode === 'bigdata' || !containerRef.current) return

    const el = containerRef.current
    const chart = createChart(el, {
      width: el.clientWidth,
      height: el.clientHeight || 340,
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

    // Synchronized Lower Sub-Pane (MACD / RSI / KDJ)
    let subChart: IChartApi | null = null
    if (subInd !== 'none' && subContainerRef.current) {
      const sel = subContainerRef.current
      subChart = createChart(sel, {
        width: sel.clientWidth,
        height: sel.clientHeight || 105,
        layout: {
          background: { color: darkMode ? '#0b0b0b' : '#ffffff' },
          textColor: darkMode ? '#6b6b6b' : '#555555',
          fontSize: 10,
        },
        grid: {
          vertLines: { color: darkMode ? '#141414' : '#f1f3f5' },
          horzLines: { color: darkMode ? '#141414' : '#f1f3f5' },
        },
        rightPriceScale: { borderColor: darkMode ? '#1f1f1f' : '#e5e7eb' },
        timeScale: { visible: false },
      })
      subChartRef.current = subChart

      chart.timeScale().subscribeVisibleLogicalRangeChange((range) => {
        if (range && subChart) {
          subChart.timeScale().setVisibleLogicalRange(range)
        }
      })
    }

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

        if (subChart) {
          if (subInd === 'MACD') {
            const m = calcMACD(bars)
            subChart.addHistogramSeries({ priceLineVisible: false }).setData(m.hist)
            subChart.addLineSeries({ color: '#f5b841', lineWidth: 1, priceLineVisible: false }).setData(m.dif)
            subChart.addLineSeries({ color: '#c084fc', lineWidth: 1, priceLineVisible: false }).setData(m.dea)
          } else if (subInd === 'RSI') {
            const r = calcRSI(bars, 14)
            const s = subChart.addLineSeries({ color: '#38bdf8', lineWidth: 2, priceLineVisible: false })
            s.setData(r)
            s.createPriceLine({ price: 70, color: '#f6465d', lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: false, title: '' })
            s.createPriceLine({ price: 30, color: '#00b865', lineWidth: 1, lineStyle: LineStyle.Dashed, axisLabelVisible: false, title: '' })
          } else if (subInd === 'KDJ') {
            const kdj = calcKDJ(bars, 9)
            subChart.addLineSeries({ color: '#f5b841', lineWidth: 1, priceLineVisible: false }).setData(kdj.kArr)
            subChart.addLineSeries({ color: '#38bdf8', lineWidth: 1, priceLineVisible: false }).setData(kdj.dArr)
            subChart.addLineSeries({ color: '#c084fc', lineWidth: 1, priceLineVisible: false }).setData(kdj.jArr)
          }
          subChart.timeScale().fitContent()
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
      if (subChart && subContainerRef.current && subContainerRef.current.clientWidth > 0) {
        subChart.applyOptions({ width: subContainerRef.current.clientWidth, height: subContainerRef.current.clientHeight || 105 })
      }
    })
    ro.observe(el)

    return () => {
      alive = false
      ro.disconnect()
      chart.remove()
      subChart?.remove()
      chartRef.current = null
      subChartRef.current = null
      mainSeriesRef.current = null
      volSeriesRef.current = null
      priceLinesRef.current = []
    }
  }, [instId, interval, viewMode, darkMode, asiaColors, showMA, showEMA, showBoll, subInd, fullscreen, priceDec, upColor, downColor])

  // Live Position Entry, Liquidation, TP/SL & Open Limit Order lines plotted directly on chart
  useEffect(() => {
    const series = mainSeriesRef.current
    if (!series || viewMode === 'depth' || viewMode === 'bigdata') return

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
          series.createPriceLine({ price: p.tpTriggerPx, color: '#00b865', lineWidth: 1, lineStyle: LineStyle.Dotted, axisLabelVisible: true, title: 'TP' })
        )
      }
      if (p.slTriggerPx && p.slTriggerPx > 0) {
        priceLinesRef.current.push(
          series.createPriceLine({ price: p.slTriggerPx, color: '#f6465d', lineWidth: 1, lineStyle: LineStyle.Dotted, axisLabelVisible: true, title: 'SL' })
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

  // Real-time live tick updates on active candle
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
    <div
      className={`flex flex-col bg-[var(--bg-lv0)] ${
        fullscreen ? 'fixed inset-0 z-50 h-screen w-screen' : 'h-full'
      }`}
    >
      {/* Slim OKX Chart Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 border-b border-[var(--border-subtle)] text-[11px]">
        <div className="flex items-center gap-0.5 overflow-x-auto">
          {INTERVALS.map((iv) => (
            <button
              key={iv}
              onClick={() => {
                if (viewMode === 'depth' || viewMode === 'bigdata') setViewMode('candle')
                setIntervalState(iv)
              }}
              className={`px-2 py-0.5 rounded font-semibold transition ${
                (viewMode === 'candle' || viewMode === 'area') && interval === iv
                  ? 'bg-white/15 text-[var(--text-primary)]'
                  : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {iv}
            </button>
          ))}
          <span className="mx-1 h-3 w-[1px] bg-[var(--border-strong)]" />
          <button onClick={() => setShowMA((v) => !v)} className={`px-1.5 py-0.5 rounded font-semibold ${showMA ? 'text-[#f5b841]' : 'text-[var(--text-tertiary)]'}`}>MA</button>
          <button onClick={() => setShowEMA((v) => !v)} className={`px-1.5 py-0.5 rounded font-semibold ${showEMA ? 'text-[#22d3ee]' : 'text-[var(--text-tertiary)]'}`}>EMA</button>
          <button onClick={() => setShowBoll((v) => !v)} className={`px-1.5 py-0.5 rounded font-semibold ${showBoll ? 'text-[#a3e635]' : 'text-[var(--text-tertiary)]'}`}>BOLL</button>
          <span className="mx-1 h-3 w-[1px] bg-[var(--border-strong)]" />
          {(['MACD', 'RSI', 'KDJ'] as const).map((ind) => (
            <button
              key={ind}
              onClick={() => setSubInd(subInd === ind ? 'none' : ind)}
              className={`px-1.5 py-0.5 rounded font-semibold ${subInd === ind ? 'bg-white/15 text-white' : 'text-[var(--text-tertiary)] hover:text-white'}`}
            >
              {ind}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-1">
          {(
            [
              { id: 'candle', label: t('K线', 'Candles') },
              { id: 'area', label: t('分时', 'Line') },
              { id: 'depth', label: t('深度图', 'Depth') },
              { id: 'bigdata', label: t('合约大数据', 'Big Data') },
            ] as const
          ).map((vm) => (
            <button
              key={vm.id}
              onClick={() => setViewMode(vm.id)}
              className={`px-2 py-0.5 rounded font-semibold ${viewMode === vm.id ? 'bg-white/15 text-[var(--text-primary)]' : 'text-[var(--text-tertiary)] hover:text-white'}`}
            >
              {vm.label}
            </button>
          ))}
          <button
            onClick={() => setFullscreen((f) => !f)}
            className="p-1 rounded hover:bg-white/10 text-[var(--text-secondary)] ml-1"
            title={t('全屏 K 线', 'Toggle Fullscreen')}
          >
            {fullscreen ? <Minimize2 className="w-3.5 h-3.5" /> : <Maximize2 className="w-3.5 h-3.5" />}
          </button>
        </div>
      </div>

      {/* OHLC Legend Strip */}
      {(viewMode === 'candle' || viewMode === 'area') && ohlcHover && (
        <div className="px-3 py-1 text-[11px] font-mono tabular-nums flex flex-wrap items-center gap-3 text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]/50">
          <span>O <b className="text-[var(--text-primary)]">{ohlcHover.o.toFixed(priceDec)}</b></span>
          <span>H <b className="text-up">{ohlcHover.h.toFixed(priceDec)}</b></span>
          <span>L <b className="text-down">{ohlcHover.l.toFixed(priceDec)}</b></span>
          <span>C <b className={ohlcHover.c >= ohlcHover.o ? 'text-up' : 'text-down'}>{ohlcHover.c.toFixed(priceDec)}</b></span>
          {subInd !== 'none' && <span className="text-white/70">副图: {subInd}</span>}
        </div>
      )}

      {/* Main Chart / Depth / OKX Real Big Data */}
      {viewMode === 'depth' ? (
        <div className="flex-1 min-h-[340px]">
          <DepthChartSVG book={book} upColor={upColor} downColor={downColor} priceDec={priceDec} />
        </div>
      ) : viewMode === 'bigdata' ? (
        <div className="flex-1 overflow-y-auto p-4 grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="okx-card rounded-xl p-4 space-y-2">
            <div className="flex justify-between text-xs font-bold">
              <span>{t('OKX 实盘历史资金费率 (近 24 期)', 'Live OKX Historical Funding Rates')}</span>
              <span className="font-mono text-[var(--text-tertiary)]">{instId}</span>
            </div>
            <div className="h-52 flex items-end gap-1 pt-4">
              {fundingHist.slice(-24).map((fp, i) => {
                const maxAbs = Math.max(...fundingHist.map((x) => Math.abs(x.fundingRate)), 0.0002)
                const h = Math.max(8, (Math.abs(fp.fundingRate) / maxAbs) * 100)
                return (
                  <div key={i} className="flex-1 flex flex-col items-center justify-end h-full group relative">
                    <div
                      style={{ height: `${h}%` }}
                      className={`w-full rounded-t ${fp.fundingRate >= 0 ? 'bg-up/80' : 'bg-down/80'}`}
                      title={`${new Date(fp.ts).toLocaleString()}: ${(fp.fundingRate * 100).toFixed(4)}%`}
                    />
                  </div>
                )
              })}
            </div>
            <div className="flex justify-between text-[10px] text-[var(--text-tertiary)] font-mono">
              <span>{fundingHist[0] ? new Date(fundingHist[0].ts).toLocaleDateString() : ''}</span>
              <span>Latest: {fundingHist.length ? `${(fundingHist[fundingHist.length - 1].fundingRate * 100).toFixed(4)}%` : '--'}</span>
            </div>
          </div>

          <div className="okx-card rounded-xl p-4 space-y-2">
            <div className="flex justify-between text-xs font-bold">
              <span>{t('OKX 实盘多空持仓人数比 (1H)', 'Live OKX Long/Short Account Ratio (1H)')}</span>
              <span className="font-mono text-up">
                {lsRatio.length ? `${lsRatio[lsRatio.length - 1].ratio.toFixed(2)}` : '--'}
              </span>
            </div>
            <div className="h-52 flex items-end gap-1 pt-4">
              {lsRatio.slice(-24).map((pt, i) => {
                const maxR = Math.max(...lsRatio.map((x) => x.ratio), 2.5)
                const h = Math.max(10, (pt.ratio / maxR) * 100)
                return (
                  <div key={i} className="flex-1 flex flex-col items-center justify-end h-full">
                    <div
                      style={{ height: `${h}%` }}
                      className={`w-full rounded-t ${pt.ratio >= 1 ? 'bg-[#38bdf8]/80' : 'bg-amber-400/80'}`}
                      title={`${new Date(pt.ts).toLocaleTimeString()}: ${pt.ratio.toFixed(2)}`}
                    />
                  </div>
                )
              })}
            </div>
            <div className="flex justify-between text-[10px] text-[var(--text-tertiary)] font-mono">
              <span>Ratio &gt; 1 = {t('多头人数占优', 'Longs Dominant')}</span>
              <span>Source: OKX Rubik Stat API</span>
            </div>
          </div>
        </div>
      ) : (
        <div className="flex-1 flex flex-col min-h-0">
          <div ref={containerRef} className="flex-1 min-h-[250px] w-full" />
          {subInd !== 'none' && (
            <div className="h-[104px] border-t border-[var(--border-subtle)] relative">
              <span className="absolute left-2 top-1 z-10 text-[10px] font-mono text-[var(--text-tertiary)]">
                {subInd === 'MACD' ? 'MACD (12, 26, 9)' : subInd === 'RSI' ? 'RSI (14)' : 'KDJ (9, 3, 3)'}
              </span>
              <div ref={subContainerRef} className="w-full h-full" />
            </div>
          )}
        </div>
      )}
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
          <linearGradient id="bidGrad3" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={upColor} stopOpacity="0.32" />
            <stop offset="100%" stopColor={upColor} stopOpacity="0.02" />
          </linearGradient>
          <linearGradient id="askGrad3" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={downColor} stopOpacity="0.32" />
            <stop offset="100%" stopColor={downColor} stopOpacity="0.02" />
          </linearGradient>
        </defs>
        <polygon points={`0,${H - 28} ${bidPts} ${midX - 10},${H - 28}`} fill="url(#bidGrad3)" />
        <polyline points={bidPts} fill="none" stroke={upColor} strokeWidth="2" />
        <polygon points={`${midX + 10},${H - 28} ${askPts} ${W},${H - 28}`} fill="url(#askGrad3)" />
        <polyline points={askPts} fill="none" stroke={downColor} strokeWidth="2" />
        <line x1={midX} y1="12" x2={midX} y2={H - 28} stroke="#333" strokeDasharray="3 3" />
        <text x={midX} y={H - 8} textAnchor="middle" fill="#a3a3a3" fontSize="12" fontFamily="monospace">
          Mid {book.midPx.toFixed(priceDec)} · Spread {book.spreadBps.toFixed(2)} bps
        </text>
      </svg>
    </div>
  )
}
