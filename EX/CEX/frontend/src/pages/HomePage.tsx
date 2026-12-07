import React, { useEffect, useState } from 'react'
import {
  ArrowLeftRight,
  ArrowUpRight,
  Bot,
  Coins,
  CreditCard,
  Eye,
  EyeOff,
  Flame,
  Layers,
  Newspaper,
  ShieldCheck,
  TrendingDown,
  TrendingUp,
  Users,
  Wallet,
} from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, fmtCompact, fmtPrice, fmtUSD } from '../services/api'
import { NewsItem, PageKey, Ticker } from '../types/exchange'
import { Sparkline } from '../components/Sparkline'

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

  useEffect(() => {
    apiGet<NewsItem[]>('/api/v5/public/news').then(setNews).catch(() => {})
  }, [])

  const spotList = tickerList.filter((tk) => tk.instType === 'SPOT')
  const swapList = tickerList.filter((tk) => tk.instType === 'SWAP')

  const displayedTickers: Ticker[] = (() => {
    if (boardTab === 'hot') return spotList.filter((x) => x.isHot).slice(0, 8)
    if (boardTab === 'gainers') return [...spotList].sort((a, b) => b.changePct24h - a.changePct24h).slice(0, 8)
    if (boardTab === 'losers') return [...spotList].sort((a, b) => a.changePct24h - b.changePct24h).slice(0, 8)
    return swapList.slice(0, 8)
  })()

  const quickTools: { key: PageKey; title: string; sub: string; icon: React.ReactNode; badge?: string }[] = [
    { key: 'p2p', title: t('快捷买币 / C2C', 'Buy Crypto / P2P'), sub: t('蓝盾托管 · 0 手续费', 'Verified Escrow'), icon: <CreditCard className="w-5 h-5 text-[#bcff2f]" />, badge: '0 Fee' },
    { key: 'trade', title: t('现货 / 永续合约', 'Spot & 125x Perps'), sub: t('统一账户 · 纳秒撮合', 'Unified Margin'), icon: <Flame className="w-5 h-5 text-[#25a750]" />, badge: '125x' },
    { key: 'convert', title: t('零费率闪兑', '0-Fee Convert'), sub: t('大额 RFQ 锁价成交', 'Instant RFQ'), icon: <ArrowLeftRight className="w-5 h-5 text-sky-400" /> },
    { key: 'bots', title: t('策略机器人', 'Trading Bots'), sub: t('网格 / 马丁格尔 / 套利', 'Grid · DCA · Arb'), icon: <Bot className="w-5 h-5 text-purple-400" />, badge: 'AI' },
    { key: 'copy', title: t('明星跟单', 'Copy Trading'), sub: t('一键镜像顶级带单员', 'Mirror Top Traders'), icon: <Users className="w-5 h-5 text-amber-400" /> },
    { key: 'options', title: t('欧式期权 T 型盘', 'Options Desk'), sub: t('Black-Scholes 实时 Greeks', 'Live IV & Greeks'), icon: <Layers className="w-5 h-5 text-pink-400" /> },
    { key: 'earn', title: t('金融赚币 & 借贷', 'Earn & Loans'), sub: t('活期 8.65% · 鲨鱼鳍 · 打新', 'Simple · Dual · Loans'), icon: <Coins className="w-5 h-5 text-emerald-400" />, badge: 'APR+' },
    { key: 'assets', title: t('储备金证明 PoR', 'Proof of Reserves'), sub: t('100%+ SHA-256 默克尔验真', 'Merkle Verified'), icon: <ShieldCheck className="w-5 h-5 text-[#bcff2f]" /> },
  ]

  // Sector heatmap aggregation
  const sectors = ['Layer1', 'DeFi', 'Layer2', 'Meme', 'Exchange', 'Payments', 'AI'].map((sec) => {
    const items = spotList.filter((s) => s.sector === sec)
    const avg = items.length ? items.reduce((acc, x) => acc + x.changePct24h, 0) / items.length : 0
    return { sector: sec, avg, count: items.length, leader: items[0] }
  })

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      {/* Hero Banner: OKX Signature Obsidian + Neon Lime */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <div className="lg:col-span-7 okx-panel rounded-2xl p-6 relative overflow-hidden flex flex-col justify-between">
          <div className="absolute -right-24 -top-24 w-72 h-72 rounded-full bg-[#bcff2f]/10 blur-3xl pointer-events-none" />
          <div>
            <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-[#bcff2f]/15 text-[#bcff2f] text-xs font-semibold mb-4">
              <ShieldCheck className="w-3.5 h-3.5" />
              {t('100%+ 默克尔树储备金证明 · 跨币种统一账户引擎', '100%+ Merkle Proof of Reserves · Unified Account Engine')}
            </div>
            <h1 className="text-3xl sm:text-4xl font-black tracking-tight leading-tight">
              {t('交易未来，快人一步', 'Trade Faster. Build Smarter.')}
              <span className="block text-[#bcff2f] mt-1">
                {t('机构级 OKX 架构全功能数字资产交易所', 'World-Class OKX-Grade Exchange')}
              </span>
            </h1>
            <p className="text-sm text-[var(--text-secondary)] mt-3 max-w-xl">
              {t(
                '集成纳秒级 FIFO 撮合引擎、现货与 125x 永续合约、欧式期权 T 型报价、量化网格策略、带单跟单、双币赢与 C2C 蓝盾托管。',
                'Sub-millisecond FIFO matching engine, Spot & 125x Perpetuals, Black-Scholes Options, Automated Bots, Copy Trading, Earn & P2P Escrow.'
              )}
            </p>
          </div>
          <div className="flex flex-wrap gap-3 mt-6">
            <button
              onClick={() => openTrade('BTC-USDT-SWAP')}
              className="px-6 py-2.5 rounded-full bg-[#bcff2f] hover:bg-[#a9ef1c] text-black font-bold text-sm transition flex items-center gap-1.5"
            >
              {t('立即进入专业交易', 'Launch Pro Terminal')}
              <ArrowUpRight className="w-4 h-4" />
            </button>
            <button
              onClick={() => setPage('p2p')}
              className="px-5 py-2.5 rounded-full bg-[var(--bg-lv3)] hover:bg-[var(--border-strong)] font-semibold text-sm transition"
            >
              {t('C2C 一键买币', 'Buy Crypto')}
            </button>
            <button
              onClick={() => setPage('bots')}
              className="px-5 py-2.5 rounded-full border border-[var(--border-strong)] hover:border-[#bcff2f] font-semibold text-sm transition"
            >
              {t('启动网格机器人', 'Create Trading Bot')}
            </button>
          </div>
        </div>

        {/* Right Hero: OKX Asset Overview Card */}
        <div className="lg:col-span-5 okx-panel rounded-2xl p-6 flex flex-col justify-between">
          <div>
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2 text-sm text-[var(--text-secondary)]">
                <Wallet className="w-4 h-4 text-[#bcff2f]" />
                <span>{demoMode ? t('模拟账户总资产估值', 'Demo Total Equity') : t('总资产估值 (USD)', 'Estimated Total Equity')}</span>
              </div>
              <button onClick={toggleHideBalances} className="text-[var(--text-tertiary)] hover:text-[var(--text-primary)]">
                {hideBalances ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>

            <div className="mt-2 flex items-baseline gap-3">
              <span className="text-3xl sm:text-4xl font-black tabular-nums">
                {hideBalances ? '********' : fmtUSD(overview?.totalEqUsd)}
              </span>
              <span className="text-xs text-[var(--text-tertiary)] tabular-nums">
                ≈ {hideBalances ? '***' : `${overview?.totalEqBtc?.toFixed(4) || '0.0000'} BTC`}
              </span>
            </div>

            <div className="mt-2 flex items-center gap-2 text-xs">
              <span className="text-[var(--text-tertiary)]">{t('今日盈亏', "Today's PnL")}</span>
              <span className="text-up font-semibold tabular-nums">
                +{hideBalances ? '***' : fmtUSD(overview?.todayPnlUsd)} (+{overview?.todayPnlPct?.toFixed(2) || '0.00'}%)
              </span>
            </div>

            <div className="grid grid-cols-3 gap-2 mt-5">
              <div className="okx-card rounded-xl p-3">
                <div className="text-[11px] text-[var(--text-tertiary)]">{t('交易账户', 'Trading')}</div>
                <div className="font-bold text-sm tabular-nums mt-1">
                  {hideBalances ? '****' : fmtUSD(overview?.tradingEqUsd)}
                </div>
              </div>
              <div className="okx-card rounded-xl p-3">
                <div className="text-[11px] text-[var(--text-tertiary)]">{t('资金账户', 'Funding')}</div>
                <div className="font-bold text-sm tabular-nums mt-1">
                  {hideBalances ? '****' : fmtUSD(overview?.fundingEqUsd)}
                </div>
              </div>
              <div className="okx-card rounded-xl p-3">
                <div className="text-[11px] text-[var(--text-tertiary)]">{t('金融账户', 'Earn')}</div>
                <div className="font-bold text-sm tabular-nums mt-1">
                  {hideBalances ? '****' : fmtUSD(overview?.earnEqUsd)}
                </div>
              </div>
            </div>
          </div>

          <div className="grid grid-cols-3 gap-2 mt-5">
            <button
              onClick={() => setPage('assets')}
              className="py-2 rounded-lg bg-[#bcff2f] text-black font-bold text-xs hover:opacity-90 transition"
            >
              {t('链上充币', 'Deposit')}
            </button>
            <button
              onClick={() => setPage('assets')}
              className="py-2 rounded-lg bg-[var(--bg-lv3)] hover:bg-[var(--border-strong)] font-semibold text-xs transition"
            >
              {t('资金划转', 'Transfer')}
            </button>
            <button
              onClick={() => setPage('convert')}
              className="py-2 rounded-lg bg-[var(--bg-lv3)] hover:bg-[var(--border-strong)] font-semibold text-xs transition"
            >
              {t('0费闪兑', 'Convert')}
            </button>
          </div>
        </div>
      </div>

      {/* 8-Card OKX Ecosystem Quick Launch Grid */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        {quickTools.map((tool) => (
          <button
            key={tool.title}
            onClick={() => setPage(tool.key)}
            className="okx-panel hover:border-[#bcff2f]/60 rounded-xl p-4 text-left transition group relative"
          >
            {tool.badge && (
              <span className="absolute top-3 right-3 text-[10px] font-bold px-1.5 py-0.5 rounded bg-[#bcff2f]/15 text-[#bcff2f]">
                {tool.badge}
              </span>
            )}
            <div className="mb-2.5">{tool.icon}</div>
            <div className="font-bold text-sm group-hover:text-[#bcff2f] transition">{tool.title}</div>
            <div className="text-xs text-[var(--text-tertiary)] mt-0.5">{tool.sub}</div>
          </button>
        ))}
      </div>

      {/* Live Market Board + Sector Heatmap & OKX Planet News */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        {/* Market Board */}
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
                  className={`px-3 py-1.5 rounded-lg text-xs font-semibold flex items-center gap-1 transition ${
                    boardTab === tb.id
                      ? 'bg-[#bcff2f] text-black'
                      : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  {tb.icon}
                  {tb.label}
                </button>
              ))}
            </div>
            <button onClick={() => setPage('markets')} className="text-xs text-[#bcff2f] hover:underline font-medium">
              {t('查看全部 33 个交易对 →', 'All 33 Markets →')}
            </button>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-xs text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                  <th className="text-left pb-2 font-medium">{t('交易对', 'Pair')}</th>
                  <th className="text-right pb-2 font-medium">{t('最新价', 'Last Price')}</th>
                  <th className="text-right pb-2 font-medium">{t('24h 涨跌', '24h Change')}</th>
                  <th className="text-right pb-2 font-medium hidden sm:table-cell">{t('24h 成交额', '24h Vol')}</th>
                  <th className="text-right pb-2 font-medium hidden md:table-cell">{t('24h 走势', 'Trend')}</th>
                  <th className="text-right pb-2 font-medium">{t('操作', 'Action')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-subtle)]/50">
                {displayedTickers.map((tk) => {
                  const up = tk.changePct24h >= 0
                  return (
                    <tr
                      key={tk.instId}
                      onClick={() => openTrade(tk.instId)}
                      className="hover:bg-white/5 cursor-pointer transition"
                    >
                      <td className="py-3">
                        <div className="flex items-center gap-2">
                          <span className="w-7 h-7 rounded-full bg-[var(--bg-lv3)] flex items-center justify-center text-[11px] font-bold">
                            {tk.baseCcy.slice(0, 3)}
                          </span>
                          <div>
                            <div className="font-bold flex items-center gap-1.5">
                              <span>{tk.instId}</span>
                              {tk.instType === 'SWAP' && (
                                <span className="text-[10px] px-1 rounded bg-[#bcff2f]/15 text-[#bcff2f]">
                                  {tk.lever}x
                                </span>
                              )}
                            </div>
                            <div className="text-[11px] text-[var(--text-tertiary)]">{tk.name} · {tk.sector}</div>
                          </div>
                        </div>
                      </td>
                      <td className="text-right font-mono font-semibold tabular-nums">
                        ${fmtPrice(tk.last, tk.priceDec)}
                      </td>
                      <td className="text-right">
                        <span
                          className={`inline-block px-2 py-0.5 rounded text-xs font-bold tabular-nums ${
                            up ? 'bg-up/15 text-up' : 'bg-down/15 text-down'
                          }`}
                        >
                          {up ? '+' : ''}
                          {tk.changePct24h.toFixed(2)}%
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
                          className="px-3 py-1 rounded-full bg-[var(--bg-lv3)] hover:bg-[#bcff2f] hover:text-black text-xs font-semibold transition"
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

        {/* Right Rail: Sector Heatmap + OKX Planet News */}
        <div className="lg:col-span-4 space-y-4">
          <div className="okx-panel rounded-2xl p-4">
            <h3 className="font-bold text-sm mb-3">{t('板块热力图', 'Sector Heatmap')}</h3>
            <div className="grid grid-cols-2 gap-2">
              {sectors.map((s) => {
                const up = s.avg >= 0
                return (
                  <button
                    key={s.sector}
                    onClick={() => s.leader && openTrade(s.leader.instId)}
                    className={`p-2.5 rounded-xl border text-left transition ${
                      up
                        ? 'bg-[#25a750]/10 border-[#25a750]/30 hover:border-[#25a750]'
                        : 'bg-[#eb4b6d]/10 border-[#eb4b6d]/30 hover:border-[#eb4b6d]'
                    }`}
                  >
                    <div className="flex items-center justify-between text-xs font-bold">
                      <span>{s.sector}</span>
                      <span className={up ? 'text-up' : 'text-down'}>
                        {up ? '+' : ''}
                        {s.avg.toFixed(2)}%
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

          <div className="okx-panel rounded-2xl p-4">
            <div className="flex items-center justify-between mb-3">
              <h3 className="font-bold text-sm flex items-center gap-1.5">
                <Newspaper className="w-4 h-4 text-[#bcff2f]" />
                {t('OKX Planet 实时快讯 & 巨鲸异动', 'OKX Planet & Whale Feed')}
              </h3>
              <span className="text-[10px] text-up font-semibold">● LIVE</span>
            </div>
            <div className="space-y-3 max-h-[300px] overflow-y-auto pr-1">
              {news.map((n) => (
                <div key={n.id} className="pb-3 border-b border-[var(--border-subtle)]/60 last:border-none last:pb-0">
                  <div className="flex items-center gap-1.5 mb-1">
                    <span className="text-[10px] px-1.5 py-0.5 rounded bg-[var(--bg-lv3)] text-[#bcff2f] font-semibold">
                      {n.source}
                    </span>
                    {n.coins.map((c) => (
                      <span key={c} className="text-[10px] px-1.5 py-0.5 rounded bg-white/5 text-[var(--text-secondary)]">
                        #{c}
                      </span>
                    ))}
                  </div>
                  <div className="text-xs font-semibold leading-snug">{n.title}</div>
                  <div className="text-[11px] text-[var(--text-tertiary)] mt-1 line-clamp-2">{n.summary}</div>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
