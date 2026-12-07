import React, { useMemo, useState } from 'react'
import { ArrowUpDown, Search, Star } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { fmtCompact, fmtPrice } from '../services/api'
import { Sparkline } from '../components/Sparkline'

export const MarketsPage: React.FC = () => {
  const { tickerList, user, toggleFavorite, openTrade, t } = useExchange()
  const [tab, setTab] = useState<'ALL' | 'FAV' | 'SPOT' | 'SWAP' | 'FUTURES' | 'PREMARKET'>('ALL')
  const [sector, setSector] = useState<string>('ALL')
  const [query, setQuery] = useState('')
  const [sortBy, setSortBy] = useState<'vol' | 'change' | 'price' | 'oi'>('vol')
  const [desc, setDesc] = useState(true)

  const favSet = useMemo(() => new Set(user?.favorites || []), [user?.favorites])

  const filtered = useMemo(() => {
    return tickerList
      .filter((tk) => {
        if (tab === 'FAV' && !favSet.has(tk.instId)) return false
        if (tab !== 'ALL' && tab !== 'FAV' && tk.instType !== tab) return false
        if (sector !== 'ALL' && tk.sector !== sector) return false
        if (query) {
          const q = query.toLowerCase()
          return tk.instId.toLowerCase().includes(q) || tk.name.toLowerCase().includes(q) || tk.baseCcy.toLowerCase().includes(q)
        }
        return true
      })
      .sort((a, b) => {
        const dir = desc ? -1 : 1
        if (sortBy === 'change') return (a.changePct24h - b.changePct24h) * dir
        if (sortBy === 'price') return (a.last - b.last) * dir
        if (sortBy === 'oi') return (a.openInterest - b.openInterest) * dir
        return (a.volCcy24h - b.volCcy24h) * dir
      })
  }, [tickerList, tab, sector, query, sortBy, desc, favSet])

  const setSort = (k: 'vol' | 'change' | 'price' | 'oi') => {
    if (sortBy === k) setDesc(!desc)
    else {
      setSortBy(k)
      setDesc(true)
    }
  }

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black">{t('行情中心', 'Markets Overview')}</h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            {t('全市场现货、USDT/币本位永续、交割合约与盘前合约实时 WebSocket 行情', 'Real-time WebSocket prices across Spot, Perpetuals, Delivery Futures & Pre-Market')}
          </p>
        </div>

        <div className="relative w-full sm:w-72">
          <Search className="w-4 h-4 text-[var(--text-tertiary)] absolute left-3 top-2.5" />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t('搜索币种 / 合约代码 (如 BTC, SOL, MON)', 'Search BTC, ETH, SOL, SWAP...')}
            className="okx-input w-full pl-9 pr-3 py-2 rounded-full text-xs"
          />
        </div>
      </div>

      {/* Category Tabs + Sector Pills */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-1.5 overflow-x-auto">
          {(
            [
              { id: 'FAV', label: t('★ 自选', '★ Favorites') },
              { id: 'ALL', label: t('全部市场', 'All') },
              { id: 'SPOT', label: t('现货', 'Spot') },
              { id: 'SWAP', label: t('永续合约', 'Perpetual') },
              { id: 'FUTURES', label: t('交割合约', 'Futures') },
              { id: 'PREMARKET', label: t('盘前交易', 'Pre-Market') },
            ] as const
          ).map((item) => (
            <button
              key={item.id}
              onClick={() => setTab(item.id)}
              className={`px-3.5 py-1.5 rounded-full text-xs font-bold transition whitespace-nowrap ${
                tab === item.id
                  ? 'bg-[#bcff2f] text-black'
                  : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {item.label}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-1.5 overflow-x-auto">
          {['ALL', 'Layer1', 'DeFi', 'Layer2', 'Meme', 'Exchange', 'Payments', 'AI'].map((sec) => (
            <button
              key={sec}
              onClick={() => setSector(sec)}
              className={`px-2.5 py-1 rounded-md text-[11px] font-medium transition ${
                sector === sec
                  ? 'bg-white/15 text-[#bcff2f]'
                  : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {sec === 'ALL' ? t('全板块', 'All Sectors') : sec}
            </button>
          ))}
        </div>
      </div>

      {/* Market Table */}
      <div className="okx-panel rounded-2xl overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-xs text-[var(--text-tertiary)] border-b border-[var(--border-subtle)] bg-[var(--bg-lv0)]">
                <th className="text-left py-3 px-4 font-medium">{t('交易对 / 板块', 'Instrument')}</th>
                <th className="text-right py-3 px-3 font-medium cursor-pointer hover:text-white" onClick={() => setSort('price')}>
                  <span className="inline-flex items-center gap-1">{t('最新价', 'Last')} <ArrowUpDown className="w-3 h-3" /></span>
                </th>
                <th className="text-right py-3 px-3 font-medium cursor-pointer hover:text-white" onClick={() => setSort('change')}>
                  <span className="inline-flex items-center gap-1">{t('24h 涨跌幅', '24h %')} <ArrowUpDown className="w-3 h-3" /></span>
                </th>
                <th className="text-right py-3 px-3 font-medium hidden md:table-cell">{t('24h 最高 / 最低', '24h H / L')}</th>
                <th className="text-right py-3 px-3 font-medium cursor-pointer hover:text-white" onClick={() => setSort('vol')}>
                  <span className="inline-flex items-center gap-1">{t('24h 成交额', '24h Vol')} <ArrowUpDown className="w-3 h-3" /></span>
                </th>
                <th className="text-right py-3 px-3 font-medium hidden lg:table-cell cursor-pointer hover:text-white" onClick={() => setSort('oi')}>
                  <span className="inline-flex items-center gap-1">{t('资金费率 / 持仓量', 'Funding / OI')} <ArrowUpDown className="w-3 h-3" /></span>
                </th>
                <th className="text-right py-3 px-3 font-medium hidden xl:table-cell">{t('趋势图', '24h Chart')}</th>
                <th className="text-right py-3 px-4 font-medium">{t('交易', 'Action')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]/50">
              {filtered.map((tk) => {
                const up = tk.changePct24h >= 0
                const isFav = favSet.has(tk.instId)
                return (
                  <tr
                    key={tk.instId}
                    onClick={() => openTrade(tk.instId)}
                    className="hover:bg-white/5 cursor-pointer transition"
                  >
                    <td className="py-3 px-4">
                      <div className="flex items-center gap-2.5">
                        <button
                          onClick={(e) => {
                            e.stopPropagation()
                            toggleFavorite(tk.instId)
                          }}
                          className="text-[var(--text-tertiary)] hover:text-yellow-400"
                        >
                          <Star className={`w-4 h-4 ${isFav ? 'fill-yellow-400 text-yellow-400' : ''}`} />
                        </button>
                        <div>
                          <div className="font-bold flex items-center gap-1.5">
                            <span>{tk.instId}</span>
                            <span className="text-[10px] px-1.5 py-0.5 rounded bg-[var(--bg-lv3)] text-[var(--text-secondary)]">
                              {tk.instType}
                            </span>
                            {tk.lever > 1 && (
                              <span className="text-[10px] px-1 py-0.5 rounded bg-[#bcff2f]/15 text-[#bcff2f] font-bold">
                                {tk.lever}x
                              </span>
                            )}
                            {tk.isNew && (
                              <span className="text-[10px] px-1 py-0.5 rounded bg-sky-500/20 text-sky-400 font-bold">NEW</span>
                            )}
                          </div>
                          <div className="text-[11px] text-[var(--text-tertiary)]">{tk.name} · {tk.sector}</div>
                        </div>
                      </div>
                    </td>
                    <td className="text-right px-3 font-mono font-semibold tabular-nums">
                      ${fmtPrice(tk.last, tk.priceDec)}
                    </td>
                    <td className="text-right px-3">
                      <span className={`px-2 py-0.5 rounded text-xs font-bold tabular-nums ${up ? 'bg-up/15 text-up' : 'bg-down/15 text-down'}`}>
                        {up ? '+' : ''}
                        {tk.changePct24h.toFixed(2)}%
                      </span>
                    </td>
                    <td className="text-right px-3 font-mono text-xs text-[var(--text-secondary)] tabular-nums hidden md:table-cell">
                      {fmtPrice(tk.high24h, tk.priceDec)} / {fmtPrice(tk.low24h, tk.priceDec)}
                    </td>
                    <td className="text-right px-3 font-mono text-xs tabular-nums">${fmtCompact(tk.volCcy24h)}</td>
                    <td className="text-right px-3 font-mono text-xs tabular-nums hidden lg:table-cell">
                      {tk.instType === 'SPOT' ? (
                        <span className="text-[var(--text-tertiary)]">--</span>
                      ) : (
                        <div>
                          <span className={tk.fundingRate >= 0 ? 'text-up' : 'text-down'}>
                            {(tk.fundingRate * 100).toFixed(4)}%
                          </span>
                          <div className="text-[10px] text-[var(--text-tertiary)]">OI ${fmtCompact(tk.openInterest)}</div>
                        </div>
                      )}
                    </td>
                    <td className="text-right px-3 hidden xl:table-cell">
                      <div className="inline-block">
                        <Sparkline data={tk.sparkline} positive={up} />
                      </div>
                    </td>
                    <td className="text-right px-4">
                      <button
                        onClick={(e) => {
                          e.stopPropagation()
                          openTrade(tk.instId)
                        }}
                        className="px-3.5 py-1 rounded-full bg-[#bcff2f]/15 hover:bg-[#bcff2f] text-[#bcff2f] hover:text-black text-xs font-bold transition"
                      >
                        {t('去交易', 'Trade')}
                      </button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
