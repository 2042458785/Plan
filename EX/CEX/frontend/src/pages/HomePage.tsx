import React, { useEffect, useState } from 'react'
import {
  ArrowLeftRight,
  ArrowUpRight,
  Bot,
  Coins,
  CreditCard,
  ExternalLink,
  Eye,
  EyeOff,
  Flame,
  Gauge,
  Layers,
  Newspaper,
  ShieldCheck,
  TrendingDown,
  TrendingUp,
  Users,
  Wallet,
  Zap,
} from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, fmtCompact, fmtPrice, fmtUSD } from '../services/api'
import { FearGreedPoint, NewsItem, PageKey, Ticker } from '../types/exchange'
import { Sparkline } from '../components/Sparkline'
import { CoinIcon } from '../components/CoinIcon'

export const HomePage: React.FC = () => {
  const {
    overview,
    tickerList,
    openTrade,
    setPage,
    hideBalances,
    toggleHideBalances,
    demoMode,
    t,
  } = useExchange()

  const [boardTab, setBoardTab] = useState<'hot' | 'gainers' | 'losers' | 'swap'>('hot')
  const [news, setNews] = useState<NewsItem[]>([])
  const [fearGreed, setFearGreed] = useState<FearGreedPoint[]>([])

  useEffect(() => {
    apiGet<NewsItem[]>('/api/v5/public/news').then(setNews).catch(() => {})
    apiGet<FearGreedPoint[]>('/api/v5/public/fear-greed').then(setFearGreed).catch(() => {})
  }, [])

  const spotList = tickerList.filter((tk) => tk.instType === 'SPOT')
  const swapList = tickerList.filter((tk) => tk.instType === 'SWAP')
  const tickerRibbon = spotList.filter((x) => ['BTC-USDT', 'ETH-USDT', 'SOL-USDT', 'OKB-USDT', 'XRP-USDT', 'DOGE-USDT'].includes(x.instId))

  const displayedTickers: Ticker[] = (() => {
    if (boardTab === 'hot') return spotList.filter((x) => x.isHot).slice(0, 8)
    if (boardTab === 'gainers') return [...spotList].sort((a, b) => b.changePct24h - a.changePct24h).slice(0, 8)
    if (boardTab === 'losers') return [...spotList].sort((a, b) => a.changePct24h - b.changePct24h).slice(0, 8)
    return swapList.slice(0, 8)
  })()

  const quickTools: { key: PageKey; title: string; sub: string; icon: React.ReactNode }[] = [
    { key: 'p2p', title: t('C2C 买币', 'Buy Crypto'), sub: t('0 手续费蓝盾托管', 'Verified Escrow'), icon: <CreditCard className="w-5 h-5" /> },
    { key: 'trade', title: t('现货与永续', 'Spot & Perps'), sub: t('实盘深度 · 125x', 'Live Book · 125x'), icon: <Flame className="w-5 h-5" /> },
    { key: 'convert', title: t('零费闪兑', 'Convert'), sub: t('RFQ 10s 锁价成交', '0-Fee RFQ Swap'), icon: <ArrowLeftRight className="w-5 h-5" /> },
    { key: 'bots', title: t('策略机器人', 'Trading Bots'), sub: t('网格 · 马丁格尔 · 套利', 'Grid · DCA · Arb'), icon: <Bot className="w-5 h-5" /> },
    { key: 'copy', title: t('明星跟单', 'Copy Trading'), sub: t('一键镜像带单持仓', 'Mirror Top Traders'), icon: <Users className="w-5 h-5" /> },
    { key: 'options', title: t('欧式期权', 'Options'), sub: t('真实 IV 与到期收益图', 'Live IV & Payoff'), icon: <Layers className="w-5 h-5" /> },
    { key: 'events', title: t('事件合约', 'Event Contracts'), sub: t('30s~1H 实盘涨跌预测', '1.80x Live Binary'), icon: <Zap className="w-5 h-5 text-[#bcff2f]" /> },
    { key: 'earn', title: t('金融赚币', 'Earn & Loans'), sub: t('活期 · 质押 · 借币', 'Earn · Dual · Loans'), icon: <Coins className="w-5 h-5" /> },
    { key: 'assets', title: t('储备金证明', 'Proof of Reserves'), sub: t('SHA-256 默克尔验真', 'Merkle Verified'), icon: <ShieldCheck className="w-5 h-5" /> },
  ]

  const sectors = ['Layer1', 'DeFi', 'Layer2', 'Meme', 'Exchange', 'Payments', 'AI'].map((sec) => {
    const items = spotList.filter((s) => s.sector === sec)
    const avg = items.length ? items.reduce((acc, x) => acc + x.changePct24h, 0) / items.length : 0
    return { sector: sec, avg, count: items.length, leader: items[0] }
  })

  const pnlUp = (overview?.todayPnlUsd ?? 0) >= 0

  return (
    <div className="pb-20">
      {/* Live Global Ticker Ribbon */}
      <div className="border-b border-[var(--border-subtle)] bg-[var(--bg-lv0)]">
        <div className="max-w-[1440px] mx-auto px-4 py-2 flex items-center gap-6 overflow-x-auto text-xs font-mono tabular-nums">
          {tickerRibbon.map((tk) => {
            const up = tk.changePct24h >= 0
            return (
              <button
                key={tk.instId}
                onClick={() => openTrade(tk.instId)}
                className="flex items-center gap-2 shrink-0 hover:opacity-80 transition"
              >
                <CoinIcon ccy={tk.baseCcy} size={18} />
                <span className="font-sans font-bold text-[var(--text-primary)]">{tk.baseCcy}</span>
                <span>${fmtPrice(tk.last, tk.priceDec)}</span>
                <span className={up ? 'text-up' : 'text-down'}>
                  {up ? '+' : ''}{tk.changePct24h.toFixed(2)}%
                </span>
              </button>
            )
          })}
        </div>
      </div>

      <div className="max-w-[1440px] mx-auto px-4 py-7 space-y-6">
        {/* Authentic Minimalist OKX Obsidian Hero */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div className="lg:col-span-7 okx-panel rounded-2xl p-7 flex flex-col justify-between relative overflow-hidden">
            <div className="absolute -right-24 -top-24 w-64 h-64 rounded-full bg-white/[0.03] blur-3xl pointer-events-none" />
            <div>
              <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-[var(--bg-lv2)] border border-[var(--border-strong)] text-xs text-[var(--text-secondary)] mb-5">
                <span className="w-1.5 h-1.5 rounded-full bg-up animate-pulse" />
                {t('直连 OKX 全球实时行情 · 100%+ 默克尔树储备金证明', 'Direct Global OKX Market Feed · 100%+ Merkle Proof of Reserves')}
              </div>
              <h1 className="text-3xl sm:text-5xl font-black tracking-tight leading-[1.12]">
                {t('更快、更稳、更透明', 'Faster. Stronger. Transparent.')}
                <span className="block text-[var(--text-secondary)] text-xl sm:text-2xl font-semibold mt-2">
                  {t('机构级全功能数字资产交易终端', 'Institutional Crypto Trading Workstation')}
                </span>
              </h1>
              <p className="text-sm text-[var(--text-secondary)] mt-4 max-w-xl leading-relaxed">
                {t(
                  '真实全球实时盘口与历史 K 线、亚微秒级 FIFO 撮合引擎、现货/125x 永续合约、实时 IV 欧式期权、分片 TWAP 与网格策略、C2C 蓝盾担保与统一账户风控。',
                  'Real global L2 depth & K-line history, sub-microsecond FIFO matching, Spot & 125x Perps, live IV Options, TWAP & Grid Bots, P2P Escrow & Unified Margin.'
                )}
              </p>
            </div>
            <div className="flex flex-wrap gap-3 mt-7">
              <button
                onClick={() => openTrade('BTC-USDT-SWAP')}
                className="px-7 py-3 rounded-full okx-btn-primary text-sm flex items-center gap-1.5"
              >
                {t('进入专业交易终端', 'Start Trading')}
                <ArrowUpRight className="w-4 h-4" />
              </button>
              <button
                onClick={() => setPage('p2p')}
                className="px-6 py-3 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-strong)] font-semibold text-sm transition"
              >
                {t('C2C 零费率买币', 'Buy Crypto')}
              </button>
              <button
                onClick={() => setPage('bots')}
                className="px-6 py-3 rounded-full border border-[var(--border-strong)] hover:border-[var(--text-primary)] font-semibold text-sm transition"
              >
                {t('量化策略机器人', 'Trading Bots')}
              </button>
            </div>
          </div>

          {/* Right: Sleek Monochrome Equity Card */}
          <div className="lg:col-span-5 okx-panel rounded-2xl p-7 flex flex-col justify-between">
            <div>
              <div className="flex items-center justify-between text-xs text-[var(--text-secondary)]">
                <span className="flex items-center gap-1.5">
                  <Wallet className="w-4 h-4" />
                  {demoMode ? t('模拟交易总资产 (USD)', 'Demo Total Equity') : t('总资产估值 (实时市价核算)', 'Total Equity (Live Market)')}
                </span>
                <button onClick={toggleHideBalances} className="hover:text-[var(--text-primary)]">
                  {hideBalances ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                </button>
              </div>

              <div className="mt-3 flex items-baseline gap-3">
                <span className="text-3xl sm:text-4xl font-black font-mono tabular-nums">
                  {hideBalances ? '********' : fmtUSD(overview?.totalEqUsd)}
                </span>
                <span className="text-xs text-[var(--text-tertiary)] font-mono">
                  ≈ {hideBalances ? '***' : `${overview?.totalEqBtc?.toFixed(4) || '0.0000'} BTC`}
                </span>
              </div>

              <div className="mt-2 flex items-center gap-2 text-xs">
                <span className="text-[var(--text-tertiary)]">{t('实时浮动盈亏', 'Live Session PnL')}</span>
                <span className={`font-mono font-semibold tabular-nums ${pnlUp ? 'text-up' : 'text-down'}`}>
                  {pnlUp ? '+' : ''}{hideBalances ? '***' : fmtUSD(overview?.todayPnlUsd)} ({pnlUp ? '+' : ''}{(overview?.todayPnlPct ?? 0).toFixed(2)}%)
                </span>
              </div>

              <div className="grid grid-cols-3 gap-2.5 mt-6">
                <div className="okx-card rounded-xl p-3">
                  <div className="text-[11px] text-[var(--text-tertiary)]">{t('交易账户', 'Trading')}</div>
                  <div className="font-mono font-bold text-sm tabular-nums mt-1">
                    {hideBalances ? '****' : fmtUSD(overview?.tradingEqUsd)}
                  </div>
                </div>
                <div className="okx-card rounded-xl p-3">
                  <div className="text-[11px] text-[var(--text-tertiary)]">{t('资金账户', 'Funding')}</div>
                  <div className="font-mono font-bold text-sm tabular-nums mt-1">
                    {hideBalances ? '****' : fmtUSD(overview?.fundingEqUsd)}
                  </div>
                </div>
                <div className="okx-card rounded-xl p-3">
                  <div className="text-[11px] text-[var(--text-tertiary)]">{t('金融账户', 'Earn')}</div>
                  <div className="font-mono font-bold text-sm tabular-nums mt-1">
                    {hideBalances ? '****' : fmtUSD(overview?.earnEqUsd)}
                  </div>
                </div>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-2.5 mt-6">
              <button onClick={() => setPage('assets')} className="py-2.5 rounded-full okx-btn-primary text-xs">
                {t('充币', 'Deposit')}
              </button>
              <button onClick={() => setPage('assets')} className="py-2.5 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-strong)] font-semibold text-xs transition">
                {t('划转', 'Transfer')}
              </button>
              <button onClick={() => setPage('convert')} className="py-2.5 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-strong)] font-semibold text-xs transition">
                {t('闪兑', 'Convert')}
              </button>
            </div>
          </div>
        </div>

        {/* Clean 8-Module Ecosystem Grid */}
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
          {quickTools.map((tool) => (
            <button
              key={tool.title}
              onClick={() => setPage(tool.key)}
              className="okx-panel hover:border-[var(--border-strong)] hover:bg-[var(--bg-lv2)] rounded-xl p-4 text-left transition flex items-start gap-3"
            >
              <div className="p-2 rounded-lg bg-[var(--bg-lv2)] border border-[var(--border-subtle)] text-[var(--text-primary)]">
                {tool.icon}
              </div>
              <div>
                <div className="font-bold text-sm">{tool.title}</div>
                <div className="text-xs text-[var(--text-tertiary)] mt-0.5">{tool.sub}</div>
              </div>
            </button>
          ))}
        </div>

        {/* Live Market Table + Sector Heatmap & News */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div className="lg:col-span-8 okx-panel rounded-2xl p-5">
            <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
              <div className="flex items-center gap-1.5">
                {(
                  [
                    { id: 'hot', label: t('热门榜', 'Hot'), icon: <Flame className="w-3.5 h-3.5" /> },
                    { id: 'gainers', label: t('涨幅榜', 'Gainers'), icon: <TrendingUp className="w-3.5 h-3.5" /> },
                    { id: 'losers', label: t('跌幅榜', 'Losers'), icon: <TrendingDown className="w-3.5 h-3.5" /> },
                    { id: 'swap', label: t('永续合约', 'Perpetuals'), icon: <Layers className="w-3.5 h-3.5" /> },
                  ] as const
                ).map((tb) => (
                  <button
                    key={tb.id}
                    onClick={() => setBoardTab(tb.id)}
                    className={`px-3 py-1.5 rounded-full text-xs font-semibold flex items-center gap-1 transition ${
                      boardTab === tb.id
                        ? 'bg-white text-black'
                        : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                    }`}
                  >
                    {tb.icon}
                    {tb.label}
                  </button>
                ))}
              </div>
              <button onClick={() => setPage('markets')} className="text-xs text-[var(--text-secondary)] hover:text-white font-medium">
                {t('查看全部行情 →', 'All Markets →')}
              </button>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-xs text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                    <th className="text-left pb-2.5 font-medium">{t('交易对', 'Pair')}</th>
                    <th className="text-right pb-2.5 font-medium">{t('最新价', 'Last Price')}</th>
                    <th className="text-right pb-2.5 font-medium">{t('24h 涨跌', '24h Change')}</th>
                    <th className="text-right pb-2.5 font-medium hidden sm:table-cell">{t('24h 成交额', '24h Vol')}</th>
                    <th className="text-right pb-2.5 font-medium hidden md:table-cell">{t('走势', 'Trend')}</th>
                    <th className="text-right pb-2.5 font-medium">{t('操作', 'Action')}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-subtle)]/50">
                  {displayedTickers.map((tk) => {
                    const up = tk.changePct24h >= 0
                    return (
                      <tr
                        key={tk.instId}
                        onClick={() => openTrade(tk.instId)}
                        className="hover:bg-white/[0.03] cursor-pointer transition"
                      >
                        <td className="py-3">
                          <div className="flex items-center gap-2.5">
                            <CoinIcon ccy={tk.baseCcy} size={28} />
                            <div>
                              <div className="font-bold flex items-center gap-1.5">
                                <span>{tk.instId}</span>
                                {tk.instType === 'SWAP' && (
                                  <span className="text-[10px] px-1.5 py-0.5 rounded bg-[var(--bg-lv3)] text-[var(--text-secondary)]">
                                    {tk.lever}x
                                  </span>
                                )}
                              </div>
                              <div className="text-[11px] text-[var(--text-tertiary)]">{tk.name} · {tk.sector}</div>
                            </div>
                          </div>
                        </td>
                        <td className="text-right font-mono font-semibold tabular-nums">${fmtPrice(tk.last, tk.priceDec)}</td>
                        <td className="text-right">
                          <span className={`font-mono font-bold text-xs tabular-nums ${up ? 'text-up' : 'text-down'}`}>
                            {up ? '+' : ''}{tk.changePct24h.toFixed(2)}%
                          </span>
                        </td>
                        <td className="text-right font-mono text-xs text-[var(--text-secondary)] tabular-nums hidden sm:table-cell">
                          ${fmtCompact(tk.volCcy24h)}
                        </td>
                        <td className="text-right hidden md:table-cell">
                          <div className="inline-block">
                            <Sparkline data={tk.sparkline} positive={up} />
                          </div>
                        </td>
                        <td className="text-right">
                          <button
                            onClick={(e) => {
                              e.stopPropagation()
                              openTrade(tk.instId)
                            }}
                            className="px-3.5 py-1 rounded-full bg-[var(--bg-lv2)] hover:bg-white hover:text-black border border-[var(--border-strong)] text-xs font-semibold transition"
                          >
                            {t('交易', 'Trade')}
                          </button>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </div>

          <div className="lg:col-span-4 space-y-5">
            {/* Real Live Crypto Fear & Greed Index Gauge */}
            {fearGreed.length > 0 && (
              <div className="okx-panel rounded-2xl p-5">
                <div className="flex items-center justify-between mb-2">
                  <h3 className="font-bold text-sm flex items-center gap-1.5">
                    <Gauge className="w-4 h-4 text-[var(--text-secondary)]" />
                    {t('全球加密恐慌与贪婪指数', 'Crypto Fear & Greed Index')}
                  </h3>
                  <span className="text-[10px] text-[var(--text-tertiary)] font-mono">Live · Alternative.me</span>
                </div>
                <div className="flex items-center justify-between gap-4">
                  <FearGreedGauge value={fearGreed[0].value} label={fearGreed[0].classification} />
                  <div className="flex-1 space-y-1 text-xs">
                    <div className="flex justify-between">
                      <span className="text-[var(--text-tertiary)]">{t('今日', 'Today')}</span>
                      <b className="font-mono">{fearGreed[0].value} ({fearGreed[0].classification})</b>
                    </div>
                    {fearGreed[1] && (
                      <div className="flex justify-between">
                        <span className="text-[var(--text-tertiary)]">{t('昨日', 'Yesterday')}</span>
                        <span className="font-mono text-[var(--text-secondary)]">{fearGreed[1].value}</span>
                      </div>
                    )}
                    {fearGreed[6] && (
                      <div className="flex justify-between">
                        <span className="text-[var(--text-tertiary)]">{t('7 日前', '7d Ago')}</span>
                        <span className="font-mono text-[var(--text-secondary)]">{fearGreed[6].value}</span>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            )}

            <div className="okx-panel rounded-2xl p-5">
              <h3 className="font-bold text-sm mb-3">{t('实时板块热力图', 'Live Sector Heatmap')}</h3>
              <div className="grid grid-cols-2 gap-2">
                {sectors.map((s) => {
                  const up = s.avg >= 0
                  return (
                    <button
                      key={s.sector}
                      onClick={() => s.leader && openTrade(s.leader.instId)}
                      className={`p-3 rounded-xl border text-left transition ${
                        up
                          ? 'bg-[#00b865]/[0.07] border-[#00b865]/25 hover:border-[#00b865]/60'
                          : 'bg-[#f6465d]/[0.07] border-[#f6465d]/25 hover:border-[#f6465d]/60'
                      }`}
                    >
                      <div className="flex items-center justify-between text-xs font-bold">
                        <span>{s.sector}</span>
                        <span className={`font-mono ${up ? 'text-up' : 'text-down'}`}>
                          {up ? '+' : ''}{s.avg.toFixed(2)}%
                        </span>
                      </div>
                      <div className="text-[11px] text-[var(--text-tertiary)] mt-1">
                        {s.leader ? `${s.leader.baseCcy} · ${s.count} ${t('币种', 'pairs')}` : ''}
                      </div>
                    </button>
                  )
                })}
              </div>
            </div>

            <div className="okx-panel rounded-2xl p-5">
              <div className="flex items-center justify-between mb-3">
                <h3 className="font-bold text-sm flex items-center gap-1.5">
                  <Newspaper className="w-4 h-4 text-[var(--text-secondary)]" />
                  {t('市场快讯与动态', 'Market Intelligence')}
                </h3>
                <span className="text-[10px] text-up font-semibold">● LIVE</span>
              </div>
              <div className="space-y-3 max-h-[280px] overflow-y-auto pr-1">
                {news.map((n) => (
                  <div key={n.id} className="pb-3 border-b border-[var(--border-subtle)]/60 last:border-none last:pb-0">
                    <div className="flex items-center gap-1.5 mb-1">
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-[var(--bg-lv2)] text-[var(--text-secondary)] font-medium">
                        {n.source}
                      </span>
                      {n.coins.map((c) => (
                        <span key={c} className="text-[10px] text-[var(--text-tertiary)]">#{c}</span>
                      ))}
                    </div>
                    <div className="text-xs font-semibold leading-snug">
                      {n.url ? (
                        <a href={n.url} target="_blank" rel="noreferrer" className="hover:underline inline-flex items-start gap-1">
                          <span>{n.title}</span>
                          <ExternalLink className="w-3 h-3 shrink-0 mt-0.5 opacity-60" />
                        </a>
                      ) : (
                        n.title
                      )}
                    </div>
                    <div className="text-[11px] text-[var(--text-tertiary)] mt-1 line-clamp-2">{n.summary}</div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}

const FearGreedGauge: React.FC<{ value: number; label: string }> = ({ value, label }) => {
  const clamped = Math.max(0, Math.min(100, value))
  const angle = -90 + (clamped / 100) * 180
  const color = clamped <= 25 ? '#f6465d' : clamped <= 45 ? '#f59e0b' : clamped <= 55 ? '#a3a3a3' : '#00b865'
  return (
    <svg width="112" height="68" viewBox="0 0 120 72" className="shrink-0">
      <path d="M 12 60 A 48 48 0 0 1 108 60" fill="none" stroke="#242424" strokeWidth="9" strokeLinecap="round" />
      <path
        d="M 12 60 A 48 48 0 0 1 108 60"
        fill="none"
        stroke={color}
        strokeWidth="9"
        strokeLinecap="round"
        strokeDasharray={`${(clamped / 100) * 151} 151`}
      />
      <g transform={`translate(60, 60) rotate(${angle})`}>
        <line x1="0" y1="0" x2="0" y2="-36" stroke="#ffffff" strokeWidth="2" strokeLinecap="round" />
        <circle cx="0" cy="0" r="3.5" fill="#ffffff" />
      </g>
      <text x="60" y="52" textAnchor="middle" fill={color} fontSize="15" fontWeight="900" fontFamily="monospace">
        {clamped}
      </text>
      <text x="60" y="69" textAnchor="middle" fill="#888" fontSize="8">
        {label}
      </text>
    </svg>
  )
}
