import React, { useCallback, useEffect, useState } from 'react'
import { Award, CheckCircle2, Users, X } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtCompact, fmtUSD } from '../services/api'
import { CopyRelation, LeadTrader } from '../types/exchange'
import { Sparkline } from '../components/Sparkline'

export const CopyTradingPage: React.FC = () => {
  const { refreshAccount, notify, t } = useExchange()
  const [traders, setTraders] = useState<LeadTrader[]>([])
  const [myCopies, setMyCopies] = useState<CopyRelation[]>([])
  const [sortBy, setSortBy] = useState<'roi' | 'aum' | 'winRate' | 'sharpe'>('roi')
  const [selected, setSelected] = useState<LeadTrader | null>(null)
  const [maxTotal, setMaxTotal] = useState('500')
  const [perOrder, setPerOrder] = useState('100')
  const [slPct, setSlPct] = useState('15')

  const loadData = useCallback(async () => {
    try {
      const [tr, cp] = await Promise.all([
        apiGet<LeadTrader[]>(`/api/v5/copytrading/traders?sort=${sortBy}`),
        apiGet<CopyRelation[]>('/api/v5/copytrading/my'),
      ])
      setTraders(tr)
      setMyCopies(cp)
    } catch {}
  }, [sortBy])

  useEffect(() => {
    loadData()
    const iv = window.setInterval(loadData, 3500)
    return () => window.clearInterval(iv)
  }, [loadData])

  const submitFollow = async () => {
    if (!selected) return
    try {
      await apiPost('/api/v5/copytrading/follow', {
        traderId: selected.traderId,
        mode: 'fixed_amount',
        amountPerOrd: parseFloat(perOrder) || 100,
        maxTotalAmt: parseFloat(maxTotal) || 500,
        slPct: parseFloat(slPct) || 15,
      })
      notify(t(`已开始自动跟单 ${selected.nickname}！`, `Now copying ${selected.nickname}!`))
      setSelected(null)
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const stopCopy = async (copyId: string) => {
    try {
      await apiPost('/api/v5/copytrading/stop', { copyId })
      notify(t('已停止跟单并完成分润结算', 'Copy trading stopped & settled'))
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black flex items-center gap-2">
            <Users className="w-6 h-6 text-[#bcff2f]" />
            {t('OKX 明星带单与跟单广场', 'OKX Copy Trading Hub')}
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            {t('零门槛一键镜像顶级合约交易员持仓，透明夏普比率/回撤指标与风控止损线', 'Mirror elite lead traders with live equity curves, drawdown protection & transparent profit sharing')}
          </p>
        </div>

        <div className="flex gap-1.5 text-xs">
          {(
            [
              { id: 'roi', label: t('30日收益率', '30d ROI') },
              { id: 'aum', label: t('带单规模 AUM', 'Top AUM') },
              { id: 'winRate', label: t('最高胜率', 'Win Rate') },
              { id: 'sharpe', label: t('夏普比率', 'Sharpe') },
            ] as const
          ).map((s) => (
            <button
              key={s.id}
              onClick={() => setSortBy(s.id)}
              className={`px-3.5 py-1.5 rounded-full font-bold transition ${
                sortBy === s.id ? 'bg-[#bcff2f] text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)]'
              }`}
            >
              {s.label}
            </button>
          ))}
        </div>
      </div>

      {/* My Active Copies */}
      {myCopies.length > 0 && (
        <div className="okx-panel rounded-2xl p-5 space-y-3">
          <h3 className="font-bold text-sm flex items-center gap-1.5">
            <CheckCircle2 className="w-4 h-4 text-[#bcff2f]" />
            {t('我的跟单组合', 'My Copy Portfolio')} ({myCopies.filter((c) => c.state === 'active').length})
          </h3>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            {myCopies.map((c) => (
              <div key={c.copyId} className="okx-card rounded-xl p-4 flex items-center justify-between gap-4">
                <div>
                  <div className="font-bold flex items-center gap-2">
                    <span>{c.traderName}</span>
                    <span className={`text-[10px] px-1.5 py-0.5 rounded font-bold ${c.state === 'active' ? 'bg-up/20 text-up' : 'bg-white/10 text-[var(--text-tertiary)]'}`}>
                      {c.state.toUpperCase()}
                    </span>
                  </div>
                  <div className="text-xs text-[var(--text-tertiary)] mt-1 font-mono">
                    {t('投入', 'Invested')}: {fmtUSD(c.invested)} · {t('预估分润', 'Profit Share')}: {fmtUSD(c.profitShared)}
                  </div>
                </div>
                <div className="text-right font-mono">
                  <div className={`font-black text-base ${c.pnl >= 0 ? 'text-up' : 'text-down'}`}>
                    {c.pnl >= 0 ? '+' : ''}{fmtUSD(c.pnl)} ({c.roi.toFixed(2)}%)
                  </div>
                  {c.state === 'active' && (
                    <button
                      onClick={() => stopCopy(c.copyId)}
                      className="mt-1 px-3 py-1 rounded-lg bg-down/20 text-down hover:bg-down hover:text-white text-xs font-bold"
                    >
                      {t('停止跟单', 'Stop Copy')}
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Lead Traders Grid */}
      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {traders.map((tr) => (
          <div key={tr.traderId} className="okx-panel rounded-2xl p-5 flex flex-col justify-between space-y-4 hover:border-[#bcff2f]/50 transition">
            <div>
              <div className="flex items-start justify-between gap-2">
                <div className="flex items-center gap-3">
                  <div className="w-11 h-11 rounded-full bg-gradient-to-br from-[#bcff2f] to-[#25a750] text-black font-black flex items-center justify-center">
                    {tr.avatar}
                  </div>
                  <div>
                    <div className="font-bold text-base flex items-center gap-1.5">
                      <span>{tr.nickname}</span>
                    </div>
                    <div className="flex items-center gap-1.5 text-[11px] mt-0.5">
                      <span className="px-1.5 py-0.5 rounded bg-[#bcff2f]/15 text-[#bcff2f] font-bold flex items-center gap-0.5">
                        <Award className="w-3 h-3" /> {tr.badge}
                      </span>
                      <span className="text-[var(--text-tertiary)]">{tr.followers}/{tr.maxFollowers} {t('跟单', 'followers')}</span>
                    </div>
                  </div>
                </div>
                <span className="text-[11px] text-[var(--text-tertiary)]">{t('分润', 'Share')} {Math.round(tr.profitShare * 100)}%</span>
              </div>

              <p className="text-xs text-[var(--text-secondary)] mt-3 line-clamp-2">{tr.bio}</p>

              <div className="mt-4 flex items-end justify-between okx-card rounded-xl p-3">
                <div>
                  <div className="text-[11px] text-[var(--text-tertiary)]">{t('近 30 日收益率', '30d ROI')}</div>
                  <div className="text-2xl font-black text-up font-mono">+{tr.roi30d.toFixed(1)}%</div>
                  <div className="text-[11px] text-up font-mono">+{fmtUSD(tr.pnl30d)}</div>
                </div>
                <Sparkline data={tr.equityCurve} positive width={115} height={42} />
              </div>

              <div className="grid grid-cols-3 gap-2 mt-3 text-center text-xs font-mono">
                <div className="okx-card rounded-lg p-2">
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('胜率', 'Win Rate')}</div>
                  <div className="font-bold">{tr.winRate}%</div>
                </div>
                <div className="okx-card rounded-lg p-2">
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('最大回撤', 'Max DD')}</div>
                  <div className="font-bold text-amber-400">{tr.maxDrawdown}%</div>
                </div>
                <div className="okx-card rounded-lg p-2">
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('夏普 / AUM', 'Sharpe / AUM')}</div>
                  <div className="font-bold">{tr.sharpeRatio} · ${fmtCompact(tr.aum)}</div>
                </div>
              </div>
            </div>

            <button
              onClick={() => setSelected(tr)}
              className="w-full py-2.5 rounded-xl bg-[#bcff2f] hover:brightness-95 text-black font-black text-xs transition"
            >
              {t('立即跟单', 'Copy Trader')}
            </button>
          </div>
        ))}
      </div>

      {/* Follow Setup Modal */}
      {selected && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-black text-base">{t('跟单配置', 'Copy Settings')} · {selected.nickname}</h3>
              <button onClick={() => setSelected(null)}><X className="w-4 h-4" /></button>
            </div>
            <div className="space-y-3 text-xs">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('最大跟单总投入 (USDT)', 'Max Total Investment (USDT)')}</label>
                <input value={maxTotal} onChange={(e) => setMaxTotal(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('单笔跟单保证金 (USDT)', 'Margin Per Order (USDT)')}</label>
                <input value={perOrder} onChange={(e) => setPerOrder(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('跟单止损比例 (%)', 'Total Stop Loss (%)')}</label>
                <input value={slPct} onChange={(e) => setSlPct(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
            </div>
            <button onClick={submitFollow} className="w-full py-3 rounded-xl bg-[#bcff2f] text-black font-black text-sm">
              {t('确认启动跟单', 'Confirm & Start Copying')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
