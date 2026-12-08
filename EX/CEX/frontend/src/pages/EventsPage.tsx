import React, { useCallback, useEffect, useState } from 'react'
import { ArrowDownRight, ArrowUpRight, Clock, Sparkles, Trophy, Zap } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtPrice, fmtUSD } from '../services/api'
import { EventContract } from '../types/exchange'
import { CoinIcon } from '../components/CoinIcon'
import { Sparkline } from '../components/Sparkline'

const PAIRS = ['BTC-USDT', 'ETH-USDT', 'SOL-USDT', 'DOGE-USDT', 'XRP-USDT']
const DURATIONS = [
  { sec: 30, label: '30 秒 (极速)' },
  { sec: 60, label: '1 分钟' },
  { sec: 300, label: '5 分钟' },
  { sec: 600, label: '10 分钟' },
  { sec: 1800, label: '30 分钟' },
  { sec: 3600, label: '1 小时' },
]

export const EventsPage: React.FC = () => {
  const { tickers, refreshAccount, notify, t } = useExchange()
  const [instId, setInstId] = useState('BTC-USDT')
  const [durationSec, setDurationSec] = useState(60)
  const [stake, setStake] = useState('50')
  const [contracts, setContracts] = useState<EventContract[]>([])
  const [nowMs, setNowMs] = useState(Date.now())
  const [submitting, setSubmitting] = useState(false)

  const loadContracts = useCallback(async () => {
    try {
      const list = await apiGet<EventContract[]>('/api/v5/events/list')
      setContracts(list)
    } catch {}
  }, [])

  useEffect(() => {
    loadContracts()
    const iv = window.setInterval(() => {
      setNowMs(Date.now())
      loadContracts()
    }, 1000)
    return () => window.clearInterval(iv)
  }, [loadContracts])

  const tk = tickers[instId]
  const priceDec = tk?.priceDec ?? 2
  const stakeNum = parseFloat(stake) || 0

  const placeBet = async (direction: 'up' | 'down') => {
    if (stakeNum < 5) {
      notify(t('最小下单金额为 5 USDT', 'Minimum stake is 5 USDT'), 'error')
      return
    }
    setSubmitting(true)
    try {
      await apiPost('/api/v5/events/create', {
        instId,
        direction,
        durationSec,
        stake: stakeNum,
      })
      notify(
        t(
          `事件合约已建仓：${instId} ${direction === 'up' ? '看涨 ↑' : '看跌 ↓'} ${stakeNum} USDT，到期按 OKX 实盘价自动结算`,
          `Event contract opened: ${instId} ${direction.toUpperCase()} $${stakeNum}`
        )
      )
      await Promise.all([loadContracts(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    } finally {
      setSubmitting(false)
    }
  }

  const activeList = contracts.filter((c) => c.state === 'active')
  const settledList = contracts.filter((c) => c.state !== 'active')

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <div className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-[var(--bg-lv2)] border border-[var(--border-strong)] text-[11px] text-[var(--text-secondary)] mb-2">
            <Zap className="w-3 h-3 text-[#bcff2f]" />
            OKX Event Contracts · {t('到期按全球实盘价零滑点自动结算', 'Auto-settled at real global OKX price')}
          </div>
          <h1 className="text-2xl font-black">{t('事件合约 (涨跌预测)', 'Event Contracts')}</h1>
        </div>

        <div className="flex flex-wrap gap-1.5">
          {PAIRS.map((p) => {
            const item = tickers[p]
            const up = (item?.changePct24h ?? 0) >= 0
            return (
              <button
                key={p}
                onClick={() => setInstId(p)}
                className={`px-3 py-1.5 rounded-full text-xs font-bold flex items-center gap-2 border transition ${
                  instId === p
                    ? 'bg-white text-black border-white'
                    : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] border-[var(--border-subtle)] hover:text-white'
                }`}
              >
                <CoinIcon ccy={p.split('-')[0]} size={18} />
                <span>{p.split('-')[0]}</span>
                {item && (
                  <span className={`font-mono text-[11px] ${instId === p ? 'text-black/70' : up ? 'text-up' : 'text-down'}`}>
                    ${fmtPrice(item.last, item.priceDec)}
                  </span>
                )}
              </button>
            )
          })}
        </div>
      </div>

      {/* Main Arena: Live Price Feed + Up/Down Ticket */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="lg:col-span-7 okx-panel rounded-2xl p-6 flex flex-col justify-between space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <CoinIcon ccy={instId.split('-')[0]} size={40} />
              <div>
                <div className="font-black text-xl">{instId}</div>
                <div className="text-xs text-[var(--text-tertiary)]">{t('实时结算基准指数 (OKX Live)', 'Real-Time Settlement Index')}</div>
              </div>
            </div>
            <div className="text-right font-mono tabular-nums">
              <div className={`text-3xl font-black ${(tk?.changePct24h ?? 0) >= 0 ? 'text-up' : 'text-down'}`}>
                ${fmtPrice(tk?.last, priceDec)}
              </div>
              <div className={`text-xs ${(tk?.changePct24h ?? 0) >= 0 ? 'text-up' : 'text-down'}`}>
                24h {(tk?.changePct24h ?? 0) >= 0 ? '+' : ''}{(tk?.changePct24h ?? 0).toFixed(2)}%
              </div>
            </div>
          </div>

          <div className="okx-card rounded-xl p-4 flex items-center justify-center">
            <Sparkline data={tk?.sparkline} positive={(tk?.changePct24h ?? 0) >= 0} width={540} height={140} />
          </div>

          <div className="grid grid-cols-3 gap-3 text-center text-xs">
            <div className="okx-card rounded-xl p-3">
              <div className="text-[var(--text-tertiary)]">{t('固定赔率', 'Payout Multiplier')}</div>
              <div className="font-mono font-black text-lg text-up mt-0.5">1.80x (+80%)</div>
            </div>
            <div className="okx-card rounded-xl p-3">
              <div className="text-[var(--text-tertiary)]">{t('最大风险', 'Max Risk')}</div>
              <div className="font-mono font-black text-lg mt-0.5">{t('仅限本金 · 无爆仓', 'Capped Stake')}</div>
            </div>
            <div className="okx-card rounded-xl p-3">
              <div className="text-[var(--text-tertiary)]">{t('平局处理', 'Tie Settlement')}</div>
              <div className="font-mono font-black text-lg mt-0.5">{t('100% 退还本金', '100% Refund')}</div>
            </div>
          </div>
        </div>

        <div className="lg:col-span-5 okx-panel rounded-2xl p-6 flex flex-col justify-between space-y-5">
          <div className="space-y-4">
            <h3 className="font-bold text-base flex items-center gap-2">
              <Sparkles className="w-4 h-4 text-[#bcff2f]" />
              {t('选择到期时间与投入本金', 'Configure Expiry & Stake')}
            </h3>

            <div>
              <label className="text-xs text-[var(--text-tertiary)] block mb-2">{t('预测到期周期', 'Duration')}</label>
              <div className="grid grid-cols-3 gap-2 text-xs">
                {DURATIONS.map((d) => (
                  <button
                    key={d.sec}
                    onClick={() => setDurationSec(d.sec)}
                    className={`py-2 rounded-lg font-bold transition border ${
                      durationSec === d.sec
                        ? 'bg-white text-black border-white'
                        : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] border-[var(--border-subtle)]'
                    }`}
                  >
                    {d.label}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <div className="flex justify-between text-xs text-[var(--text-tertiary)] mb-1.5">
                <span>{t('投入金额 (USDT)', 'Stake (USDT)')}</span>
                <span className="font-mono">{t('预测正确返还', 'Est. Payout')}: <b className="text-up">{fmtUSD(stakeNum * 1.8)}</b></span>
              </div>
              <input
                value={stake}
                onChange={(e) => setStake(e.target.value)}
                className="okx-input w-full px-3.5 py-2.5 rounded-xl font-mono text-lg font-bold"
              />
              <div className="grid grid-cols-4 gap-1.5 mt-2 text-xs font-mono">
                {[10, 50, 100, 500].map((v) => (
                  <button
                    key={v}
                    onClick={() => setStake(String(v))}
                    className="py-1.5 rounded-lg bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] font-bold"
                  >
                    ${v}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3 pt-2">
            <button
              disabled={submitting}
              onClick={() => placeBet('up')}
              className="py-4 rounded-2xl bg-up hover:brightness-110 text-white font-black text-base flex flex-col items-center justify-center gap-0.5 shadow-lg transition disabled:opacity-50"
            >
              <span className="flex items-center gap-1"><ArrowUpRight className="w-5 h-5" /> {t('看涨 (UP)', 'UP')}</span>
              <span className="text-[11px] font-normal opacity-90">{t('到期高于当前价', 'Close > Entry')}</span>
            </button>
            <button
              disabled={submitting}
              onClick={() => placeBet('down')}
              className="py-4 rounded-2xl bg-down hover:brightness-110 text-white font-black text-base flex flex-col items-center justify-center gap-0.5 shadow-lg transition disabled:opacity-50"
            >
              <span className="flex items-center gap-1"><ArrowDownRight className="w-5 h-5" /> {t('看跌 (DOWN)', 'DOWN')}</span>
              <span className="text-[11px] font-normal opacity-90">{t('到期低于当前价', 'Close < Entry')}</span>
            </button>
          </div>
        </div>
      </div>

      {/* Active Countdown Contracts */}
      <div className="okx-panel rounded-2xl p-5 space-y-3">
        <h3 className="font-bold text-sm flex items-center gap-2">
          <Clock className="w-4 h-4 text-[#bcff2f]" />
          {t('进行中的事件合约', 'Active Event Contracts')} ({activeList.length})
        </h3>
        {activeList.length === 0 ? (
          <div className="text-xs text-[var(--text-tertiary)] py-6 text-center">
            {t('暂无进行中的预测合约，上方点击「看涨」或「看跌」即可体验 30 秒极速实盘结算！', 'No active event contracts yet.')}
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
            {activeList.map((c) => {
              const remSec = Math.max(0, Math.ceil((c.expTime - nowMs) / 1000))
              const pct = Math.min(100, Math.max(0, (remSec / Math.max(1, c.durationSec)) * 100))
              const curPx = tickers[c.instId]?.last || c.entryPx
              const winning = c.direction === 'up' ? curPx > c.entryPx : curPx < c.entryPx
              return (
                <div key={c.contractId} className="okx-card rounded-xl p-4 space-y-2.5 text-xs">
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2 font-bold">
                      <span className={`px-2 py-0.5 rounded text-[10px] ${c.direction === 'up' ? 'bg-up/20 text-up' : 'bg-down/20 text-down'}`}>
                        {c.direction === 'up' ? '↑ UP' : '↓ DOWN'}
                      </span>
                      <span>{c.instId}</span>
                    </div>
                    <span className="font-mono font-black text-amber-400">{remSec}s</span>
                  </div>
                  <div className="h-1.5 rounded-full bg-white/10 overflow-hidden">
                    <div className="h-full bg-white transition-all duration-500" style={{ width: `${pct}%` }} />
                  </div>
                  <div className="grid grid-cols-2 gap-2 font-mono text-[11px]">
                    <div>{t('开仓价', 'Entry')}: <b>${fmtPrice(c.entryPx, 2)}</b></div>
                    <div className="text-right">{t('现价', 'Live')}: <b className={winning ? 'text-up' : 'text-down'}>${fmtPrice(curPx, 2)}</b></div>
                    <div>{t('本金', 'Stake')}: <b>{fmtUSD(c.stake)}</b></div>
                    <div className={`text-right font-bold ${winning ? 'text-up' : 'text-down'}`}>
                      {winning ? t('当前领先 (+80%)', 'In The Money') : t('当前落后', 'Out Of Money')}
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* Settled History */}
      {settledList.length > 0 && (
        <div className="okx-panel rounded-2xl p-5 space-y-3">
          <h3 className="font-bold text-sm flex items-center gap-2">
            <Trophy className="w-4 h-4 text-amber-400" />
            {t('已结算记录', 'Settled Contracts')}
          </h3>
          <div className="overflow-x-auto">
            <table className="w-full text-xs font-mono tabular-nums">
              <thead>
                <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                  <th className="text-left pb-2">{t('标的 / 方向', 'Pair / Dir')}</th>
                  <th className="text-right pb-2">{t('开仓价 → 结算价', 'Entry → Settle')}</th>
                  <th className="text-right pb-2">{t('本金', 'Stake')}</th>
                  <th className="text-right pb-2">{t('结算派彩', 'Payout')}</th>
                  <th className="text-right pb-2">{t('结果', 'Result')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-subtle)]/40">
                {settledList.slice(0, 20).map((c) => (
                  <tr key={c.contractId}>
                    <td className="py-2 font-sans font-bold">
                      {c.instId} <span className={c.direction === 'up' ? 'text-up' : 'text-down'}>{c.direction.toUpperCase()}</span>
                    </td>
                    <td className="text-right">${fmtPrice(c.entryPx, 2)} → ${fmtPrice(c.settlePx, 2)}</td>
                    <td className="text-right">{fmtUSD(c.stake)}</td>
                    <td className={`text-right font-bold ${c.state === 'won' ? 'text-up' : ''}`}>{fmtUSD(c.payout)}</td>
                    <td className="text-right">
                      <span className={`px-2 py-0.5 rounded text-[10px] font-bold ${
                        c.state === 'won' ? 'bg-up/20 text-up' : c.state === 'tie' ? 'bg-white/10 text-white' : 'bg-down/20 text-down'
                      }`}>
                        {c.state.toUpperCase()}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
