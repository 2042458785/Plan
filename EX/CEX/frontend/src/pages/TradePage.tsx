import React, { useCallback, useEffect, useMemo, useState } from 'react'
import { ChevronDown, Search, ShieldAlert, Star, Trash2, X } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, exchangeWS, fmtCompact, fmtPrice, fmtUSD } from '../services/api'
import { Order, OrderBookSnapshot, Position, TradeItem } from '../types/exchange'
import { KlineChart } from '../components/KlineChart'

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

  // Selector dropdown
  const [pickerOpen, setPickerOpen] = useState(false)
  const [pickerSearch, setPickerSearch] = useState('')
  const [pickerTab, setPickerTab] = useState<'ALL' | 'SPOT' | 'SWAP' | 'FUTURES' | 'PREMARKET'>('ALL')

  // Book panel tab
  const [bookTab, setBookTab] = useState<'book' | 'trades'>('book')

  // Order form state
  const [side, setSide] = useState<'buy' | 'sell'>('buy')
  const [posSide, setPosSide] = useState<'long' | 'short'>('long')
  const [marginMode, setMarginMode] = useState<'cross' | 'isolated'>('cross')
  const [leverage, setLeverage] = useState<number>(20)
  const [orderType, setOrderType] = useState<string>('limit')
  const [price, setPrice] = useState<string>('')
  const [size, setSize] = useState<string>('0.05')
  const [triggerPx, setTriggerPx] = useState<string>('')
  const [callbackRatio, setCallbackRatio] = useState<string>('1.5')
  const [visibleSz, setVisibleSz] = useState<string>('')
  const [enableTPSL, setEnableTPSL] = useState(false)
  const [tpPx, setTpPx] = useState('')
  const [slPx, setSlPx] = useState('')
  const [reduceOnly, setReduceOnly] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  // Bottom tabs
  const [bottomTab, setBottomTab] = useState<'positions' | 'pending' | 'history' | 'assets'>('positions')

  // TP/SL modal for existing position
  const [tpslPos, setTpslPos] = useState<Position | null>(null)
  const [modalTp, setModalTp] = useState('')
  const [modalSl, setModalSl] = useState('')

  // Reset form price & clamp leverage when switching instrument
  useEffect(() => {
    if (ticker?.last) {
      setPrice(ticker.last.toFixed(priceDec))
      if (leverage > ticker.lever) {
        setLeverage(Math.min(10, ticker.lever))
      }
    }
  }, [instId])

  const loadUserTradeData = useCallback(async () => {
    try {
      const [pos, pend, hist] = await Promise.all([
        apiGet<Position[]>('/api/v5/account/positions'),
        apiGet<Order[]>('/api/v5/trade/orders-pending'),
        apiGet<Order[]>('/api/v5/trade/orders-history'),
      ])
      setPositions(pos)
      setPendingOrders(pend)
      setHistoryOrders(hist)
    } catch {
      // ignore transient error
    }
  }, [])

  // Subscribe to OrderBook & Trades WS for selected instrument
  useEffect(() => {
    let active = true
    Promise.all([
      apiGet<OrderBookSnapshot>(`/api/v5/market/books?instId=${encodeURIComponent(instId)}&sz=15`),
      apiGet<TradeItem[]>(`/api/v5/market/trades?instId=${encodeURIComponent(instId)}&limit=35`),
    ])
      .then(([b, tr]) => {
        if (!active) return
        setBook(b)
        setTrades(tr)
      })
      .catch(() => {})

    loadUserTradeData()

    exchangeWS.subscribe('books', instId)
    exchangeWS.subscribe('trades', instId)
    exchangeWS.subscribe('orders', instId)

    const off = exchangeWS.onMessage((msg) => {
      if (msg.arg.instId !== instId) return
      if (msg.arg.channel === 'books') {
        setBook(msg.data)
      } else if (msg.arg.channel === 'trades') {
        setTrades((prev) => [msg.data, ...prev.slice(0, 39)])
      } else if (msg.arg.channel === 'orders') {
        loadUserTradeData()
      }
    })

    const timer = window.setInterval(loadUserTradeData, 3500)
    return () => {
      active = false
      off()
      exchangeWS.unsubscribe('books', instId)
      exchangeWS.unsubscribe('trades', instId)
      window.clearInterval(timer)
    }
  }, [instId, loadUserTradeData])

  // Funding countdown
  const [fundingCountdown, setFundingCountdown] = useState('04:12:00')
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

  // Available trading balance
  const availQuote = useMemo(() => {
    const b = overview?.balances.find((x) => x.bucket === 'trading' && x.ccy === (ticker?.quoteCcy || 'USDT'))
    return b?.availBal || 0
  }, [overview, ticker?.quoteCcy])

  const availBase = useMemo(() => {
    const b = overview?.balances.find((x) => x.bucket === 'trading' && x.ccy === (ticker?.baseCcy || 'BTC'))
    return b?.availBal || 0
  }, [overview, ticker?.baseCcy])

  const effectivePx = orderType === 'market' ? ticker?.last || 0 : parseFloat(price) || ticker?.last || 0
  const qtyNum = parseFloat(size) || 0
  const estNotional = effectivePx * qtyNum
  const estMargin = isDeriv ? estNotional / Math.max(1, leverage) : estNotional
  const estLiqPx = useMemo(() => {
    if (!isDeriv || effectivePx <= 0) return 0
    const mmr = 0.005
    if (side === 'buy') return Math.max(0, effectivePx * (1 - 1 / leverage + mmr))
    return effectivePx * (1 + 1 / leverage - mmr)
  }, [isDeriv, effectivePx, leverage, side])

  const applyPercent = (pct: number) => {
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

  const handleSubmitOrder = async (customSide?: 'buy' | 'sell', customPosSide?: 'long' | 'short') => {
    const ordSide = customSide || side
    const ordPosSide = isDeriv ? customPosSide || (ordSide === 'buy' ? 'long' : 'short') : 'net'
    if (qtyNum <= 0) {
      notify(t('请输入有效的下单数量', 'Enter a valid order size'), 'error')
      return
    }
    setSubmitting(true)
    try {
      const body: Record<string, any> = {
        instId,
        side: ordSide,
        posSide: ordPosSide,
        tdMode: isDeriv ? marginMode : 'cash',
        ordType: orderType,
        px: orderType === 'market' ? 0 : parseFloat(price) || ticker?.last || 0,
        sz: qtyNum,
        lever: isDeriv ? leverage : 1,
        reduceOnly,
      }
      if (orderType === 'trigger') {
        const tp = parseFloat(triggerPx) || ticker?.last || 0
        body.triggerPx = tp
        body.triggerDir = tp >= (ticker?.last || 0) ? 'gte' : 'lte'
      }
      if (orderType === 'trailing_stop') {
        body.callbackRatio = (parseFloat(callbackRatio) || 1.5) / 100
      }
      if (orderType === 'iceberg') {
        body.visibleSz = parseFloat(visibleSz) || qtyNum * 0.25
      }
      if (enableTPSL) {
        if (parseFloat(tpPx) > 0) body.tpTriggerPx = parseFloat(tpPx)
        if (parseFloat(slPx) > 0) body.slTriggerPx = parseFloat(slPx)
      }

      const res = await apiPost<{ order: Order; trades: TradeItem[] }>('/api/v5/trade/order', body)
      notify(
        t(
          `委托成功：${instId} ${ordSide === 'buy' ? '买入/做多' : '卖出/做空'} ${qtyNum} (${res.order.state})`,
          `Order ${res.order.state}: ${ordSide.toUpperCase()} ${qtyNum} ${instId}`
        )
      )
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
      notify(t('已撤单', 'Order canceled'), 'info')
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleCancelAll = async () => {
    try {
      const r = await apiPost<{ canceled: number }>('/api/v5/trade/cancel-all', { instId })
      notify(t(`已批量撤销 ${r.canceled} 笔委托`, `Canceled ${r.canceled} orders`), 'info')
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleClosePosition = async (pos: Position, ratio = 1) => {
    try {
      await apiPost('/api/v5/trade/close-position', { instId: pos.instId, posSide: pos.posSide, ratio })
      notify(t(`已市价平仓 ${pos.instId} (${Math.round(ratio * 100)}%)`, `Closed ${pos.instId} position`))
      await Promise.all([loadUserTradeData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleAddMargin = async (pos: Position, delta: number) => {
    try {
      await apiPost('/api/v5/account/position-margin', { instId: pos.instId, posSide: pos.posSide, delta })
      notify(t(`已追加保证金 ${delta} USDT`, `Added ${delta} USDT margin`))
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
      notify(t('止盈止损设置已生效', 'TP/SL updated'))
      setTpslPos(null)
      await loadUserTradeData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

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

  return (
    <div className="max-w-[1680px] mx-auto px-2 py-2 pb-20 space-y-2">
      {/* Top Instrument Stats Bar */}
      <div className="okx-panel rounded-xl px-3 py-2 flex flex-wrap items-center justify-between gap-3 relative">
        <div className="flex items-center gap-3">
          <div className="relative">
            <button
              onClick={() => setPickerOpen((v) => !v)}
              className="flex items-center gap-2 px-2.5 py-1.5 rounded-lg bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] transition"
            >
              <span className="font-black text-base tracking-tight">{instId}</span>
              <span className="text-[10px] px-1.5 py-0.5 rounded bg-[#bcff2f]/20 text-[#bcff2f] font-bold">
                {ticker?.instType || 'SWAP'}
              </span>
              <ChevronDown className="w-4 h-4 text-[var(--text-tertiary)]" />
            </button>

            {pickerOpen && (
              <div className="absolute left-0 top-12 z-50 w-[340px] sm:w-[400px] okx-panel rounded-xl shadow-2xl p-3 border border-[var(--border-strong)]">
                <div className="flex items-center gap-2 mb-2">
                  <div className="relative flex-1">
                    <Search className="w-3.5 h-3.5 text-[var(--text-tertiary)] absolute left-2.5 top-2" />
                    <input
                      value={pickerSearch}
                      onChange={(e) => setPickerSearch(e.target.value)}
                      placeholder={t('搜索交易对...', 'Search instrument...')}
                      className="okx-input w-full pl-8 pr-2 py-1 rounded-lg text-xs"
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
                      className={`px-2 py-0.5 rounded font-semibold ${
                        pickerTab === tb ? 'bg-[#bcff2f] text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)]'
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
                      <div className="text-left">
                        <div className="font-bold">{tk.instId}</div>
                        <div className="text-[10px] text-[var(--text-tertiary)]">{tk.name} · {tk.lever}x</div>
                      </div>
                      <div className="text-right font-mono tabular-nums">
                        <div>{fmtPrice(tk.last, tk.priceDec)}</div>
                        <div className={tk.changePct24h >= 0 ? 'text-up' : 'text-down'}>
                          {tk.changePct24h >= 0 ? '+' : ''}
                          {tk.changePct24h.toFixed(2)}%
                        </div>
                      </div>
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          <button
            onClick={() => toggleFavorite(instId)}
            className="text-[var(--text-tertiary)] hover:text-yellow-400"
            title="Favorite"
          >
            <Star className={`w-4 h-4 ${user?.favorites?.includes(instId) ? 'fill-yellow-400 text-yellow-400' : ''}`} />
          </button>

          <div className="flex items-baseline gap-2">
            <span className={`text-xl font-black font-mono tabular-nums ${up ? 'text-up' : 'text-down'}`}>
              {fmtPrice(ticker?.last, priceDec)}
            </span>
            <span className={`text-xs font-bold tabular-nums ${up ? 'text-up' : 'text-down'}`}>
              {up ? '+' : ''}
              {(ticker?.changePct24h ?? 0).toFixed(2)}%
            </span>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-4 text-[11px] tabular-nums">
          {isDeriv && (
            <>
              <div>
                <div className="text-[var(--text-tertiary)]">{t('标记价格', 'Mark')}</div>
                <div className="font-mono font-semibold">{fmtPrice(ticker?.markPx, priceDec)}</div>
              </div>
              <div>
                <div className="text-[var(--text-tertiary)]">{t('指数价格', 'Index')}</div>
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
            <div className="text-[var(--text-tertiary)]">{t('24h 成交额', '24h Vol')}</div>
            <div className="font-mono font-semibold">${fmtCompact(ticker?.volCcy24h)}</div>
          </div>
        </div>
      </div>

      {/* Main 3-Column Trading Workspace */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-2">
        {/* Left/Center: K-Line Chart + Bottom Positions/Orders */}
        <div className="lg:col-span-7 xl:col-span-7 flex flex-col gap-2">
          <div className="okx-panel rounded-xl overflow-hidden h-[430px] sm:h-[470px]">
            <KlineChart instId={instId} priceDec={priceDec} book={book} />
          </div>

          {/* Bottom Orders & Positions Workspace */}
          <div className="okx-panel rounded-xl p-3 min-h-[250px]">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-2 mb-2">
              <div className="flex items-center gap-1.5 text-xs">
                {(
                  [
                    { id: 'positions', label: `${t('当前仓位', 'Positions')} (${positions.length})` },
                    { id: 'pending', label: `${t('当前委托', 'Open Orders')} (${pendingOrders.length})` },
                    { id: 'history', label: `${t('历史委托', 'Order History')} (${historyOrders.length})` },
                    { id: 'assets', label: t('交易资产', 'Balances') },
                  ] as const
                ).map((tb) => (
                  <button
                    key={tb.id}
                    onClick={() => setBottomTab(tb.id)}
                    className={`px-2.5 py-1 rounded-md font-semibold transition ${
                      bottomTab === tb.id
                        ? 'bg-[#bcff2f]/15 text-[#bcff2f]'
                        : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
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
                  <Trash2 className="w-3 h-3" />
                  {t('一键全撤', 'Cancel All')}
                </button>
              )}
            </div>

            {bottomTab === 'positions' && (
              <div className="overflow-x-auto">
                {positions.length === 0 ? (
                  <div className="py-10 text-center text-xs text-[var(--text-tertiary)]">
                    {t('暂无合约持仓 · 右侧选择永续/交割合约即可开仓体验 125x 全/逐仓杠杆与强平计算', 'No open positions. Place a Perpetual/Futures order on the right.')}
                  </div>
                ) : (
                  <table className="w-full text-xs tabular-nums">
                    <thead>
                      <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                        <th className="text-left pb-2">{t('合约', 'Contract')}</th>
                        <th className="text-right pb-2">{t('持仓量', 'Size')}</th>
                        <th className="text-right pb-2">{t('开仓均价 / 标记价', 'Entry / Mark')}</th>
                        <th className="text-right pb-2">{t('预估强平价', 'Liq. Price')}</th>
                        <th className="text-right pb-2">{t('保证金 / 维持率', 'Margin / MMR')}</th>
                        <th className="text-right pb-2">{t('未实现盈亏 (ROE)', 'Unrealized PnL')}</th>
                        <th className="text-right pb-2">{t('操作', 'Actions')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-subtle)]/50">
                      {positions.map((p) => {
                        const pnlUp = p.upl >= 0
                        return (
                          <tr key={p.posId}>
                            <td className="py-2.5">
                              <div className="font-bold flex items-center gap-1.5">
                                <span className={`px-1.5 py-0.5 rounded text-[10px] ${p.posSide === 'long' ? 'bg-up/20 text-up' : 'bg-down/20 text-down'}`}>
                                  {p.posSide === 'long' ? t('多', 'L') : t('空', 'S')} {p.lever}x
                                </span>
                                <span>{p.instId}</span>
                              </div>
                              <div className="text-[10px] text-[var(--text-tertiary)] mt-0.5 flex items-center gap-2">
                                <span>{p.mgnMode === 'cross' ? t('全仓', 'Cross') : t('逐仓', 'Isolated')}</span>
                                <span>ADL: {'▮'.repeat(p.adl)}{'▯'.repeat(Math.max(0, 5 - p.adl))}</span>
                              </div>
                            </td>
                            <td className="text-right font-mono font-semibold">{p.pos.toFixed(4)}</td>
                            <td className="text-right font-mono">
                              <div>{fmtPrice(p.avgPx, 2)}</div>
                              <div className="text-[var(--text-tertiary)]">{fmtPrice(p.markPx, 2)}</div>
                            </td>
                            <td className="text-right font-mono text-amber-400 font-semibold">{fmtPrice(p.liqPx, 2)}</td>
                            <td className="text-right font-mono">
                              <div>{fmtUSD(p.margin)}</div>
                              <div className="text-[10px] text-[var(--text-tertiary)]">
                                {p.tpTriggerPx ? `TP ${p.tpTriggerPx}` : ''} {p.slTriggerPx ? `SL ${p.slTriggerPx}` : ''}
                              </div>
                            </td>
                            <td className={`text-right font-mono font-bold ${pnlUp ? 'text-up' : 'text-down'}`}>
                              <div>{pnlUp ? '+' : ''}{fmtUSD(p.upl)}</div>
                              <div className="text-[10px]">{pnlUp ? '+' : ''}{p.uplRatio.toFixed(2)}%</div>
                            </td>
                            <td className="text-right">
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
                                >
                                  +$200
                                </button>
                                <button
                                  onClick={() => handleClosePosition(p, 1)}
                                  className="px-2 py-1 rounded bg-down/20 text-down hover:bg-down hover:text-white font-semibold text-[11px]"
                                >
                                  {t('市价全平', 'Close')}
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
                  <div className="py-10 text-center text-xs text-[var(--text-tertiary)]">{t('暂无挂单委托', 'No open orders')}</div>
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
                            <span className={o.side === 'buy' ? 'text-up font-semibold' : 'text-down font-semibold'}>
                              {o.side.toUpperCase()}
                            </span>{' '}
                            <span className="text-[var(--text-tertiary)]">{o.ordType}</span>
                          </td>
                          <td className="text-right font-mono">{o.triggerPx ? `Trig ${o.triggerPx}` : fmtPrice(o.px, 2)}</td>
                          <td className="text-right font-mono">{o.accFillSz.toFixed(4)} / {o.sz.toFixed(4)}</td>
                          <td className="text-right text-amber-400">{o.state}</td>
                          <td className="text-right">
                            <button
                              onClick={() => handleCancelOrder(o)}
                              className="px-2 py-0.5 rounded bg-down/20 text-down hover:bg-down hover:text-white font-semibold"
                            >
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

            {bottomTab === 'history' && (
              <div className="overflow-x-auto max-h-56 overflow-y-auto">
                <table className="w-full text-xs tabular-nums">
                  <thead>
                    <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                      <th className="text-left pb-2">{t('时间', 'Time')}</th>
                      <th className="text-left pb-2">{t('交易对', 'Pair')}</th>
                      <th className="text-left pb-2">{t('方向 / 类型', 'Side / Type')}</th>
                      <th className="text-right pb-2">{t('成交均价', 'Avg Px')}</th>
                      <th className="text-right pb-2">{t('数量', 'Size')}</th>
                      <th className="text-right pb-2">{t('手续费', 'Fee')}</th>
                      <th className="text-right pb-2">{t('状态', 'State')}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--border-subtle)]/50">
                    {historyOrders.slice(0, 30).map((o) => (
                      <tr key={o.ordId}>
                        <td className="py-1.5 text-[var(--text-tertiary)]">{new Date(o.cTime).toLocaleTimeString()}</td>
                        <td className="font-bold">{o.instId}</td>
                        <td>
                          <span className={o.side === 'buy' ? 'text-up' : 'text-down'}>{o.side.toUpperCase()}</span>{' '}
                          <span className="text-[var(--text-tertiary)]">{o.ordType}</span>
                        </td>
                        <td className="text-right font-mono">{fmtPrice(o.avgPx || o.px, 2)}</td>
                        <td className="text-right font-mono">{o.accFillSz.toFixed(4)} / {o.sz.toFixed(4)}</td>
                        <td className="text-right font-mono text-[var(--text-tertiary)]">{o.fee.toFixed(4)}</td>
                        <td className="text-right">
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
                    <div key={b.ccy} className="okx-card rounded-lg p-2.5 text-xs">
                      <div className="flex items-center justify-between font-bold">
                        <span>{b.ccy}</span>
                        <span className="text-[10px] text-[#bcff2f]">Haircut {Math.round(b.disEqRatio * 100)}%</span>
                      </div>
                      <div className="font-mono mt-1 tabular-nums">{t('可用', 'Avail')}: {b.availBal.toFixed(4)}</div>
                      <div className="font-mono text-[var(--text-tertiary)] tabular-nums">
                        {t('冻结', 'Frozen')}: {b.frozenBal.toFixed(4)} · {fmtUSD(b.eqUsd)}
                      </div>
                    </div>
                  ))}
              </div>
            )}
          </div>
        </div>

        {/* Middle Column: L2 Order Book & Recent Trades */}
        <div className="lg:col-span-2 xl:col-span-2 okx-panel rounded-xl p-2.5 flex flex-col h-[730px]">
          <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-2 mb-2 text-xs">
            <div className="flex gap-2">
              <button
                onClick={() => setBookTab('book')}
                className={`font-bold ${bookTab === 'book' ? 'text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}
              >
                {t('盘口深度', 'Order Book')}
              </button>
              <button
                onClick={() => setBookTab('trades')}
                className={`font-bold ${bookTab === 'trades' ? 'text-[var(--text-primary)]' : 'text-[var(--text-tertiary)]'}`}
              >
                {t('实时成交', 'Trades')}
              </button>
            </div>
            {book && (
              <span className="text-[10px] text-[var(--text-tertiary)] font-mono">
                {book.spreadBps.toFixed(1)}bps
              </span>
            )}
          </div>

          {bookTab === 'book' ? (
            <div className="flex-1 flex flex-col justify-between text-[11px] font-mono tabular-nums overflow-hidden">
              <div className="grid grid-cols-3 text-[10px] text-[var(--text-tertiary)] pb-1">
                <span>{t('价格', 'Price')}</span>
                <span className="text-right">{t('数量', 'Size')}</span>
                <span className="text-right">{t('累计', 'Total')}</span>
              </div>

              {/* Asks (Reversed so lowest ask is right above mid price) */}
              <div className="flex-1 flex flex-col justify-end gap-[2px] overflow-hidden">
                {[...(book?.asks || [])]
                  .slice(0, 12)
                  .reverse()
                  .map((lvl, idx) => (
                    <button
                      key={`a-${idx}`}
                      onClick={() => setPrice(lvl.px.toFixed(priceDec))}
                      className="relative grid grid-cols-3 py-[2px] px-1 hover:bg-white/5 text-left rounded"
                    >
                      <span
                        className="absolute right-0 top-0 bottom-0 bg-down/15 pointer-events-none"
                        style={{ width: `${Math.min(100, (lvl.total / maxBookTotal) * 100)}%` }}
                      />
                      <span className="text-down relative z-10">{fmtPrice(lvl.px, priceDec)}</span>
                      <span className="text-right relative z-10">{lvl.sz.toFixed(Math.min(3, sizeDec))}</span>
                      <span className="text-right text-[var(--text-tertiary)] relative z-10">{lvl.total.toFixed(2)}</span>
                    </button>
                  ))}
              </div>

              {/* Mid Price Divider + Bid/Ask Ratio */}
              <div className="my-2 py-1.5 px-2 rounded-lg bg-[var(--bg-lv2)] border border-[var(--border-subtle)]">
                <div className="flex items-center justify-between">
                  <span className={`text-sm font-black ${up ? 'text-up' : 'text-down'}`}>
                    {fmtPrice(ticker?.last, priceDec)}
                  </span>
                  <span className="text-[10px] text-[var(--text-tertiary)]">
                    Mark {fmtPrice(ticker?.markPx, priceDec)}
                  </span>
                </div>
                <div className="mt-1.5 flex items-center gap-1 text-[10px]">
                  <span className="text-up font-bold">B {Math.round((book?.bidRatio ?? 0.5) * 100)}%</span>
                  <div className="flex-1 h-1.5 rounded-full overflow-hidden flex bg-down/30">
                    <div className="bg-up h-full" style={{ width: `${(book?.bidRatio ?? 0.5) * 100}%` }} />
                  </div>
                  <span className="text-down font-bold">{Math.round((1 - (book?.bidRatio ?? 0.5)) * 100)}% S</span>
                </div>
              </div>

              {/* Bids */}
              <div className="flex-1 flex flex-col gap-[2px] overflow-hidden">
                {(book?.bids || []).slice(0, 12).map((lvl, idx) => (
                  <button
                    key={`b-${idx}`}
                    onClick={() => setPrice(lvl.px.toFixed(priceDec))}
                    className="relative grid grid-cols-3 py-[2px] px-1 hover:bg-white/5 text-left rounded"
                  >
                    <span
                      className="absolute right-0 top-0 bottom-0 bg-up/15 pointer-events-none"
                      style={{ width: `${Math.min(100, (lvl.total / maxBookTotal) * 100)}%` }}
                    />
                    <span className="text-up relative z-10">{fmtPrice(lvl.px, priceDec)}</span>
                    <span className="text-right relative z-10">{lvl.sz.toFixed(Math.min(3, sizeDec))}</span>
                    <span className="text-right text-[var(--text-tertiary)] relative z-10">{lvl.total.toFixed(2)}</span>
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <div className="flex-1 overflow-y-auto text-[11px] font-mono tabular-nums space-y-1">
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

        {/* Right Column: OKX Pro Order Entry Panel */}
        <div className="lg:col-span-3 xl:col-span-3 okx-panel rounded-xl p-3.5 flex flex-col justify-between h-fit lg:min-h-[730px]">
          <div className="space-y-3">
            {/* Cross/Isolated + Leverage Controls */}
            {isDeriv ? (
              <div className="grid grid-cols-2 gap-2">
                <div className="flex rounded-lg bg-[var(--bg-lv2)] p-0.5 text-xs">
                  <button
                    onClick={() => setMarginMode('cross')}
                    className={`flex-1 py-1.5 rounded-md font-bold transition ${
                      marginMode === 'cross' ? 'bg-[var(--bg-lv3)] text-white' : 'text-[var(--text-tertiary)]'
                    }`}
                  >
                    {t('全仓', 'Cross')}
                  </button>
                  <button
                    onClick={() => setMarginMode('isolated')}
                    className={`flex-1 py-1.5 rounded-md font-bold transition ${
                      marginMode === 'isolated' ? 'bg-[var(--bg-lv3)] text-white' : 'text-[var(--text-tertiary)]'
                    }`}
                  >
                    {t('逐仓', 'Isolated')}
                  </button>
                </div>

                <div className="flex items-center justify-between px-2.5 rounded-lg bg-[var(--bg-lv2)] border border-[var(--border-subtle)] text-xs">
                  <span className="text-[var(--text-tertiary)]">{t('杠杆', 'Lev')}</span>
                  <select
                    value={leverage}
                    onChange={(e) => setLeverage(Number(e.target.value))}
                    className="bg-transparent font-black text-[#bcff2f] outline-none"
                  >
                    {[1, 2, 3, 5, 10, 20, 35, 50, 75, 100, 125]
                      .filter((x) => x <= (ticker?.lever || 125))
                      .map((lv) => (
                        <option key={lv} value={lv} className="bg-[#121212] text-white">
                          {lv}x
                        </option>
                      ))}
                  </select>
                </div>
              </div>
            ) : (
              <div className="flex items-center justify-between text-xs px-2.5 py-1.5 rounded-lg bg-[var(--bg-lv2)]">
                <span className="text-[var(--text-tertiary)]">{t('账户模式', 'Account')}</span>
                <span className="font-bold text-[#bcff2f]">{t('统一账户 · 现货模式', 'Unified Spot')}</span>
              </div>
            )}

            {/* Buy / Sell Segmented Tabs */}
            <div className="grid grid-cols-2 gap-1.5 bg-[var(--bg-lv2)] p-1 rounded-xl">
              <button
                onClick={() => {
                  setSide('buy')
                  setPosSide('long')
                }}
                className={`py-2 rounded-lg text-xs font-black transition ${
                  side === 'buy' ? 'bg-up text-white shadow' : 'text-[var(--text-secondary)] hover:text-white'
                }`}
              >
                {isDeriv ? t('开多 / 买入', 'Buy / Long') : t('买入', 'Buy')}
              </button>
              <button
                onClick={() => {
                  setSide('sell')
                  setPosSide('short')
                }}
                className={`py-2 rounded-lg text-xs font-black transition ${
                  side === 'sell' ? 'bg-down text-white shadow' : 'text-[var(--text-secondary)] hover:text-white'
                }`}
              >
                {isDeriv ? t('开空 / 卖出', 'Sell / Short') : t('卖出', 'Sell')}
              </button>
            </div>

            {/* Order Type Selector (All OKX Pro Order Types) */}
            <div className="flex flex-wrap gap-1 text-[11px]">
              {[
                { id: 'limit', label: t('限价', 'Limit') },
                { id: 'market', label: t('市价', 'Market') },
                { id: 'post_only', label: 'Post-Only' },
                { id: 'ioc', label: 'IOC' },
                { id: 'fok', label: 'FOK' },
                { id: 'trigger', label: t('计划委托', 'Trigger') },
                { id: 'trailing_stop', label: t('跟踪委托', 'Trailing') },
                { id: 'iceberg', label: t('冰山', 'Iceberg') },
                { id: 'twap', label: 'TWAP' },
              ].map((ot) => (
                <button
                  key={ot.id}
                  onClick={() => setOrderType(ot.id)}
                  className={`px-2 py-1 rounded font-semibold transition ${
                    orderType === ot.id
                      ? 'bg-[#bcff2f] text-black'
                      : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-white'
                  }`}
                >
                  {ot.label}
                </button>
              ))}
            </div>

            {/* Available Balance */}
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--text-tertiary)]">{t('可用余额', 'Available')}</span>
              <span className="font-mono font-semibold tabular-nums">
                {isDeriv || side === 'buy'
                  ? `${availQuote.toLocaleString('en-US', { maximumFractionDigits: 2 })} ${ticker?.quoteCcy || 'USDT'}`
                  : `${availBase.toFixed(4)} ${ticker?.baseCcy || 'BTC'}`}
              </span>
            </div>

            {/* Conditional Trigger / Trailing / Iceberg Extra Inputs */}
            {orderType === 'trigger' && (
              <div>
                <label className="text-[11px] text-[var(--text-tertiary)] block mb-1">{t('触发价 (USDT)', 'Trigger Price')}</label>
                <input
                  value={triggerPx}
                  onChange={(e) => setTriggerPx(e.target.value)}
                  placeholder={fmtPrice(ticker?.last, priceDec)}
                  className="okx-input w-full px-3 py-2 rounded-lg text-xs font-mono"
                />
              </div>
            )}

            {orderType === 'trailing_stop' && (
              <div>
                <label className="text-[11px] text-[var(--text-tertiary)] block mb-1">{t('回调幅度 (%)', 'Callback Ratio (%)')}</label>
                <input
                  value={callbackRatio}
                  onChange={(e) => setCallbackRatio(e.target.value)}
                  className="okx-input w-full px-3 py-2 rounded-lg text-xs font-mono"
                />
              </div>
            )}

            {orderType === 'iceberg' && (
              <div>
                <label className="text-[11px] text-[var(--text-tertiary)] block mb-1">{t('单笔可见数量 (冰山切片)', 'Visible Iceberg Slice')}</label>
                <input
                  value={visibleSz}
                  onChange={(e) => setVisibleSz(e.target.value)}
                  placeholder={(qtyNum * 0.25).toFixed(4)}
                  className="okx-input w-full px-3 py-2 rounded-lg text-xs font-mono"
                />
              </div>
            )}

            {/* Price Input */}
            <div>
              <div className="flex justify-between text-[11px] text-[var(--text-tertiary)] mb-1">
                <span>{t('委托价格', 'Price')} ({ticker?.quoteCcy || 'USDT'})</span>
                {orderType !== 'market' && (
                  <button
                    onClick={() => ticker?.last && setPrice(ticker.last.toFixed(priceDec))}
                    className="text-[#bcff2f] hover:underline"
                  >
                    {t('最新价', 'Last')}
                  </button>
                )}
              </div>
              <input
                disabled={orderType === 'market'}
                value={orderType === 'market' ? t('以市场最优价成交', 'Best Market Price') : price}
                onChange={(e) => setPrice(e.target.value)}
                className="okx-input w-full px-3 py-2 rounded-lg text-xs font-mono disabled:opacity-60"
              />
            </div>

            {/* Size Input */}
            <div>
              <div className="flex justify-between text-[11px] text-[var(--text-tertiary)] mb-1">
                <span>{t('委托数量', 'Amount')} ({ticker?.baseCcy || 'BTC'})</span>
                <span className="font-mono">≈ {fmtUSD(estNotional)}</span>
              </div>
              <input
                value={size}
                onChange={(e) => setSize(e.target.value)}
                className="okx-input w-full px-3 py-2 rounded-lg text-xs font-mono"
              />
            </div>

            {/* Quick Percentage Chips */}
            <div className="grid grid-cols-5 gap-1">
              {[10, 25, 50, 75, 100].map((pct) => (
                <button
                  key={pct}
                  onClick={() => applyPercent(pct)}
                  className="py-1 rounded bg-[var(--bg-lv2)] hover:bg-[#bcff2f] hover:text-black text-[11px] font-bold transition"
                >
                  {pct}%
                </button>
              ))}
            </div>

            {/* TP / SL & Reduce Only */}
            <div className="space-y-2 pt-1">
              <div className="flex items-center justify-between text-xs">
                <label className="flex items-center gap-1.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={enableTPSL}
                    onChange={(e) => setEnableTPSL(e.target.checked)}
                    className="accent-[#bcff2f]"
                  />
                  <span>{t('止盈 / 止损 (TP/SL)', 'Take Profit / Stop Loss')}</span>
                </label>
                {isDeriv && (
                  <label className="flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={reduceOnly}
                      onChange={(e) => setReduceOnly(e.target.checked)}
                      className="accent-[#bcff2f]"
                    />
                    <span>{t('只减仓', 'Reduce Only')}</span>
                  </label>
                )}
              </div>

              {enableTPSL && (
                <div className="grid grid-cols-2 gap-2">
                  <input
                    value={tpPx}
                    onChange={(e) => setTpPx(e.target.value)}
                    placeholder={t('止盈触发价', 'TP Price')}
                    className="okx-input px-2.5 py-1.5 rounded-lg text-xs font-mono"
                  />
                  <input
                    value={slPx}
                    onChange={(e) => setSlPx(e.target.value)}
                    placeholder={t('止损触发价', 'SL Price')}
                    className="okx-input px-2.5 py-1.5 rounded-lg text-xs font-mono"
                  />
                </div>
              )}
            </div>

            {/* Cost & Risk Preview */}
            <div className="okx-card rounded-xl p-2.5 space-y-1 text-[11px] tabular-nums">
              <div className="flex justify-between">
                <span className="text-[var(--text-tertiary)]">{isDeriv ? t('预计所需保证金', 'Est. Margin') : t('预计成交额', 'Est. Total')}</span>
                <span className="font-mono font-bold">{fmtUSD(estMargin)}</span>
              </div>
              {isDeriv && (
                <div className="flex justify-between">
                  <span className="text-[var(--text-tertiary)]">{t('预估强平价', 'Est. Liq Price')}</span>
                  <span className="font-mono text-amber-400 font-bold">{fmtPrice(estLiqPx, priceDec)}</span>
                </div>
              )}
              <div className="flex justify-between">
                <span className="text-[var(--text-tertiary)]">{t('预估手续费 (VIP)', 'Est. Fee')}</span>
                <span className="font-mono">{fmtUSD(estNotional * (isDeriv ? 0.0005 : 0.001))}</span>
              </div>
            </div>

            {/* Primary Submit CTA */}
            <button
              disabled={submitting}
              onClick={() => handleSubmitOrder()}
              className={`w-full py-3 rounded-xl font-black text-sm transition shadow-lg disabled:opacity-50 ${
                side === 'buy'
                  ? 'bg-up hover:brightness-110 text-white'
                  : 'bg-down hover:brightness-110 text-white'
              }`}
            >
              {submitting
                ? t('撮合提交中...', 'Matching...')
                : isDeriv
                ? side === 'buy'
                  ? t(`买入开多 ${ticker?.baseCcy || ''} (${leverage}x)`, `Buy / Long ${ticker?.baseCcy || ''} (${leverage}x)`)
                  : t(`卖出开空 ${ticker?.baseCcy || ''} (${leverage}x)`, `Sell / Short ${ticker?.baseCcy || ''} (${leverage}x)`)
                : side === 'buy'
                ? t(`买入 ${ticker?.baseCcy || ''}`, `Buy ${ticker?.baseCcy || ''}`)
                : t(`卖出 ${ticker?.baseCcy || ''}`, `Sell ${ticker?.baseCcy || ''}`)}
            </button>
          </div>

          {/* Unified Margin Risk Footer */}
          <div className="mt-4 pt-3 border-t border-[var(--border-subtle)] text-[11px] space-y-1">
            <div className="flex items-center justify-between text-[var(--text-secondary)]">
              <span className="flex items-center gap-1">
                <ShieldAlert className="w-3.5 h-3.5 text-[#bcff2f]" />
                {t('统一账户保证金率', 'Unified Margin Health')}
              </span>
              <span className="text-up font-bold">安全 · 98.4%</span>
            </div>
            <div className="flex justify-between text-[var(--text-tertiary)] tabular-nums">
              <span>{t('有效保证金 (折算后)', 'Adj. Collateral')}</span>
              <span className="font-mono">{fmtUSD(overview?.adjEqUsd)}</span>
            </div>
          </div>
        </div>
      </div>

      {/* TP/SL Edit Modal */}
      {tpslPos && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-5 w-full max-w-sm space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-sm">{t('设置仓位止盈止损', 'Set Position TP / SL')} · {tpslPos.instId}</h3>
              <button onClick={() => setTpslPos(null)}><X className="w-4 h-4" /></button>
            </div>
            <div className="space-y-3 text-xs">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('止盈触发价 (Take Profit)', 'Take Profit Price')}</label>
                <input value={modalTp} onChange={(e) => setModalTp(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('止损触发价 (Stop Loss)', 'Stop Loss Price')}</label>
                <input value={modalSl} onChange={(e) => setModalSl(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
            </div>
            <button onClick={savePositionTPSL} className="w-full py-2.5 rounded-xl bg-[#bcff2f] text-black font-bold text-xs">
              {t('确认生效', 'Confirm TP/SL')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
