import React, { useCallback, useEffect, useMemo, useState } from 'react'
import { Layers, X } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtPrice, fmtUSD } from '../services/api'
import { OptionContract, OptionPosition } from '../types/exchange'

export const OptionsPage: React.FC = () => {
  const { refreshAccount, notify, t } = useExchange()
  const [uly, setUly] = useState<'BTC' | 'ETH' | 'SOL'>('BTC')
  const [spotPx, setSpotPx] = useState(0)
  const [expiries, setExpiries] = useState<string[]>([])
  const [selectedExp, setSelectedExp] = useState<string>('')
  const [contracts, setContracts] = useState<OptionContract[]>([])
  const [positions, setPositions] = useState<OptionPosition[]>([])
  const [selected, setSelected] = useState<OptionContract | null>(null)
  const [side, setSide] = useState<'buy' | 'sell'>('buy')
  const [qty, setQty] = useState('1')

  const loadData = useCallback(async () => {
    try {
      const [chain, pos] = await Promise.all([
        apiGet<{ spotPx: number; expiries: string[]; contracts: OptionContract[] }>(`/api/v5/options/chain?uly=${uly}`),
        apiGet<OptionPosition[]>('/api/v5/options/positions'),
      ])
      setSpotPx(chain.spotPx)
      setExpiries(chain.expiries)
      setContracts(chain.contracts)
      setPositions(pos)
      setSelectedExp((prev) => (prev && chain.expiries.includes(prev) ? prev : chain.expiries[0] || ''))
    } catch {}
  }, [uly])

  useEffect(() => {
    loadData()
    const iv = window.setInterval(loadData, 4000)
    return () => window.clearInterval(iv)
  }, [loadData])

  // Pair Calls and Puts by Strike for OKX T-Quote Table
  const tRows = useMemo(() => {
    const filtered = contracts.filter((c) => c.expiry === selectedExp)
    const map = new Map<number, { strike: number; call?: OptionContract; put?: OptionContract }>()
    for (const c of filtered) {
      const entry = map.get(c.strike) || { strike: c.strike }
      if (c.optType === 'C') entry.call = c
      else entry.put = c
      map.set(c.strike, entry)
    }
    return Array.from(map.values()).sort((a, b) => a.strike - b.strike)
  }, [contracts, selectedExp])

  const submitOption = async () => {
    if (!selected) return
    try {
      await apiPost('/api/v5/options/order', {
        instId: selected.instId,
        uly: selected.uly,
        expiry: selected.expiry,
        optType: selected.optType,
        strike: selected.strike,
        side,
        contracts: parseFloat(qty) || 1,
      })
      notify(t(`期权成交：${side === 'buy' ? '买入' : '卖出'} ${qty} 张 ${selected.instId}`, `Executed ${selected.instId}`))
      setSelected(null)
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const closeOpt = async (id: string) => {
    try {
      await apiPost('/api/v5/options/close', { id })
      notify(t('期权持仓已平仓结算', 'Option position closed'))
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black flex items-center gap-2">
            <Layers className="w-6 h-6 text-[#bcff2f]" />
            {t('欧式期权 T 型报价盘', 'OKX European Options Chain')}
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            {t('基于 Black-Scholes 模型实时计算隐含波动率微笑 (IV Smile) 与 Delta / Gamma / Theta / Vega', 'Real-time Black-Scholes pricing, IV smile & Greeks (Δ, Γ, Θ, ν)')}
          </p>
        </div>

        <div className="flex items-center gap-2">
          {(['BTC', 'ETH', 'SOL'] as const).map((u) => (
            <button
              key={u}
              onClick={() => setUly(u)}
              className={`px-4 py-1.5 rounded-full text-xs font-bold transition ${
                uly === u ? 'bg-[#bcff2f] text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)]'
              }`}
            >
              {u}-USD
            </button>
          ))}
          <div className="px-3 py-1.5 rounded-full bg-[var(--bg-lv2)] text-xs font-mono">
            {t('标的价格', 'Spot')}: <b className="text-[#bcff2f]">${fmtPrice(spotPx, 2)}</b>
          </div>
        </div>
      </div>

      {/* Expiry Tabs */}
      <div className="flex items-center gap-2">
        <span className="text-xs text-[var(--text-tertiary)]">{t('到期日', 'Expiry')}:</span>
        {expiries.map((exp) => (
          <button
            key={exp}
            onClick={() => setSelectedExp(exp)}
            className={`px-3 py-1 rounded-lg text-xs font-bold ${
              selectedExp === exp ? 'bg-white/15 text-[#bcff2f]' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)]'
            }`}
          >
            {exp}
          </button>
        ))}
      </div>

      {/* T-Quote Table */}
      <div className="okx-panel rounded-2xl overflow-hidden">
        <div className="grid grid-cols-11 text-center text-xs font-bold py-2 bg-[var(--bg-lv0)] border-b border-[var(--border-subtle)]">
          <div className="col-span-5 text-up">{t('看涨期权 (CALLS)', 'CALLS')}</div>
          <div className="col-span-1 text-[#bcff2f]">{t('行权价', 'STRIKE')}</div>
          <div className="col-span-5 text-down">{t('看跌期权 (PUTS)', 'PUTS')}</div>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-xs font-mono tabular-nums">
            <thead>
              <tr className="text-[10px] text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                <th className="py-2 px-2 text-right">Delta</th>
                <th className="py-2 px-2 text-right">IV%</th>
                <th className="py-2 px-2 text-right">Bid</th>
                <th className="py-2 px-2 text-right">Mark</th>
                <th className="py-2 px-2 text-right">Ask</th>
                <th className="py-2 px-3 text-center bg-[var(--bg-lv2)] text-white">Strike</th>
                <th className="py-2 px-2 text-left">Bid</th>
                <th className="py-2 px-2 text-left">Mark</th>
                <th className="py-2 px-2 text-left">Ask</th>
                <th className="py-2 px-2 text-left">IV%</th>
                <th className="py-2 px-2 text-left">Delta</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]/50">
              {tRows.map((row) => {
                const itmCall = row.strike < spotPx
                const itmPut = row.strike > spotPx
                return (
                  <tr key={row.strike} className="hover:bg-white/5">
                    {/* Call side */}
                    <td className={`py-2.5 px-2 text-right ${itmCall ? 'bg-up/5' : ''}`}>{row.call?.delta.toFixed(2)}</td>
                    <td className={`py-2.5 px-2 text-right text-[var(--text-secondary)] ${itmCall ? 'bg-up/5' : ''}`}>{row.call?.iv.toFixed(1)}%</td>
                    <td
                      onClick={() => row.call && setSelected(row.call)}
                      className={`py-2.5 px-2 text-right text-up cursor-pointer hover:underline ${itmCall ? 'bg-up/5' : ''}`}
                    >
                      {row.call?.bidPx.toFixed(2)}
                    </td>
                    <td
                      onClick={() => row.call && setSelected(row.call)}
                      className={`py-2.5 px-2 text-right font-bold cursor-pointer ${itmCall ? 'bg-up/5' : ''}`}
                    >
                      {row.call?.markPx.toFixed(2)}
                    </td>
                    <td
                      onClick={() => row.call && setSelected(row.call)}
                      className={`py-2.5 px-2 text-right text-down cursor-pointer hover:underline ${itmCall ? 'bg-up/5' : ''}`}
                    >
                      {row.call?.askPx.toFixed(2)}
                    </td>

                    {/* Strike */}
                    <td className="py-2.5 px-3 text-center font-black bg-[var(--bg-lv2)] text-[#bcff2f]">
                      ${row.strike.toLocaleString()}
                    </td>

                    {/* Put side */}
                    <td
                      onClick={() => row.put && setSelected(row.put)}
                      className={`py-2.5 px-2 text-left text-up cursor-pointer hover:underline ${itmPut ? 'bg-down/5' : ''}`}
                    >
                      {row.put?.bidPx.toFixed(2)}
                    </td>
                    <td
                      onClick={() => row.put && setSelected(row.put)}
                      className={`py-2.5 px-2 text-left font-bold cursor-pointer ${itmPut ? 'bg-down/5' : ''}`}
                    >
                      {row.put?.markPx.toFixed(2)}
                    </td>
                    <td
                      onClick={() => row.put && setSelected(row.put)}
                      className={`py-2.5 px-2 text-left text-down cursor-pointer hover:underline ${itmPut ? 'bg-down/5' : ''}`}
                    >
                      {row.put?.askPx.toFixed(2)}
                    </td>
                    <td className={`py-2.5 px-2 text-left text-[var(--text-secondary)] ${itmPut ? 'bg-down/5' : ''}`}>{row.put?.iv.toFixed(1)}%</td>
                    <td className={`py-2.5 px-2 text-left ${itmPut ? 'bg-down/5' : ''}`}>{row.put?.delta.toFixed(2)}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Active Option Positions */}
      <div className="okx-panel rounded-2xl p-4">
        <h3 className="font-bold text-sm mb-3">{t('我的期权持仓', 'My Option Positions')} ({positions.length})</h3>
        {positions.length === 0 ? (
          <div className="text-xs text-[var(--text-tertiary)] py-6 text-center">
            {t('点击上方 T 型报价任意 Call / Put 合约价格即可下单体验期权交易', 'Click any Call or Put price in the T-quote chain above to trade.')}
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs font-mono tabular-nums">
              <thead>
                <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                  <th className="text-left pb-2">{t('期权合约', 'Contract')}</th>
                  <th className="text-left pb-2">{t('方向', 'Side')}</th>
                  <th className="text-right pb-2">{t('张数', 'Qty')}</th>
                  <th className="text-right pb-2">{t('开仓价 / 标记价', 'Entry / Mark')}</th>
                  <th className="text-right pb-2">Delta</th>
                  <th className="text-right pb-2">{t('未实现盈亏', 'UPL')}</th>
                  <th className="text-right pb-2">{t('操作', 'Action')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-subtle)]/50">
                {positions.map((op) => (
                  <tr key={op.id}>
                    <td className="py-2.5 font-bold">{op.instId}</td>
                    <td className={op.side === 'buy' ? 'text-up font-bold' : 'text-down font-bold'}>{op.side.toUpperCase()}</td>
                    <td className="text-right">{op.contracts}</td>
                    <td className="text-right">${op.entryPx} / ${op.markPx}</td>
                    <td className="text-right">{op.delta.toFixed(3)}</td>
                    <td className={`text-right font-bold ${op.upl >= 0 ? 'text-up' : 'text-down'}`}>{fmtUSD(op.upl)}</td>
                    <td className="text-right">
                      <button
                        onClick={() => closeOpt(op.id)}
                        className="px-2.5 py-1 rounded bg-down/20 text-down hover:bg-down hover:text-white font-semibold"
                      >
                        {t('平仓', 'Close')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Option Order Ticket Modal */}
      {selected && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-5 w-full max-w-md space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="font-black text-base">{selected.instId}</h3>
                <div className="text-[11px] text-[var(--text-tertiary)]">
                  {selected.optType === 'C' ? 'CALL 看涨' : 'PUT 看跌'} · IV {selected.iv}% · Strike ${selected.strike.toLocaleString()}
                </div>
              </div>
              <button onClick={() => setSelected(null)}><X className="w-4 h-4" /></button>
            </div>

            <div className="grid grid-cols-4 gap-2 text-center okx-card rounded-xl p-2.5 text-xs font-mono">
              <div><div className="text-[10px] text-[var(--text-tertiary)]">Delta Δ</div><div className="font-bold">{selected.delta}</div></div>
              <div><div className="text-[10px] text-[var(--text-tertiary)]">Gamma Γ</div><div className="font-bold">{selected.gamma.toFixed(5)}</div></div>
              <div><div className="text-[10px] text-[var(--text-tertiary)]">Theta Θ</div><div className="font-bold text-down">{selected.theta}</div></div>
              <div><div className="text-[10px] text-[var(--text-tertiary)]">Vega ν</div><div className="font-bold">{selected.vega}</div></div>
            </div>

            {/* Interactive SVG Option Expiry Payoff Diagram */}
            <OptionPayoffSVG
              isCall={selected.optType === 'C'}
              isBuy={side === 'buy'}
              strike={selected.strike}
              premium={selected.markPx}
              spot={spotPx}
              qty={parseFloat(qty) || 1}
            />

            <div className="grid grid-cols-2 gap-2">
              <button
                onClick={() => setSide('buy')}
                className={`py-2 rounded-lg text-xs font-bold ${side === 'buy' ? 'bg-up text-white' : 'bg-[var(--bg-lv2)]'}`}
              >
                {t('买入期权 (支付权利金)', 'Buy Option')}
              </button>
              <button
                onClick={() => setSide('sell')}
                className={`py-2 rounded-lg text-xs font-bold ${side === 'sell' ? 'bg-down text-white' : 'bg-[var(--bg-lv2)]'}`}
              >
                {t('卖出期权 (收取权利金)', 'Sell Option')}
              </button>
            </div>

            <div>
              <label className="text-xs text-[var(--text-tertiary)] block mb-1">{t('合约张数', 'Contracts')}</label>
              <input value={qty} onChange={(e) => setQty(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
              <div className="flex justify-between text-xs mt-2 text-[var(--text-secondary)]">
                <span>{t('权利金估值', 'Est. Premium')}</span>
                <span className="font-mono font-bold text-[#bcff2f]">{fmtUSD(selected.markPx * (parseFloat(qty) || 0))}</span>
              </div>
            </div>

            <button onClick={submitOption} className="w-full py-3 rounded-full okx-btn-primary text-sm">
              {t('立即下单成交', 'Execute Option Order')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}

const OptionPayoffSVG: React.FC<{
  isCall: boolean
  isBuy: boolean
  strike: number
  premium: number
  spot: number
  qty: number
}> = ({ isCall, isBuy, strike, premium, spot, qty }) => {
  const minS = strike * 0.78
  const maxS = strike * 1.22
  const pts: { s: number; pnl: number }[] = []
  for (let i = 0; i <= 40; i++) {
    const s = minS + ((maxS - minS) * i) / 40
    const intr = isCall ? Math.max(0, s - strike) : Math.max(0, strike - s)
    const pnl = (isBuy ? intr - premium : premium - intr) * qty
    pts.push({ s, pnl })
  }
  const minP = Math.min(...pts.map((p) => p.pnl), -premium * qty)
  const maxP = Math.max(...pts.map((p) => p.pnl), premium * qty)
  const rangeP = maxP - minP || 1
  const W = 360
  const H = 108
  const zeroY = H - 14 - ((0 - minP) / rangeP) * (H - 28)
  const spotX = ((Math.min(maxS, Math.max(minS, spot)) - minS) / (maxS - minS)) * W
  const breakeven = isCall ? strike + premium : strike - premium

  const poly = pts
    .map((p) => {
      const x = ((p.s - minS) / (maxS - minS)) * W
      const y = H - 14 - ((p.pnl - minP) / rangeP) * (H - 28)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  return (
    <div className="okx-card rounded-xl p-3 space-y-1.5">
      <div className="flex justify-between text-[10px] text-[var(--text-tertiary)] font-mono">
        <span>到期盈亏曲线 (Payoff at Expiry)</span>
        <span>盈亏平衡: <b className="text-white">${breakeven.toFixed(0)}</b></span>
      </div>
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full h-24">
        <line x1="0" y1={zeroY} x2={W} y2={zeroY} stroke="#333" strokeDasharray="3 3" />
        <line x1={spotX} y1="6" x2={spotX} y2={H - 10} stroke="#f59e0b" strokeDasharray="2 2" />
        <polyline fill="none" stroke={isBuy ? '#00b865' : '#f6465d'} strokeWidth="2" points={poly} />
        <text x={Math.min(W - 44, Math.max(4, spotX - 18))} y="12" fill="#f59e0b" fontSize="9" fontFamily="monospace">
          Spot
        </text>
      </svg>
    </div>
  )
}
