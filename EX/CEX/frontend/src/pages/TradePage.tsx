import React, { useCallback, useEffect, useMemo, useState } from 'react'
import {
  ArrowLeftRight,
  Bell,
  Calculator,
  ChevronDown,
  Search,
  Share2,
  ShieldCheck,
  Star,
  Trash2,
  X,
} from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiDelete, apiGet, apiPost, exchangeWS, fmtCompact, fmtPrice, fmtUSD } from '../services/api'
import { MarginBorrowRecord, Order, OrderBookSnapshot, Position, PriceAlert, TradeItem, TWAPJob } from '../types/exchange'
import { KlineChart } from '../components/KlineChart'
import { CoinIcon } from '../components/CoinIcon'
import { QRCodeSVG } from '../components/QRCodeSVG'

export const TradePage: React.FC = () => {
  const {
    selectedInst,
    openTrade,
    tickers,
    tickerList,
    overview,
    user,
    toggleFavorite,
    refreshAccount,
    notify,
    t,
  } = useExchange()

  const ticker = tickers[selectedInst] || tickerList[0]
  const instId = ticker?.instId || selectedInst
  const isDeriv = ticker ? ticker.instType !== 'SPOT' : true
  const priceDec = ticker?.priceDec ?? 2
  const sizeDec = ticker?.sizeDec ?? 4

  const [book, setBook] = useState<OrderBookSnapshot | null>(null)
  const [trades, setTrades] = useState<TradeItem[]>([])
  const [positions, setPositions] = useState<Position[]>([])
  const [pendingOrders, setPendingOrders] = useState<Order[]>([])
  const [historyOrders, setHistoryOrders] = useState<Order[]>([])
  const [userFills, setUserFills] = useState<TradeItem[]>([])
  const [twapJobs, setTwapJobs] = useState<TWAPJob[]>([])

  // Instrument Picker
  const [pickerOpen, setPickerOpen] = useState(false)
  const [pickerSearch, setPickerSearch] = useState('')
  const [pickerTab, setPickerTab] = useState<'ALL' | 'SPOT' | 'SWAP' | 'FUTURES' | 'PREMARKET'>('ALL')

  // Order Book controls
  const [bookTab, setBookTab] = useState<'book' | 'trades'>('book')
  const [bookMode, setBookMode] = useState<'both' | 'bids' | 'asks'>('both')
  const [precMult, setPrecMult] = useState<number>(1)

  // Order Form
  const [side, setSide] = useState<'buy' | 'sell'>('buy')
  const [marginMode, setMarginMode] = useState<'cross' | 'isolated'>('cross')
  const [leverage, setLeverage] = useState<number>(20)
  const [orderType, setOrderType] = useState<string>('limit')
  const [price, setPrice] = useState<string>('')
  const [size, setSize] = useState<string>('0.05')
  const [sliderPct, setSliderPct] = useState<number>(0)
  const [triggerPx, setTriggerPx] = useState<string>('')
  const [callbackRatio, setCallbackRatio] = useState<string>('1.5')
  const [visibleSz, setVisibleSz] = useState<string>('')
  const [twapSlices, setTwapSlices] = useState<string>('5')
  const [twapInterval, setTwapInterval] = useState<string>('5')
  const [enableTPSL, setEnableTPSL] = useState(false)
  const [tpPx, setTpPx] = useState('')
  const [slPx, setSlPx] = useState('')
  const [reduceOnly, setReduceOnly] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  // Modals: Leverage Slider, PnL Calculator, Position TP/SL
  const [levModalOpen, setLevModalOpen] = useState(false)
  const [calcOpen, setCalcOpen] = useState(false)
  const [calcEntry, setCalcEntry] = useState('')
  const [calcExit, setCalcExit] = useState('')
  const [calcSize, setCalcSize] = useState('0.5')
  const [calcLev, setCalcLev] = useState(20)
  const [calcSide, setCalcSide] = useState<'long' | 'short'>('long')

  const [bottomTab, setBottomTab] = useState<'positions' | 'pending' | 'twap' | 'fills' | 'history' | 'assets'>('positions')
  const [tpslPos, setTpslPos] = useState<Position | null>(null)
  const [modalTp, setModalTp] = useState('')
  const [modalSl, setModalSl] = useState('')

  // v3.0: Price Alerts, Spot Margin Borrow/Repay, Limit Close, and OKX PnL Share Poster
  const [alerts, setAlerts] = useState<PriceAlert[]>([])
  const [alertModalOpen, setAlertModalOpen] = useState(false)
  const [alertPx, setAlertPx] = useState('')
  const [alertNote, setAlertNote] = useState('')

  const [marginModalOpen, setMarginModalOpen] = useState(false)
  const [marginLoans, setMarginLoans] = useState<MarginBorrowRecord[]>([])
  const [marginCcy, setMarginCcy] = useState('USDT')
  const [marginAmt, setMarginAmt] = useState('2000')

  const [sharePos, setSharePos] = useState<Position | null>(null)
  const [limitClosePos, setLimitClosePos] = useState<Position | null>(null)
  const [limitClosePx, setLimitClosePx] = useState('')

  const loadAlertsAndMargin = useCallback(async () => {
    try {
      const [al, ml] = await Promise.all([
        apiGet<PriceAlert[]>('/api/v5/alerts'),
        apiGet<MarginBorrowRecord[]>('/api/v5/margin/liabilities'),
      ])
      setAlerts(al)
      setMarginLoans(ml)
    } catch {}
  }, [])

  useEffect(() => {
    loadAlertsAndMargin()
  }, [loadAlertsAndMargin])

  const createAlert = async () => {
    try {
      await apiPost('/api/v5/alerts', {
        instId,
        targetPx: parseFloat(alertPx) || ticker?.last || 0,
        note: alertNote,
      })
      notify(t(`价格预警已创建：${instId} @ $${alertPx}`, `Price alert set for ${instId}`))
      setAlertNote('')
      await loadAlertsAndMargin()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const removeAlert = async (alertId: string) => {
    await apiDelete(`/api/v5/alerts?alertId=${alertId}`).catch(() => {})
    await loadAlertsAndMargin()
  }

  const borrowMargin = async () => {
    try {
      await apiPost('/api/v5/margin/borrow', { ccy: marginCcy, amt: parseFloat(marginAmt) || 0 })
      notify(t(`杠杆借币成功：+${marginAmt} ${marginCcy} 已入账交易账户`, `Borrowed ${marginAmt} ${marginCcy}`))
      await Promise.all([loadAlertsAndMargin(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const repayMargin = async (loanId: string) => {
    try {
      await apiPost('/api/v5/margin/repay', { loanId })
      notify(t('杠杆负债已还清', 'Margin liability repaid'))
      await Promise.all([loadAlertsAndMargin(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const submitLimitClose = async () => {
    if (!limitClosePos) return
    const px = parseFloat(limitClosePx)
    if (!px || px <= 0) return
    try {
      await apiPost('/api/v5/trade/order', {
        instId: limitClosePos.instId,
        side: limitClosePos.posSide === 'long' ? 'sell' : 'buy',
        posSide: limitClosePos.posSide,
        tdMode: limitClosePos.mgnMode,
        ordType: 'limit',
        px,
        sz: limitClosePos.pos,
        lever: limitClosePos.lever,
        reduceOnly: true,
      })
      notify(t(`限价平仓挂单已提交：${limitClosePos.instId} @ $${px}`, `Limit close placed @ $${px}`))
      setLimitClosePos(null)
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const baseTick = Math.pow(10, -priceDec)
  const precisionVal = baseTick * precMult

  useEffect(() => {
    if (ticker?.last) {
      setPrice(ticker.last.toFixed(priceDec))
      setCalcEntry(ticker.last.toFixed(priceDec))
      setCalcExit((ticker.last * 1.05).toFixed(priceDec))
      setPrecMult(1)
      if (leverage > ticker.lever) {
        setLeverage(Math.min(10, ticker.lever))
      }
    }
  }, [instId])

  const loadUserTradeData = useCallback(async () => {
    try {
      const [pos, pend, hist, fills, twaps] = await Promise.all([
        apiGet<Position[]>('/api/v5/account/positions'),
        apiGet<Order[]>('/api/v5/trade/orders-pending'),
        apiGet<Order[]>('/api/v5/trade/orders-history'),
        apiGet<TradeItem[]>('/api/v5/trade/fills'),
        apiGet<TWAPJob[]>('/api/v5/trade/twap-orders'),
      ])
      setPositions(pos)
      setPendingOrders(pend)
      setHistoryOrders(hist)
      setUserFills(fills)
      setTwapJobs(twaps)
    } catch {}
  }, [])

  const fetchBookWithPrec = useCallback(() => {
    apiGet<OrderBookSnapshot>(
      `/api/v5/market/books?instId=${encodeURIComponent(instId)}&sz=18&precision=${precisionVal}`
    )
      .then(setBook)
      .catch(() => {})
  }, [instId, precisionVal])

  useEffect(() => {
    let active = true
    fetchBookWithPrec()
    apiGet<TradeItem[]>(`/api/v5/market/trades?instId=${encodeURIComponent(instId)}&limit=40`)
      .then((tr) => active && setTrades(tr))
      .catch(() => {})

    loadUserTradeData()

    exchangeWS.subscribe('books', instId)
    exchangeWS.subscribe('trades', instId)
    exchangeWS.subscribe('orders', instId)

    const off = exchangeWS.onMessage((msg) => {
      if (msg.arg.instId !== instId) return
      if (msg.arg.channel === 'books' && precMult === 1) {
        setBook(msg.data)
      } else if (msg.arg.channel === 'trades') {
        setTrades((prev) => [msg.data, ...prev.slice(0, 44)])
      } else if (msg.arg.channel === 'orders') {
        loadUserTradeData()
        refreshAccount()
      }
    })

    const timer = window.setInterval(() => {
      loadUserTradeData()
      if (precMult > 1) fetchBookWithPrec()
    }, 3000)

    return () => {
      active = false
      off()
      exchangeWS.unsubscribe('books', instId)
      exchangeWS.unsubscribe('trades', instId)
      window.clearInterval(timer)
    }
  }, [instId, precMult, fetchBookWithPrec, loadUserTradeData, refreshAccount])

  // Funding Countdown
  const [fundingCountdown, setFundingCountdown] = useState('04:00:00')
  useEffect(() => {
    const update = () => {
      const target = ticker?.nextFundingTime || Date.now() + 3600_000
      const diff = Math.max(0, Math.floor((target - Date.now()) / 1000))
      const h = String(Math.floor(diff / 3600)).padStart(2, '0')
      const m = String(Math.floor((diff % 3600) / 60)).padStart(2, '0')
      const s = String(diff % 60).padStart(2, '0')
      setFundingCountdown(`${h}:${m}:${s}`)
    }
    update()
    const iv = window.setInterval(update, 1000)
    return () => window.clearInterval(iv)
  }, [ticker?.nextFundingTime])

  const availQuote = useMemo(() => {
    const b = overview?.balances.find((x) => x.bucket === 'trading' && x.ccy === (ticker?.quoteCcy || 'USDT'))
    return b?.availBal || 0
  }, [overview, ticker?.quoteCcy])

  const availBase = useMemo(() => {
    const b = overview?.balances.find((x) => x.bucket === 'trading' && x.ccy === (ticker?.baseCcy || 'BTC'))
    return b?.availBal || 0
  }, [overview, ticker?.baseCcy])

  const effectivePx = orderType === 'market' || orderType === 'twap' ? ticker?.last || 0 : parseFloat(price) || ticker?.last || 0
  const qtyNum = parseFloat(size) || 0
  const estNotional = effectivePx * qtyNum
  const estMargin = isDeriv ? estNotional / Math.max(1, leverage) : estNotional
  const estLiqPx = useMemo(() => {
    if (!isDeriv || effectivePx <= 0) return 0
    const mmr = 0.005
    return side === 'buy'
      ? Math.max(0, effectivePx * (1 - 1 / leverage + mmr))
      : effectivePx * (1 + 1 / leverage - mmr)
  }, [isDeriv, effectivePx, leverage, side])

  const applyPercent = (pct: number) => {
    setSliderPct(pct)
    if (effectivePx <= 0) return
    if (isDeriv) {
      const maxNotional = availQuote * 0.96 * leverage * (pct / 100)
      setSize((maxNotional / effectivePx).toFixed(Math.max(2, sizeDec)))
    } else if (side === 'buy') {
      const spend = availQuote * 0.98 * (pct / 100)
      setSize((spend / effectivePx).toFixed(Math.max(3, sizeDec)))
    } else {
      setSize((availBase * (pct / 100)).toFixed(Math.max(3, sizeDec)))
    }
  }

  const handleSubmitOrder = async () => {
    if (qtyNum <= 0) {
      notify(t('请输入有效的委托数量', 'Enter a valid order size'), 'error')
      return
    }
    setSubmitting(true)
    try {
      const body: Record<string, any> = {
        instId,
        side,
        posSide: isDeriv ? (side === 'buy' ? 'long' : 'short') : 'net',
        tdMode: isDeriv ? marginMode : 'cash',
        ordType: orderType,
        px: orderType === 'market' || orderType === 'twap' ? 0 : parseFloat(price) || ticker?.last || 0,
        sz: qtyNum,
        lever: isDeriv ? leverage : 1,
        reduceOnly,
      }
      if (orderType === 'trigger') {
        const tp = parseFloat(triggerPx) || ticker?.last || 0
        body.triggerPx = tp
        body.triggerDir = tp >= (ticker?.last || 0) ? 'gte' : 'lte'
      }
      if (orderType === 'trailing_stop') body.callbackRatio = (parseFloat(callbackRatio) || 1.5) / 100
      if (orderType === 'iceberg') body.visibleSz = parseFloat(visibleSz) || qtyNum * 0.25
      if (orderType === 'twap') {
        body.twapSlices = parseInt(twapSlices, 10) || 5
        body.twapIntervalSec = parseInt(twapInterval, 10) || 5
      }
      if (enableTPSL) {
        if (parseFloat(tpPx) > 0) body.tpTriggerPx = parseFloat(tpPx)
        if (parseFloat(slPx) > 0) body.slTriggerPx = parseFloat(slPx)
      }

      const res = await apiPost<{ order: Order; twap?: TWAPJob }>('/api/v5/trade/order', body)
      if (res.twap) {
        notify(t(`TWAP 拆单任务已启动：共 ${res.twap.slices} 笔，每 ${res.twap.intervalSec}s 执行一笔`, `TWAP started: ${res.twap.slices} slices`))
        setBottomTab('twap')
      } else {
        notify(
          t(
            `委托已提交：${instId} ${side === 'buy' ? '买入/开多' : '卖出/开空'} ${qtyNum} (${res.order.state})`,
            `Order ${res.order.state}: ${side.toUpperCase()} ${qtyNum} ${instId}`
          )
        )
      }
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    } finally {
      setSubmitting(false)
    }
  }

  const handleCancelOrder = async (ord: Order) => {
    try {
      await apiPost('/api/v5/trade/cancel-order', { instId: ord.instId, ordId: ord.ordId })
      notify(t('挂单已撤销，冻结资金已退回', 'Order canceled & funds unlocked'), 'info')
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleCancelAll = async () => {
    try {
      const r = await apiPost<{ canceled: number }>('/api/v5/trade/cancel-all', { instId })
      notify(t(`已撤销 ${r.canceled} 笔委托`, `Canceled ${r.canceled} orders`), 'info')
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleCancelTwap = async (twapId: string) => {
    try {
      await apiPost('/api/v5/trade/twap-cancel', { twapId })
      notify(t('TWAP 拆单任务已终止', 'TWAP job canceled'), 'info')
      await loadUserTradeData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleClosePosition = async (pos: Position, ratio = 1) => {
    try {
      await apiPost('/api/v5/trade/close-position', { instId: pos.instId, posSide: pos.posSide, ratio })
      notify(t(`已市价平仓 ${pos.instId} (${Math.round(ratio * 100)}%)`, `Closed ${Math.round(ratio * 100)}% of ${pos.instId}`))
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleReversePosition = async (pos: Position) => {
    try {
      await apiPost('/api/v5/trade/reverse-position', { instId: pos.instId, posSide: pos.posSide })
      notify(t(`已一键反手：${pos.instId} ${pos.posSide === 'long' ? '多转空' : '空转多'}`, `Reversed ${pos.instId} position`))
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleAddMargin = async (pos: Position, delta: number) => {
    try {
      await apiPost('/api/v5/account/position-margin', { instId: pos.instId, posSide: pos.posSide, delta })
      notify(t(`已追加保证金 +$${delta}`, `Added $${delta} margin`))
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const savePositionTPSL = async () => {
    if (!tpslPos) return
    try {
      await apiPost('/api/v5/account/position-tpsl', {
        instId: tpslPos.instId,
        posSide: tpslPos.posSide,
        tpTriggerPx: parseFloat(modalTp) || 0,
        slTriggerPx: parseFloat(modalSl) || 0,
      })
      notify(t('仓位止盈止损线已同步至 K 线图', 'TP/SL updated & plotted on chart'))
      setTpslPos(null)
      await loadUserTradeData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  // Highlight resting user order price levels inside order book
  const myOrderPriceSet = useMemo(() => {
    const s = new Set<string>()
    pendingOrders
      .filter((o) => o.instId === instId && o.px > 0)
      .forEach((o) => s.add(o.px.toFixed(priceDec)))
    return s
  }, [pendingOrders, instId, priceDec])

  const pickerFiltered = tickerList.filter((tk) => {
    if (pickerTab !== 'ALL' && tk.instType !== pickerTab) return false
    if (pickerSearch) {
      const q = pickerSearch.toLowerCase()
      return tk.instId.toLowerCase().includes(q) || tk.name.toLowerCase().includes(q)
    }
    return true
  })

  const up = (ticker?.changePct24h ?? 0) >= 0
  const maxBookTotal = Math.max(
    book?.asks[book.asks.length - 1]?.total || 1,
    book?.bids[book.bids.length - 1]?.total || 1
  )

  // Calculator math
  const cEntry = parseFloat(calcEntry) || 0
  const cExit = parseFloat(calcExit) || 0
  const cSz = parseFloat(calcSize) || 0
  const cInitMargin = cEntry > 0 ? (cEntry * cSz) / Math.max(1, calcLev) : 0
  const cPnl = calcSide === 'long' ? (cExit - cEntry) * cSz : (cEntry - cExit) * cSz
  const cRoe = cInitMargin > 0 ? (cPnl / cInitMargin) * 100 : 0
  const cLiq =
    cEntry > 0
      ? calcSide === 'long'
        ? Math.max(0, cEntry * (1 - 1 / calcLev + 0.005))
        : cEntry * (1 + 1 / calcLev - 0.005)
      : 0

  const askCount = bookMode === 'asks' ? 22 : bookMode === 'bids' ? 0 : 11
  const bidCount = bookMode === 'bids' ? 22 : bookMode === 'asks' ? 0 : 11

  return (
    <div className="w-full max-w-full overflow-x-hidden min-h-[calc(100vh-52px)] bg-[var(--border-subtle)] flex flex-col gap-[1px] pb-16 lg:pb-0">
      {/* Edge-to-Edge Instrument Ticker Strip */}
      <div className="bg-[var(--bg-lv1)] px-3 py-2 flex flex-wrap items-center justify-between gap-4 relative">
        <div className="flex items-center gap-3">
          <div className="relative">
            <button
              onClick={() => setPickerOpen((v) => !v)}
              className="flex items-center gap-2 pr-2 py-1 rounded-lg hover:bg-white/5 transition"
            >
              <CoinIcon ccy={ticker?.baseCcy || 'BTC'} size={24} />
              <div className="text-left">
                <div className="flex items-center gap-1.5 leading-none">
                  <span className="font-black text-[15px] tracking-tight">{instId}</span>
                  <ChevronDown className="w-3.5 h-3.5 text-[var(--text-tertiary)]" />
                </div>
                <div className="text-[10px] text-[var(--text-tertiary)] mt-0.5">
                  {ticker?.name} · {ticker?.instType}
                </div>
              </div>
            </button>

            {pickerOpen && (
              <div className="absolute left-0 top-12 z-50 w-[min(360px,calc(100vw-24px))] sm:w-[420px] okx-panel rounded-xl shadow-2xl p-3 border border-[var(--border-strong)]">
                <div className="flex items-center gap-2 mb-2">
                  <div className="relative flex-1">
                    <Search className="w-3.5 h-3.5 text-[var(--text-tertiary)] absolute left-2.5 top-2" />
                    <input
                      autoFocus
                      value={pickerSearch}
                      onChange={(e) => setPickerSearch(e.target.value)}
                      placeholder={t('搜索币种或合约...', 'Search pair...')}
                      className="okx-input w-full pl-8 pr-2 py-1.5 rounded-lg text-xs"
                    />
                  </div>
                  <button onClick={() => setPickerOpen(false)} className="p-1 text-[var(--text-tertiary)] hover:text-white">
                    <X className="w-4 h-4" />
                  </button>
                </div>
                <div className="flex gap-1 mb-2 text-[11px]">
                  {(['ALL', 'SPOT', 'SWAP', 'FUTURES', 'PREMARKET'] as const).map((tb) => (
                    <button
                      key={tb}
                      onClick={() => setPickerTab(tb)}
                      className={`px-2.5 py-0.5 rounded font-semibold ${
                        pickerTab === tb ? 'bg-white text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)]'
                      }`}
                    >
                      {tb}
                    </button>
                  ))}
                </div>
                <div className="max-h-72 overflow-y-auto divide-y divide-[var(--border-subtle)]/40">
                  {pickerFiltered.map((tk) => (
                    <button
                      key={tk.instId}
                      onClick={() => {
                        openTrade(tk.instId)
                        setPickerOpen(false)
                      }}
                      className="w-full py-2 px-1.5 flex items-center justify-between hover:bg-white/5 text-xs"
                    >
                      <div className="flex items-center gap-2">
                        <CoinIcon ccy={tk.baseCcy} size={20} />
                        <div className="text-left">
                          <div className="font-bold">{tk.instId}</div>
                          <div className="text-[10px] text-[var(--text-tertiary)]">{tk.name} · {tk.lever}x</div>
                        </div>
                      </div>
                      <div className="text-right font-mono tabular-nums">
                        <div className="font-semibold">${fmtPrice(tk.last, tk.priceDec)}</div>
                        <div className={tk.changePct24h >= 0 ? 'text-up' : 'text-down'}>
                          {tk.changePct24h >= 0 ? '+' : ''}{tk.changePct24h.toFixed(2)}%
                        </div>
                      </div>
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          <button onClick={() => toggleFavorite(instId)} className="text-[var(--text-tertiary)] hover:text-amber-400">
            <Star className={`w-4 h-4 ${user?.favorites?.includes(instId) ? 'fill-amber-400 text-amber-400' : ''}`} />
          </button>

          <button
            onClick={() => {
              setAlertPx(ticker?.last ? (ticker.last * 1.01).toFixed(priceDec) : '')
              setAlertModalOpen(true)
            }}
            className="text-[var(--text-tertiary)] hover:text-white relative"
            title={t('设置实盘价格预警', 'Set Live Price Alert')}
          >
            <Bell className="w-4 h-4" />
            {alerts.filter((a) => !a.triggered && a.instId === instId).length > 0 && (
              <span className="absolute -top-1 -right-1 w-2 h-2 rounded-full bg-[#bcff2f]" />
            )}
          </button>

          <div className="pl-2 border-l border-[var(--border-subtle)]">
            <div className={`text-lg font-black font-mono tabular-nums leading-tight ${up ? 'text-up' : 'text-down'}`}>
              {fmtPrice(ticker?.last, priceDec)}
            </div>
            <div className={`text-[11px] font-mono tabular-nums ${up ? 'text-up' : 'text-down'}`}>
              {up ? '+' : ''}{(ticker?.changePct24h ?? 0).toFixed(2)}%
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-5 text-[11px] tabular-nums">
          {isDeriv && (
            <>
              <div>
                <div className="text-[var(--text-tertiary)]">{t('标记价', 'Mark')}</div>
                <div className="font-mono font-semibold">{fmtPrice(ticker?.markPx, priceDec)}</div>
              </div>
              <div>
                <div className="text-[var(--text-tertiary)]">{t('指数价', 'Index')}</div>
                <div className="font-mono font-semibold">{fmtPrice(ticker?.indexPx, priceDec)}</div>
              </div>
              <div>
                <div className="text-[var(--text-tertiary)]">{t('资金费率 / 倒计时', 'Funding / Countdown')}</div>
                <div className="font-mono font-semibold">
                  <span className={(ticker?.fundingRate ?? 0) >= 0 ? 'text-up' : 'text-down'}>
                    {((ticker?.fundingRate ?? 0) * 100).toFixed(4)}%
                  </span>
                  <span className="text-[var(--text-secondary)] ml-1.5">{fundingCountdown}</span>
                </div>
              </div>
              <div className="hidden md:block">
                <div className="text-[var(--text-tertiary)]">{t('未平仓量 (OI)', 'Open Interest')}</div>
                <div className="font-mono font-semibold">${fmtCompact(ticker?.openInterest)}</div>
              </div>
            </>
          )}
          <div className="hidden sm:block">
            <div className="text-[var(--text-tertiary)]">{t('24h 最高', '24h High')}</div>
            <div className="font-mono font-semibold">{fmtPrice(ticker?.high24h, priceDec)}</div>
          </div>
          <div className="hidden sm:block">
            <div className="text-[var(--text-tertiary)]">{t('24h 最低', '24h Low')}</div>
            <div className="font-mono font-semibold">{fmtPrice(ticker?.low24h, priceDec)}</div>
          </div>
          <div>
            <div className="text-[var(--text-tertiary)]">{t('24h 成交额', '24h Volume')}</div>
            <div className="font-mono font-semibold">${fmtCompact(ticker?.volCcy24h)}</div>
          </div>
        </div>
      </div>

      {/* Main Seamless 1px Hairline Workstation Grid */}
      <div className="flex-1 grid grid-cols-1 lg:grid-cols-12 gap-[1px] min-w-0">
        {/* Left/Center (7 cols): Chart + Bottom Docked Orders/Positions */}
        <div className="min-w-0 lg:col-span-7 xl:col-span-7 flex flex-col gap-[1px]">
          <div className="bg-[var(--bg-lv0)] h-[430px] xl:h-[470px]">
            <KlineChart
              instId={instId}
              priceDec={priceDec}
              book={book}
              positions={positions}
              openOrders={pendingOrders}
            />
          </div>

          {/* Bottom Docked Workspace */}
          <div className="bg-[var(--bg-lv1)] p-3 flex-1 min-h-[260px]">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-2 mb-2.5">
              <div className="flex items-center gap-1 text-xs overflow-x-auto">
                {(
                  [
                    { id: 'positions', label: `${t('当前仓位', 'Positions')} (${positions.length})` },
                    { id: 'pending', label: `${t('当前委托', 'Open Orders')} (${pendingOrders.length})` },
                    { id: 'twap', label: `${t('TWAP 拆单', 'TWAP')} (${twapJobs.length})` },
                    { id: 'fills', label: `${t('成交明细', 'Fills')} (${userFills.length})` },
                    { id: 'history', label: `${t('历史委托', 'History')} (${historyOrders.length})` },
                    { id: 'assets', label: t('账户资产', 'Assets') },
                  ] as const
                ).map((tb) => (
                  <button
                    key={tb.id}
                    onClick={() => setBottomTab(tb.id)}
                    className={`px-2.5 py-1 rounded-md font-semibold transition whitespace-nowrap ${
                      bottomTab === tb.id
                        ? 'bg-white/10 text-[var(--text-primary)]'
                        : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
                    }`}
                  >
                    {tb.label}
                  </button>
                ))}
              </div>
              {bottomTab === 'pending' && pendingOrders.length > 0 && (
                <button
                  onClick={handleCancelAll}
                  className="text-xs text-down hover:underline font-semibold flex items-center gap-1"
                >
                  <Trash2 className="w-3 h-3" /> {t('全部撤单', 'Cancel All')}
                </button>
              )}
            </div>

            {bottomTab === 'positions' && (
              <div className="overflow-x-auto">
                {positions.length === 0 ? (
                  <div className="py-10 text-center text-xs text-[var(--text-tertiary)]">
                    {t('暂无合约持仓 · 右侧下单后，您的开仓均价、强平价与 TP/SL 线会实时绘制在 K 线图上', 'No open positions. Entry, Liq & TP/SL lines will plot live on the chart when you open a position.')}
                  </div>
                ) : (
                  <table className="w-full text-xs tabular-nums">
                    <thead>
                      <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                        <th className="text-left pb-2 pr-3 font-medium">{t('合约 / 杠杆', 'Contract')}</th>
                        <th className="text-right pb-2 px-2.5 font-medium">{t('数量', 'Size')}</th>
                        <th className="text-right pb-2 px-2.5 font-medium">{t('开仓均价 / 标记价', 'Entry / Mark')}</th>
                        <th className="text-right pb-2 px-2.5 font-medium">{t('强平价', 'Liq Price')}</th>
                        <th className="text-right pb-2 px-2.5 font-medium">{t('保证金', 'Margin')}</th>
                        <th className="text-right pb-2 px-2.5 font-medium">{t('未实现盈亏 (ROE)', 'Unrealized PnL')}</th>
                        <th className="text-right pb-2 pl-2.5 font-medium">{t('操作', 'Actions')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-subtle)]/50">
                      {positions.map((p) => {
                        const pnlUp = p.upl >= 0
                        return (
                          <tr key={p.posId}>
                            <td className="py-2.5 pr-3">
                              <div className="font-bold flex items-center gap-1.5">
                                <span className={`px-1.5 py-0.5 rounded text-[10px] ${p.posSide === 'long' ? 'bg-up/20 text-up' : 'bg-down/20 text-down'}`}>
                                  {p.posSide === 'long' ? t('多', 'L') : t('空', 'S')} {p.lever}x
                                </span>
                                <span>{p.instId}</span>
                              </div>
                              <div className="text-[10px] text-[var(--text-tertiary)] mt-0.5">
                                {p.mgnMode === 'cross' ? t('全仓', 'Cross') : t('逐仓', 'Isolated')} · ADL {'▮'.repeat(p.adl)}{'▯'.repeat(Math.max(0, 5 - p.adl))}
                              </div>
                            </td>
                            <td className="text-right px-2.5 font-mono font-semibold">{p.pos.toFixed(4)}</td>
                            <td className="text-right px-2.5 font-mono">
                              <div>{fmtPrice(p.avgPx, 2)}</div>
                              <div className="text-[var(--text-tertiary)]">{fmtPrice(p.markPx, 2)}</div>
                            </td>
                            <td className="text-right px-2.5 font-mono text-amber-400 font-semibold">{fmtPrice(p.liqPx, 2)}</td>
                            <td className="text-right px-2.5 font-mono">{fmtUSD(p.margin)}</td>
                            <td className={`text-right px-2.5 font-mono font-bold ${pnlUp ? 'text-up' : 'text-down'}`}>
                              <div>{pnlUp ? '+' : ''}{fmtUSD(p.upl)}</div>
                              <div className="text-[10px]">{pnlUp ? '+' : ''}{p.uplRatio.toFixed(2)}%</div>
                            </td>
                            <td className="text-right pl-2.5">
                              <div className="flex items-center justify-end gap-1">
                                <button
                                  onClick={() => {
                                    setTpslPos(p)
                                    setModalTp(p.tpTriggerPx ? String(p.tpTriggerPx) : '')
                                    setModalSl(p.slTriggerPx ? String(p.slTriggerPx) : '')
                                  }}
                                  className="px-2 py-1 rounded bg-[var(--bg-lv3)] hover:bg-white/15 text-[11px]"
                                >
                                  TP/SL
                                </button>
                                <button
                                  onClick={() => handleAddMargin(p, 200)}
                                  className="px-2 py-1 rounded bg-[var(--bg-lv3)] hover:bg-white/15 text-[11px]"
                                  title={t('追加 $200 保证金', 'Add $200 Margin')}
                                >
                                  +$200
                                </button>
                                <button
                                  onClick={() => handleReversePosition(p)}
                                  className="px-2 py-1 rounded bg-[var(--bg-lv3)] hover:bg-white/15 text-[11px] flex items-center gap-0.5"
                                  title={t('一键市价反手', 'Reverse Position')}
                                >
                                  <ArrowLeftRight className="w-3 h-3" /> {t('反手', 'Rev')}
                                </button>
                                <button
                                  onClick={() => handleClosePosition(p, 0.5)}
                                  className="px-2 py-1 rounded bg-[var(--bg-lv3)] hover:bg-white/15 text-[11px]"
                                >
                                  50%
                                </button>
                                <button
                                  onClick={() => {
                                    setLimitClosePos(p)
                                    setLimitClosePx((p.markPx * (p.posSide === 'long' ? 1.01 : 0.99)).toFixed(priceDec))
                                  }}
                                  className="px-2 py-1 rounded bg-[var(--bg-lv3)] hover:bg-white/15 text-[11px]"
                                  title={t('限价平仓', 'Limit Close')}
                                >
                                  {t('限平', 'Lmt')}
                                </button>
                                <button
                                  onClick={() => setSharePos(p)}
                                  className="px-2 py-1 rounded bg-[var(--bg-lv3)] hover:bg-white/15 text-[11px]"
                                  title={t('生成 OKX 晒单海报', 'Share PnL Poster')}
                                >
                                  <Share2 className="w-3 h-3" />
                                </button>
                                <button
                                  onClick={() => handleClosePosition(p, 1)}
                                  className="px-2 py-1 rounded bg-down/20 text-down hover:bg-down hover:text-white font-semibold text-[11px]"
                                >
                                  {t('全平', 'Close')}
                                </button>
                              </div>
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                )}
              </div>
            )}

            {bottomTab === 'pending' && (
              <div className="overflow-x-auto">
                {pendingOrders.length === 0 ? (
                  <div className="py-10 text-center text-xs text-[var(--text-tertiary)]">
                    {t('暂无挂单 · 限价/条件单挂出后会自动与全球真实价格撮合并在盘口标出绿点', 'No open orders')}
                  </div>
                ) : (
                  <table className="w-full text-xs tabular-nums">
                    <thead>
                      <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                        <th className="text-left pb-2">{t('交易对', 'Pair')}</th>
                        <th className="text-left pb-2">{t('类型 / 方向', 'Type / Side')}</th>
                        <th className="text-right pb-2">{t('委托价', 'Price')}</th>
                        <th className="text-right pb-2">{t('已成交 / 总量', 'Filled / Size')}</th>
                        <th className="text-right pb-2">{t('状态', 'State')}</th>
                        <th className="text-right pb-2">{t('操作', 'Action')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-subtle)]/50">
                      {pendingOrders.map((o) => (
                        <tr key={o.ordId}>
                          <td className="py-2 font-bold">{o.instId}</td>
                          <td className="py-2">
                            <span className={o.side === 'buy' ? 'text-up font-semibold' : 'text-down font-semibold'}>{o.side.toUpperCase()}</span>{' '}
                            <span className="text-[var(--text-tertiary)]">{o.ordType}</span>
                          </td>
                          <td className="text-right font-mono">{o.triggerPx ? `Trig ${o.triggerPx}` : fmtPrice(o.px, 2)}</td>
                          <td className="text-right font-mono">{o.accFillSz.toFixed(4)} / {o.sz.toFixed(4)}</td>
                          <td className="text-right text-amber-400">{o.state}</td>
                          <td className="text-right">
                            <button onClick={() => handleCancelOrder(o)} className="px-2.5 py-0.5 rounded bg-down/15 text-down hover:bg-down hover:text-white font-semibold">
                              {t('撤单', 'Cancel')}
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            )}

            {bottomTab === 'twap' && (
              <div className="overflow-x-auto">
                {twapJobs.length === 0 ? (
                  <div className="py-10 text-center text-xs text-[var(--text-tertiary)]">
                    {t('暂无 TWAP 时间加权拆单任务 · 右侧选择 TWAP 可按时间间隔自动分片执行大额订单', 'No TWAP jobs. Select TWAP on the right to slice large orders over time.')}
                  </div>
                ) : (
                  <table className="w-full text-xs tabular-nums">
                    <thead>
                      <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                        <th className="text-left pb-2">TWAP ID</th>
                        <th className="text-left pb-2">{t('交易对 / 方向', 'Pair / Side')}</th>
                        <th className="text-right pb-2">{t('执行进度', 'Progress')}</th>
                        <th className="text-right pb-2">{t('均价', 'Avg Px')}</th>
                        <th className="text-right pb-2">{t('状态', 'State')}</th>
                        <th className="text-right pb-2">{t('操作', 'Action')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-subtle)]/50 font-mono">
                      {twapJobs.map((j) => (
                        <tr key={j.twapId}>
                          <td className="py-2 text-[var(--text-tertiary)]">{j.twapId}</td>
                          <td className="py-2 font-sans font-bold">
                            {j.instId} <span className={j.side === 'buy' ? 'text-up' : 'text-down'}>{j.side.toUpperCase()}</span>
                          </td>
                          <td className="text-right">{j.completedSlices}/{j.slices} ({j.filledSz.toFixed(4)}/{j.totalSz})</td>
                          <td className="text-right">{j.avgPx > 0 ? fmtPrice(j.avgPx, 2) : '--'}</td>
                          <td className="text-right text-amber-400">{j.state}</td>
                          <td className="text-right">
                            {j.state === 'running' && (
                              <button onClick={() => handleCancelTwap(j.twapId)} className="px-2 py-0.5 rounded bg-down/15 text-down hover:bg-down hover:text-white font-sans font-semibold">
                                {t('终止', 'Stop')}
                              </button>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            )}

            {bottomTab === 'fills' && (
              <div className="overflow-x-auto max-h-56 overflow-y-auto">
                {userFills.length === 0 ? (
                  <div className="py-10 text-center text-xs text-[var(--text-tertiary)]">{t('暂无成交明细', 'No executed fills yet')}</div>
                ) : (
                  <table className="w-full text-xs font-mono tabular-nums">
                    <thead>
                      <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                        <th className="text-left pb-2">{t('成交时间', 'Time')}</th>
                        <th className="text-left pb-2">{t('交易对', 'Pair')}</th>
                        <th className="text-left pb-2">{t('方向', 'Side')}</th>
                        <th className="text-right pb-2">{t('成交价', 'Fill Price')}</th>
                        <th className="text-right pb-2">{t('成交量', 'Fill Size')}</th>
                        <th className="text-right pb-2">{t('成交额', 'Notional')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-subtle)]/40">
                      {userFills.slice(0, 40).map((f) => (
                        <tr key={f.tradeId}>
                          <td className="py-1.5 text-[var(--text-tertiary)]">{new Date(f.ts).toLocaleTimeString()}</td>
                          <td className="font-sans font-bold">{f.instId}</td>
                          <td className={f.side === 'buy' ? 'text-up font-bold' : 'text-down font-bold'}>{f.side.toUpperCase()}</td>
                          <td className="text-right">{fmtPrice(f.px, 2)}</td>
                          <td className="text-right">{f.sz.toFixed(5)}</td>
                          <td className="text-right">{fmtUSD(f.px * f.sz)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </div>
            )}

            {bottomTab === 'history' && (
              <div className="overflow-x-auto max-h-56 overflow-y-auto">
                <table className="w-full text-xs tabular-nums">
                  <thead>
                    <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                      <th className="text-left pb-2">{t('时间', 'Time')}</th>
                      <th className="text-left pb-2">{t('交易对', 'Pair')}</th>
                      <th className="text-left pb-2">{t('方向 / 类型', 'Side / Type')}</th>
                      <th className="text-right pb-2">{t('均价', 'Avg Px')}</th>
                      <th className="text-right pb-2">{t('数量', 'Size')}</th>
                      <th className="text-right pb-2">{t('状态', 'State')}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--border-subtle)]/40 font-mono">
                    {historyOrders.slice(0, 35).map((o) => (
                      <tr key={o.ordId}>
                        <td className="py-1.5 text-[var(--text-tertiary)]">{new Date(o.cTime).toLocaleTimeString()}</td>
                        <td className="font-sans font-bold">{o.instId}</td>
                        <td className="font-sans">
                          <span className={o.side === 'buy' ? 'text-up' : 'text-down'}>{o.side.toUpperCase()}</span>{' '}
                          <span className="text-[var(--text-tertiary)]">{o.ordType}</span>
                        </td>
                        <td className="text-right">{fmtPrice(o.avgPx || o.px, 2)}</td>
                        <td className="text-right">{o.accFillSz.toFixed(4)} / {o.sz.toFixed(4)}</td>
                        <td className="text-right font-sans">
                          <span className={`px-1.5 py-0.5 rounded text-[10px] ${o.state === 'filled' ? 'bg-up/15 text-up' : 'bg-white/10 text-[var(--text-secondary)]'}`}>
                            {o.state}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            {bottomTab === 'assets' && (
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                {(overview?.balances || [])
                  .filter((b) => b.bucket === 'trading')
                  .map((b) => (
                    <div key={b.ccy} className="okx-card rounded-lg p-2.5 text-xs flex items-center gap-2.5">
                      <CoinIcon ccy={b.ccy} size={24} />
                      <div className="min-w-0">
                        <div className="font-bold">{b.ccy}</div>
                        <div className="font-mono text-[11px] tabular-nums">{b.availBal.toFixed(4)}</div>
                        <div className="font-mono text-[10px] text-[var(--text-tertiary)]">{fmtUSD(b.eqUsd)}</div>
                      </div>
                    </div>
                  ))}
              </div>
            )}
          </div>
        </div>

        {/* Middle Column (2 cols): Real Live L2 Order Book + Precision Aggregation + Trade Tape */}
        <div className="min-w-0 lg:col-span-2 xl:col-span-2 bg-[var(--bg-lv1)] p-2.5 flex flex-col h-[730px]">
          <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-2 mb-2 text-xs">
            <div className="flex gap-3">
              <button onClick={() => setBookTab('book')} className={`font-bold ${bookTab === 'book' ? 'text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}>
                {t('盘口', 'Book')}
              </button>
              <button onClick={() => setBookTab('trades')} className={`font-bold ${bookTab === 'trades' ? 'text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}>
                {t('成交', 'Trades')}
              </button>
            </div>

            {bookTab === 'book' && (
              <div className="flex items-center gap-1">
                <button
                  onClick={() => setBookMode('both')}
                  className={`w-4 h-4 rounded flex flex-col justify-between p-[2px] border ${bookMode === 'both' ? 'border-white' : 'border-transparent opacity-50'}`}
                  title="Both"
                >
                  <span className="h-[4px] bg-down block w-full" />
                  <span className="h-[4px] bg-up block w-full" />
                </button>
                <button
                  onClick={() => setBookMode('bids')}
                  className={`w-4 h-4 rounded p-[2px] border ${bookMode === 'bids' ? 'border-white' : 'border-transparent opacity-50'}`}
                  title="Bids Only"
                >
                  <span className="h-full bg-up block w-full" />
                </button>
                <button
                  onClick={() => setBookMode('asks')}
                  className={`w-4 h-4 rounded p-[2px] border ${bookMode === 'asks' ? 'border-white' : 'border-transparent opacity-50'}`}
                  title="Asks Only"
                >
                  <span className="h-full bg-down block w-full" />
                </button>
                <select
                  value={precMult}
                  onChange={(e) => setPrecMult(Number(e.target.value))}
                  className="ml-1 bg-[var(--bg-lv2)] border border-[var(--border-subtle)] rounded px-1 py-0.5 text-[10px] font-mono outline-none"
                >
                  {[1, 5, 10, 50, 100].map((m) => (
                    <option key={m} value={m} className="bg-[#111]">
                      {(baseTick * m).toFixed(Math.max(0, priceDec - (m >= 100 ? 2 : m >= 10 ? 1 : 0)))}
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>

          {bookTab === 'book' ? (
            <div className="flex-1 flex flex-col justify-between text-[11px] font-mono tabular-nums overflow-hidden">
              <div className="grid grid-cols-3 text-[10px] text-[var(--text-tertiary)] pb-1">
                <span>{t('价格', 'Price')}</span>
                <span className="text-right">{t('数量', 'Size')}</span>
                <span className="text-right">{t('累计', 'Total')}</span>
              </div>

              {askCount > 0 && (
                <div className="flex-1 flex flex-col justify-end gap-[1.5px] overflow-hidden">
                  {[...(book?.asks || [])]
                    .slice(0, askCount)
                    .reverse()
                    .map((lvl, idx) => {
                      const hasMine = myOrderPriceSet.has(lvl.px.toFixed(priceDec))
                      return (
                        <button
                          key={`a-${idx}`}
                          onClick={() => setPrice(lvl.px.toFixed(priceDec))}
                          className="relative grid grid-cols-3 py-[2px] px-1 hover:bg-white/5 text-left"
                        >
                          <span
                            className="absolute right-0 top-0 bottom-0 bg-down/15 pointer-events-none"
                            style={{ width: `${Math.min(100, (lvl.total / maxBookTotal) * 100)}%` }}
                          />
                          <span className="text-down relative z-10 flex items-center gap-1">
                            {hasMine && <span className="w-1.5 h-1.5 rounded-full bg-amber-400" />}
                            {fmtPrice(lvl.px, priceDec)}
                          </span>
                          <span className="text-right relative z-10">{lvl.sz.toFixed(Math.min(3, sizeDec))}</span>
                          <span className="text-right text-[var(--text-tertiary)] relative z-10">{lvl.total.toFixed(2)}</span>
                        </button>
                      )
                    })}
                </div>
              )}

              {/* Mid Price Divider */}
              <div className="my-1.5 py-1.5 px-2 bg-[var(--bg-lv0)] border-y border-[var(--border-subtle)]">
                <div className="flex items-center justify-between">
                  <span className={`text-sm font-black ${up ? 'text-up' : 'text-down'}`}>
                    {fmtPrice(ticker?.last, priceDec)}
                  </span>
                  <span className="text-[10px] text-[var(--text-tertiary)]">
                    Mark {fmtPrice(ticker?.markPx, priceDec)}
                  </span>
                </div>
                <div className="mt-1 flex items-center gap-1 text-[10px]">
                  <span className="text-up">B {Math.round((book?.bidRatio ?? 0.5) * 100)}%</span>
                  <div className="flex-1 h-1 rounded-full overflow-hidden flex bg-down/30">
                    <div className="bg-up h-full" style={{ width: `${(book?.bidRatio ?? 0.5) * 100}%` }} />
                  </div>
                  <span className="text-down">{Math.round((1 - (book?.bidRatio ?? 0.5)) * 100)}% S</span>
                </div>
              </div>

              {bidCount > 0 && (
                <div className="flex-1 flex flex-col gap-[1.5px] overflow-hidden">
                  {(book?.bids || []).slice(0, bidCount).map((lvl, idx) => {
                    const hasMine = myOrderPriceSet.has(lvl.px.toFixed(priceDec))
                    return (
                      <button
                        key={`b-${idx}`}
                        onClick={() => setPrice(lvl.px.toFixed(priceDec))}
                        className="relative grid grid-cols-3 py-[2px] px-1 hover:bg-white/5 text-left"
                      >
                        <span
                          className="absolute right-0 top-0 bottom-0 bg-up/15 pointer-events-none"
                          style={{ width: `${Math.min(100, (lvl.total / maxBookTotal) * 100)}%` }}
                        />
                        <span className="text-up relative z-10 flex items-center gap-1">
                          {hasMine && <span className="w-1.5 h-1.5 rounded-full bg-amber-400" />}
                          {fmtPrice(lvl.px, priceDec)}
                        </span>
                        <span className="text-right relative z-10">{lvl.sz.toFixed(Math.min(3, sizeDec))}</span>
                        <span className="text-right text-[var(--text-tertiary)] relative z-10">{lvl.total.toFixed(2)}</span>
                      </button>
                    )
                  })}
                </div>
              )}
            </div>
          ) : (
            <div className="flex-1 overflow-y-auto text-[11px] font-mono tabular-nums space-y-0.5">
              <div className="grid grid-cols-3 text-[10px] text-[var(--text-tertiary)] pb-1">
                <span>{t('价格', 'Price')}</span>
                <span className="text-right">{t('数量', 'Size')}</span>
                <span className="text-right">{t('时间', 'Time')}</span>
              </div>
              {trades.map((tr) => (
                <div key={tr.tradeId} className="grid grid-cols-3 py-0.5">
                  <span className={tr.side === 'buy' ? 'text-up' : 'text-down'}>{fmtPrice(tr.px, priceDec)}</span>
                  <span className="text-right">{tr.sz.toFixed(Math.min(4, sizeDec))}</span>
                  <span className="text-right text-[var(--text-tertiary)]">{new Date(tr.ts).toLocaleTimeString().slice(0, 8)}</span>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Right Column (3 cols): OKX Pro Order Entry Panel */}
        <div className="min-w-0 lg:col-span-3 xl:col-span-3 bg-[var(--bg-lv1)] p-3.5 flex flex-col justify-between">
          <div className="space-y-3">
            {/* Margin Mode + Interactive Leverage Modal + PnL Calculator */}
            <div className="flex items-center justify-between gap-2">
              {isDeriv ? (
                <div className="flex items-center gap-1.5 flex-1">
                  <button
                    onClick={() => setMarginMode(marginMode === 'cross' ? 'isolated' : 'cross')}
                    className="flex-1 py-1.5 px-2.5 rounded-lg bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs font-bold text-left flex items-center justify-between"
                  >
                    <span>{marginMode === 'cross' ? t('全仓', 'Cross') : t('逐仓', 'Isolated')}</span>
                    <ChevronDown className="w-3.5 h-3.5 opacity-60" />
                  </button>
                  <button
                    onClick={() => setLevModalOpen(true)}
                    className="flex-1 py-1.5 px-2.5 rounded-lg bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs font-black font-mono flex items-center justify-between"
                  >
                    <span>{leverage}x</span>
                    <ChevronDown className="w-3.5 h-3.5 opacity-60" />
                  </button>
                </div>
              ) : (
                <div className="flex items-center gap-1.5 flex-1">
                  <div className="flex-1 py-1.5 px-2.5 rounded-lg bg-[var(--bg-lv2)] text-xs font-semibold text-[var(--text-secondary)]">
                    {t('统一账户 · 现货', 'Unified Spot')}
                  </div>
                  <button
                    onClick={() => setMarginModalOpen(true)}
                    className="py-1.5 px-2.5 rounded-lg bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs font-bold text-[#bcff2f]"
                  >
                    {t('5x 借还', '5x Margin')}
                  </button>
                </div>
              )}

              <button
                onClick={() => setCalcOpen(true)}
                className="p-1.5 rounded-lg bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-[var(--text-secondary)] hover:text-white"
                title={t('合约盈亏与强平计算器', 'PnL & Liquidation Calculator')}
              >
                <Calculator className="w-4 h-4" />
              </button>
            </div>

            {/* Buy / Sell Segmented Tabs */}
            <div className="grid grid-cols-2 gap-1 bg-[var(--bg-lv2)] p-1 rounded-lg">
              <button
                onClick={() => setSide('buy')}
                className={`py-2 rounded-md text-xs font-bold transition ${
                  side === 'buy' ? 'bg-up text-white' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {isDeriv ? t('买入开多', 'Buy / Long') : t('买入', 'Buy')}
              </button>
              <button
                onClick={() => setSide('sell')}
                className={`py-2 rounded-md text-xs font-bold transition ${
                  side === 'sell' ? 'bg-down text-white' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                }`}
              >
                {isDeriv ? t('卖出开空', 'Sell / Short') : t('卖出', 'Sell')}
              </button>
            </div>

            {/* Clean Order Type Row + Advanced Dropdown */}
            <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-1.5 text-xs">
              <div className="flex gap-3">
                {[
                  { id: 'limit', label: t('限价', 'Limit') },
                  { id: 'market', label: t('市价', 'Market') },
                  { id: 'trigger', label: t('计划', 'Trigger') },
                  { id: 'twap', label: 'TWAP' },
                ].map((ot) => (
                  <button
                    key={ot.id}
                    onClick={() => setOrderType(ot.id)}
                    className={`pb-1 font-semibold border-b-2 transition ${
                      orderType === ot.id
                        ? 'border-white text-[var(--text-primary)]'
                        : 'border-transparent text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
                    }`}
                  >
                    {ot.label}
                  </button>
                ))}
              </div>
              <select
                value={['post_only', 'ioc', 'fok', 'trailing_stop', 'iceberg'].includes(orderType) ? orderType : ''}
                onChange={(e) => e.target.value && setOrderType(e.target.value)}
                className="bg-transparent text-[11px] text-[var(--text-secondary)] outline-none cursor-pointer"
              >
                <option value="" className="bg-[#111]">{t('高级 ▾', 'Pro ▾')}</option>
                <option value="post_only" className="bg-[#111]">Post-Only (只做Maker)</option>
                <option value="ioc" className="bg-[#111]">IOC</option>
                <option value="fok" className="bg-[#111]">FOK</option>
                <option value="trailing_stop" className="bg-[#111]">{t('跟踪委托', 'Trailing Stop')}</option>
                <option value="iceberg" className="bg-[#111]">{t('冰山委托', 'Iceberg')}</option>
              </select>
            </div>

            {/* Available Balance */}
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--text-tertiary)]">{t('可用', 'Avail')}</span>
              <span className="font-mono font-semibold tabular-nums">
                {isDeriv || side === 'buy'
                  ? `${availQuote.toLocaleString('en-US', { maximumFractionDigits: 2 })} ${ticker?.quoteCcy || 'USDT'}`
                  : `${availBase.toFixed(5)} ${ticker?.baseCcy || 'BTC'}`}
              </span>
            </div>

            {/* Conditional / TWAP / Iceberg Parameters */}
            {orderType === 'trigger' && (
              <div className="okx-input rounded-lg px-3 py-2 flex items-center justify-between text-xs">
                <span className="text-[var(--text-tertiary)]">{t('触发价', 'Trigger')}</span>
                <input
                  value={triggerPx}
                  onChange={(e) => setTriggerPx(e.target.value)}
                  placeholder={fmtPrice(ticker?.last, priceDec)}
                  className="bg-transparent text-right font-mono outline-none w-36"
                />
              </div>
            )}

            {orderType === 'trailing_stop' && (
              <div className="okx-input rounded-lg px-3 py-2 flex items-center justify-between text-xs">
                <span className="text-[var(--text-tertiary)]">{t('回调率 (%)', 'Callback %')}</span>
                <input value={callbackRatio} onChange={(e) => setCallbackRatio(e.target.value)} className="bg-transparent text-right font-mono outline-none w-24" />
              </div>
            )}

            {orderType === 'iceberg' && (
              <div className="okx-input rounded-lg px-3 py-2 flex items-center justify-between text-xs">
                <span className="text-[var(--text-tertiary)]">{t('单笔可见量', 'Visible Slice')}</span>
                <input value={visibleSz} onChange={(e) => setVisibleSz(e.target.value)} placeholder={(qtyNum * 0.25).toFixed(4)} className="bg-transparent text-right font-mono outline-none w-28" />
              </div>
            )}

            {orderType === 'twap' && (
              <div className="grid grid-cols-2 gap-2 text-xs">
                <div className="okx-input rounded-lg px-2.5 py-1.5">
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('拆单笔数', 'Slices')}</div>
                  <input value={twapSlices} onChange={(e) => setTwapSlices(e.target.value)} className="bg-transparent font-mono w-full outline-none" />
                </div>
                <div className="okx-input rounded-lg px-2.5 py-1.5">
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('间隔 (秒)', 'Interval (s)')}</div>
                  <input value={twapInterval} onChange={(e) => setTwapInterval(e.target.value)} className="bg-transparent font-mono w-full outline-none" />
                </div>
              </div>
            )}

            {/* Price Input with BBO Button */}
            <div className="okx-input rounded-lg px-3 py-2 flex items-center justify-between gap-2 text-xs">
              <span className="text-[var(--text-tertiary)] shrink-0">{t('价格', 'Price')}</span>
              <input
                disabled={orderType === 'market' || orderType === 'twap'}
                value={orderType === 'market' || orderType === 'twap' ? t('最优市价成交', 'Best Market Price') : price}
                onChange={(e) => setPrice(e.target.value)}
                className="flex-1 bg-transparent text-right font-mono font-semibold outline-none disabled:opacity-60 min-w-0"
              />
              {orderType !== 'market' && orderType !== 'twap' && (
                <button
                  onClick={() => {
                    const bbo = side === 'buy' ? book?.bids[0]?.px || ticker?.last : book?.asks[0]?.px || ticker?.last
                    if (bbo) setPrice(bbo.toFixed(priceDec))
                  }}
                  className="px-1.5 py-0.5 rounded bg-white/10 hover:bg-white/20 text-[10px] font-bold shrink-0"
                >
                  BBO
                </button>
              )}
            </div>

            {/* Size Input */}
            <div className="okx-input rounded-lg px-3 py-2 flex items-center justify-between gap-2 text-xs">
              <span className="text-[var(--text-tertiary)] shrink-0">{t('数量', 'Amount')}</span>
              <input
                value={size}
                onChange={(e) => setSize(e.target.value)}
                className="flex-1 bg-transparent text-right font-mono font-semibold outline-none min-w-0"
              />
              <span className="text-[11px] font-bold text-[var(--text-secondary)] shrink-0">{ticker?.baseCcy || 'BTC'}</span>
            </div>

            {/* Smooth Interactive OKX Slider */}
            <div className="space-y-1.5 pt-0.5">
              <input
                type="range"
                min={0}
                max={100}
                step={5}
                value={sliderPct}
                onChange={(e) => applyPercent(Number(e.target.value))}
                className="okx-slider w-full"
              />
              <div className="flex justify-between text-[10px] font-mono text-[var(--text-tertiary)]">
                {[0, 25, 50, 75, 100].map((p) => (
                  <button
                    key={p}
                    onClick={() => applyPercent(p)}
                    className={`hover:text-white ${sliderPct === p ? 'text-white font-bold' : ''}`}
                  >
                    {p}%
                  </button>
                ))}
              </div>
            </div>

            {/* TP / SL & Reduce Only */}
            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[var(--text-secondary)]">
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input type="checkbox" checked={enableTPSL} onChange={(e) => setEnableTPSL(e.target.checked)} className="accent-white" />
                  <span>{t('止盈 / 止损', 'TP / SL')}</span>
                </label>
                {isDeriv && (
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input type="checkbox" checked={reduceOnly} onChange={(e) => setReduceOnly(e.target.checked)} className="accent-white" />
                    <span>{t('只减仓', 'Reduce Only')}</span>
                  </label>
                )}
              </div>

              {enableTPSL && (
                <div className="grid grid-cols-2 gap-2">
                  <input value={tpPx} onChange={(e) => setTpPx(e.target.value)} placeholder={t('止盈价', 'TP Price')} className="okx-input px-2.5 py-1.5 rounded-lg text-xs font-mono" />
                  <input value={slPx} onChange={(e) => setSlPx(e.target.value)} placeholder={t('止损价', 'SL Price')} className="okx-input px-2.5 py-1.5 rounded-lg text-xs font-mono" />
                </div>
              )}
            </div>

            {/* Order Submit CTA */}
            <button
              disabled={submitting}
              onClick={handleSubmitOrder}
              className={`w-full py-3 rounded-full font-bold text-sm transition disabled:opacity-50 ${
                side === 'buy' ? 'bg-up hover:brightness-110 text-white' : 'bg-down hover:brightness-110 text-white'
              }`}
            >
              {submitting
                ? t('正在撮合...', 'Submitting...')
                : isDeriv
                ? side === 'buy'
                  ? t(`买入开多 ${ticker?.baseCcy || ''} (${leverage}x)`, `Buy / Long ${ticker?.baseCcy || ''}`)
                  : t(`卖出开空 ${ticker?.baseCcy || ''} (${leverage}x)`, `Sell / Short ${ticker?.baseCcy || ''}`)
                : side === 'buy'
                ? t(`买入 ${ticker?.baseCcy || ''}`, `Buy ${ticker?.baseCcy || ''}`)
                : t(`卖出 ${ticker?.baseCcy || ''}`, `Sell ${ticker?.baseCcy || ''}`)}
            </button>

            {/* Clean Order Metrics */}
            <div className="space-y-1.5 text-[11px] tabular-nums pt-1">
              <div className="flex justify-between">
                <span className="text-[var(--text-tertiary)]">{isDeriv ? t('保证金占用', 'Margin Cost') : t('委托金额', 'Order Value')}</span>
                <span className="font-mono font-semibold">{fmtUSD(estMargin)}</span>
              </div>
              {isDeriv && (
                <div className="flex justify-between">
                  <span className="text-[var(--text-tertiary)]">{t('预估强平价', 'Est. Liq Price')}</span>
                  <span className="font-mono text-amber-400 font-semibold">{fmtPrice(estLiqPx, priceDec)}</span>
                </div>
              )}
              <div className="flex justify-between">
                <span className="text-[var(--text-tertiary)]">{t('预估手续费', 'Est. Fee')}</span>
                <span className="font-mono">{fmtUSD(estNotional * (isDeriv ? 0.0005 : 0.001))}</span>
              </div>
            </div>
          </div>

          {/* Account Margin Risk Bar */}
          <div className="mt-4 pt-3 border-t border-[var(--border-subtle)] text-[11px] space-y-1.5">
            <div className="flex items-center justify-between">
              <span className="text-[var(--text-secondary)] flex items-center gap-1">
                <ShieldCheck className="w-3.5 h-3.5 text-up" />
                {t('统一账户维持保证金率', 'Unified Account MMR')}
              </span>
              <span className="font-mono font-bold text-up">低风险</span>
            </div>
            <div className="flex justify-between text-[var(--text-tertiary)] font-mono">
              <span>{t('有效折算保证金', 'Adj. Equity')}</span>
              <span>{fmtUSD(overview?.adjEqUsd)}</span>
            </div>
          </div>
        </div>
      </div>

      {/* OKX Leverage Adjustment Modal */}
      {levModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setLevModalOpen(false)}>
          <div className="okx-panel rounded-2xl p-6 w-full max-w-sm space-y-4 border border-[var(--border-strong)]" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base">{t('调整杠杆倍数', 'Adjust Leverage')} · {instId}</h3>
              <button onClick={() => setLevModalOpen(false)}><X className="w-4 h-4" /></button>
            </div>
            <div className="text-center font-mono text-4xl font-black">{leverage}x</div>
            <input
              type="range"
              min={1}
              max={ticker?.lever || 125}
              value={leverage}
              onChange={(e) => setLeverage(Number(e.target.value))}
              className="okx-slider w-full"
            />
            <div className="grid grid-cols-5 gap-1.5 text-xs font-mono">
              {[1, 5, 10, 20, 50, 75, 100, 125]
                .filter((x) => x <= (ticker?.lever || 125))
                .slice(0, 5)
                .map((lv) => (
                  <button
                    key={lv}
                    onClick={() => setLeverage(lv)}
                    className={`py-1.5 rounded-lg font-bold ${leverage === lv ? 'bg-white text-black' : 'bg-[var(--bg-lv2)]'}`}
                  >
                    {lv}x
                  </button>
                ))}
            </div>
            <div className="text-[11px] text-[var(--text-tertiary)] bg-[var(--bg-lv2)] p-3 rounded-xl">
              {t(`当前最高支持 ${ticker?.lever || 125}x 杠杆；高杠杆将放大收益与强平风险，请合理控制仓位。`, `Max leverage ${ticker?.lever || 125}x. Higher leverage increases liquidation risk.`)}
            </div>
            <button onClick={() => setLevModalOpen(false)} className="w-full py-2.5 rounded-full okx-btn-primary text-sm">
              {t('确认杠杆', 'Confirm')}
            </button>
          </div>
        </div>
      )}

      {/* OKX PnL & Liquidation Calculator Modal */}
      {calcOpen && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setCalcOpen(false)}>
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 border border-[var(--border-strong)] text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base flex items-center gap-2"><Calculator className="w-4 h-4" /> {t('合约收益与强平计算器', 'PnL & Liquidation Calculator')}</h3>
              <button onClick={() => setCalcOpen(false)}><X className="w-4 h-4" /></button>
            </div>
            <div className="grid grid-cols-2 gap-1 bg-[var(--bg-lv2)] p-1 rounded-lg">
              <button onClick={() => setCalcSide('long')} className={`py-1.5 rounded font-bold ${calcSide === 'long' ? 'bg-up text-white' : ''}`}>{t('做多 Long', 'Long')}</button>
              <button onClick={() => setCalcSide('short')} className={`py-1.5 rounded font-bold ${calcSide === 'short' ? 'bg-down text-white' : ''}`}>{t('做空 Short', 'Short')}</button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('开仓价', 'Entry Price')}</label>
                <input value={calcEntry} onChange={(e) => setCalcEntry(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('平仓价', 'Exit Price')}</label>
                <input value={calcExit} onChange={(e) => setCalcExit(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('开仓数量', 'Size')}</label>
                <input value={calcSize} onChange={(e) => setCalcSize(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('杠杆', 'Leverage')} ({calcLev}x)</label>
                <input type="range" min={1} max={125} value={calcLev} onChange={(e) => setCalcLev(Number(e.target.value))} className="okx-slider w-full mt-2.5" />
              </div>
            </div>
            <div className="okx-card rounded-xl p-4 space-y-2 font-mono">
              <div className="flex justify-between"><span className="text-[var(--text-tertiary)] font-sans">{t('初始保证金', 'Initial Margin')}</span><b>{fmtUSD(cInitMargin)}</b></div>
              <div className="flex justify-between"><span className="text-[var(--text-tertiary)] font-sans">{t('预计收益 (PnL)', 'Est. PnL')}</span><b className={cPnl >= 0 ? 'text-up' : 'text-down'}>{cPnl >= 0 ? '+' : ''}{fmtUSD(cPnl)}</b></div>
              <div className="flex justify-between"><span className="text-[var(--text-tertiary)] font-sans">{t('收益率 (ROE)', 'ROE %')}</span><b className={cRoe >= 0 ? 'text-up' : 'text-down'}>{cRoe >= 0 ? '+' : ''}{cRoe.toFixed(2)}%</b></div>
              <div className="flex justify-between"><span className="text-[var(--text-tertiary)] font-sans">{t('预估强平价', 'Est. Liq Price')}</span><b className="text-amber-400">{fmtPrice(cLiq, priceDec)}</b></div>
            </div>
          </div>
        </div>
      )}

      {/* Position TP/SL Modal */}
      {tpslPos && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setTpslPos(null)}>
          <div className="okx-panel rounded-2xl p-5 w-full max-w-sm space-y-4 border border-[var(--border-strong)]" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-sm">{t('设置止盈止损', 'Position TP / SL')} · {tpslPos.instId}</h3>
              <button onClick={() => setTpslPos(null)}><X className="w-4 h-4" /></button>
            </div>
            <div className="space-y-3 text-xs">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('止盈触发价', 'Take Profit Price')}</label>
                <input value={modalTp} onChange={(e) => setModalTp(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('止损触发价', 'Stop Loss Price')}</label>
                <input value={modalSl} onChange={(e) => setModalSl(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
            </div>
            <button onClick={savePositionTPSL} className="w-full py-2.5 rounded-full okx-btn-primary text-xs">
              {t('确认并绘制到 K 线图', 'Confirm & Plot on Chart')}
            </button>
          </div>
        </div>
      )}

      {/* Price Alert Modal */}
      {alertModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setAlertModalOpen(false)}>
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 border border-[var(--border-strong)] text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base flex items-center gap-2"><Bell className="w-4 h-4 text-[#bcff2f]" /> {t('实时价格预警', 'Live Price Alerts')} · {instId}</h3>
              <button onClick={() => setAlertModalOpen(false)}><X className="w-4 h-4" /></button>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('目标价格 (USDT)', 'Target Price')}</label>
                <input value={alertPx} onChange={(e) => setAlertPx(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('备注 (可选)', 'Note')}</label>
                <input value={alertNote} onChange={(e) => setAlertNote(e.target.value)} placeholder="突破提醒" className="okx-input w-full px-3 py-2 rounded-lg" />
              </div>
            </div>
            <button onClick={createAlert} className="w-full py-2.5 rounded-full okx-btn-primary text-xs">
              {t('添加实盘预警 (WebSocket 实时推送)', 'Create Live Alert')}
            </button>
            <div className="space-y-1.5 max-h-44 overflow-y-auto">
              {alerts.map((a) => (
                <div key={a.alertId} className="okx-card rounded-lg px-3 py-2 flex items-center justify-between font-mono">
                  <div>
                    <b className="font-sans">{a.instId}</b> {a.direction === 'gte' ? '≥' : '≤'} <b>${a.targetPx}</b>
                    {a.triggered && <span className="ml-2 text-up font-sans font-bold">已触发</span>}
                  </div>
                  <button onClick={() => removeAlert(a.alertId)} className="text-[var(--text-tertiary)] hover:text-down">
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {/* Spot 5x Margin Borrow / Repay Modal */}
      {marginModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setMarginModalOpen(false)}>
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 border border-[var(--border-strong)] text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base">{t('现货杠杆 5x 借币 / 还币', 'Spot Margin Borrow & Repay')}</h3>
              <button onClick={() => setMarginModalOpen(false)}><X className="w-4 h-4" /></button>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('借入币种', 'Asset')}</label>
                <select value={marginCcy} onChange={(e) => setMarginCcy(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-bold">
                  {['USDT', 'BTC', 'ETH', 'SOL'].map((c) => <option key={c} value={c} className="bg-[#111]">{c}</option>)}
                </select>
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('借入数量', 'Amount')}</label>
                <input value={marginAmt} onChange={(e) => setMarginAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
            </div>
            <button onClick={borrowMargin} className="w-full py-2.5 rounded-full okx-btn-primary text-xs">
              {t('瞬时借币至交易账户 (年化 ~10.5%)', 'Borrow Instantly')}
            </button>
            <div className="space-y-1.5 max-h-44 overflow-y-auto">
              {marginLoans.map((ln) => (
                <div key={ln.loanId} className="okx-card rounded-lg px-3 py-2 flex items-center justify-between font-mono">
                  <div>
                    <b>{ln.principal} {ln.ccy}</b> <span className="text-[var(--text-tertiary)]">({ln.state})</span>
                  </div>
                  {ln.state === 'active' && (
                    <button onClick={() => repayMargin(ln.loanId)} className="px-2.5 py-1 rounded bg-white text-black font-sans font-bold text-[11px]">
                      {t('一键还币', 'Repay')}
                    </button>
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {/* Limit Close Position Modal */}
      {limitClosePos && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setLimitClosePos(null)}>
          <div className="okx-panel rounded-2xl p-5 w-full max-w-sm space-y-4 border border-[var(--border-strong)] text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-sm">{t('限价平仓', 'Limit Close Position')} · {limitClosePos.instId}</h3>
              <button onClick={() => setLimitClosePos(null)}><X className="w-4 h-4" /></button>
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('平仓限价 (USDT)', 'Limit Close Price')}</label>
              <input value={limitClosePx} onChange={(e) => setLimitClosePx(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
              <div className="text-[11px] text-[var(--text-tertiary)] mt-1">
                {t('委托数量', 'Close Size')}: {limitClosePos.pos.toFixed(4)} ({t('只减仓挂单，将绘制到 K 线图', 'Reduce-only limit order')})
              </div>
            </div>
            <button onClick={submitLimitClose} className="w-full py-2.5 rounded-full okx-btn-primary text-xs">
              {t('提交限价平仓单', 'Place Limit Close Order')}
            </button>
          </div>
        </div>
      )}

      {/* Iconic OKX PnL Share Poster Card Modal (晒单海报) */}
      {sharePos && (
        <div className="fixed inset-0 z-50 bg-black/80 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setSharePos(null)}>
          <div className="w-full max-w-sm rounded-3xl overflow-hidden border border-[#2f2f2f] bg-gradient-to-b from-[#0f0f0f] via-[#090909] to-black shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="p-6 space-y-5 relative">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <div className="grid grid-cols-3 gap-[2px] w-5 h-5">
                    <span className="bg-white rounded-[1px]" /><span /><span className="bg-white rounded-[1px]" />
                    <span /><span className="bg-[#bcff2f] rounded-[1px]" /><span />
                    <span className="bg-white rounded-[1px]" /><span /><span className="bg-white rounded-[1px]" />
                  </div>
                  <span className="font-black text-lg tracking-tight">OKX</span>
                </div>
                <button onClick={() => setSharePos(null)} className="text-[var(--text-tertiary)] hover:text-white"><X className="w-4 h-4" /></button>
              </div>

              <div>
                <div className="flex items-center gap-2 text-xs">
                  <span className={`px-2 py-0.5 rounded font-bold ${sharePos.posSide === 'long' ? 'bg-up/20 text-up' : 'bg-down/20 text-down'}`}>
                    {sharePos.posSide === 'long' ? t('做多', 'LONG') : t('做空', 'SHORT')} {sharePos.lever}x
                  </span>
                  <span className="font-bold text-white">{sharePos.instId}</span>
                </div>
                <div className={`text-5xl font-black font-mono tabular-nums mt-3 tracking-tight ${sharePos.upl >= 0 ? 'text-up' : 'text-down'}`}>
                  {sharePos.uplRatio >= 0 ? '+' : ''}{sharePos.uplRatio.toFixed(2)}%
                </div>
                <div className={`text-sm font-mono font-bold mt-1 ${sharePos.upl >= 0 ? 'text-up' : 'text-down'}`}>
                  {sharePos.upl >= 0 ? '+' : ''}{fmtUSD(sharePos.upl)}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3 pt-3 border-t border-white/10 text-xs font-mono">
                <div>
                  <div className="text-[10px] text-[var(--text-tertiary)] font-sans">{t('开仓均价', 'Entry Price')}</div>
                  <div className="font-bold text-sm mt-0.5">${fmtPrice(sharePos.avgPx, priceDec)}</div>
                </div>
                <div>
                  <div className="text-[10px] text-[var(--text-tertiary)] font-sans">{t('最新标记价', 'Mark Price')}</div>
                  <div className="font-bold text-sm mt-0.5">${fmtPrice(sharePos.markPx, priceDec)}</div>
                </div>
              </div>

              <div className="flex items-center justify-between pt-4 border-t border-white/10">
                <div className="text-xs">
                  <div className="text-[var(--text-tertiary)]">{t('邀请码', 'Referral Code')}</div>
                  <div className="font-mono font-black text-base text-[#bcff2f]">{user?.referralCode || 'OKX888PRO'}</div>
                  <div className="text-[10px] text-[var(--text-tertiary)] mt-0.5">{t('扫码享 20% 永久手续费返佣', 'Scan for 20% fee rebate')}</div>
                </div>
                <QRCodeSVG value={`https://okx-cex.io/join/${user?.referralCode || 'OKX888PRO'}`} size={68} />
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
