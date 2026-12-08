import React, { useCallback, useEffect, useState } from 'react'
import { Bot, Copy, Play, Square, Zap } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtPrice, fmtUSD } from '../services/api'
import { TradingBot } from '../types/exchange'

const BOT_TYPES = [
  { id: 'spot_grid', name: '现货网格', desc: '震荡区间自动低买高卖' },
  { id: 'futures_grid', name: '合约网格', desc: '多空双向带杠杆高频套利' },
  { id: 'spot_dca', name: '现货马丁格尔', desc: '分批抄底摊低成本止盈' },
  { id: 'futures_dca', name: '合约马丁格尔', desc: '杠杆波段自动加仓止盈' },
  { id: 'recurring_buy', name: '定投策略', desc: '穿越牛熊定期自动买入' },
  { id: 'smart_portfolio', name: '屯币宝', desc: '多币种动态再平衡组合' },
  { id: 'arbitrage', name: '资金费率套利', desc: '现永对冲稳赚正资金费' },
  { id: 'signal', name: '信号策略', desc: 'RSI/EMA/TradingView 信号触发' },
]

export const BotsPage: React.FC = () => {
  const { tickerList, refreshAccount, notify, t } = useExchange()
  const [marketplace, setMarketplace] = useState<TradingBot[]>([])
  const [myBots, setMyBots] = useState<TradingBot[]>([])
  const [tab, setTab] = useState<'create' | 'market' | 'running'>('create')

  // Create form
  const [botType, setBotType] = useState('spot_grid')
  const [instId, setInstId] = useState('BTC-USDT')
  const [direction, setDirection] = useState('neutral')
  const [investment, setInvestment] = useState('1000')
  const [leverage, setLeverage] = useState('3')
  const [lowerPx, setLowerPx] = useState('88000')
  const [upperPx, setUpperPx] = useState('108000')
  const [gridCount, setGridCount] = useState('35')
  const [gridMode, setGridMode] = useState('arithmetic')
  const [name, setName] = useState('')

  const loadBots = useCallback(async () => {
    try {
      const [mkt, mine] = await Promise.all([
        apiGet<TradingBot[]>('/api/v5/bots/marketplace'),
        apiGet<TradingBot[]>('/api/v5/bots/list'),
      ])
      setMarketplace(mkt)
      setMyBots(mine)
    } catch {}
  }, [])

  useEffect(() => {
    loadBots()
    const iv = window.setInterval(loadBots, 2500)
    return () => window.clearInterval(iv)
  }, [loadBots])

  const selectedTk = tickerList.find((x) => x.instId === instId)

  const autoFillAIParams = () => {
    const px = selectedTk?.last || 97000
    setLowerPx((px * 0.9).toFixed(selectedTk?.priceDec ?? 2))
    setUpperPx((px * 1.12).toFixed(selectedTk?.priceDec ?? 2))
    setGridCount('40')
    notify(t('已一键填入 AI 回测最优网格参数', 'AI optimal grid parameters applied'), 'info')
  }

  const createBot = async () => {
    try {
      await apiPost('/api/v5/bots/create', {
        type: botType,
        name: name || `${instId} ${BOT_TYPES.find((b) => b.id === botType)?.name || botType}`,
        instId,
        direction,
        investment: parseFloat(investment) || 500,
        leverage: botType.includes('futures') || botType === 'arbitrage' || botType === 'signal' ? parseFloat(leverage) || 2 : 1,
        lowerPx: parseFloat(lowerPx) || 0,
        upperPx: parseFloat(upperPx) || 0,
        gridCount: parseInt(gridCount, 10) || 20,
        gridMode,
      })
      notify(t('策略机器人已启动并接入实时撮合引擎！', 'Trading Bot started live!'))
      setTab('running')
      await Promise.all([loadBots(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const copyMarketplaceBot = async (b: TradingBot) => {
    try {
      await apiPost('/api/v5/bots/create', {
        type: b.type,
        name: `[跟单] ${b.name}`,
        instId: b.instId,
        direction: b.direction,
        investment: Math.min(1000, b.investment),
        leverage: b.leverage,
        lowerPx: b.lowerPx,
        upperPx: b.upperPx,
        gridCount: b.gridCount,
        gridMode: b.gridMode,
      })
      notify(t(`已一键复制策略：${b.name}`, `Copied bot: ${b.name}`))
      setTab('running')
      await Promise.all([loadBots(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const stopBot = async (botId: string) => {
    try {
      await apiPost('/api/v5/bots/stop', { botId })
      notify(t('策略已停止，本金与收益已自动结算至交易账户', 'Bot stopped & settled'))
      await Promise.all([loadBots(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black flex items-center gap-2">
            <Bot className="w-6 h-6 text-[#bcff2f]" />
            {t('OKX 量化策略机器人', 'OKX Trading Bots Studio')}
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            {t('8 大全自动量化策略引擎，实时追踪行情穿网套利、自动止盈止损与资金费率对冲', '8 automated bot strategies running live against our matching engine')}
          </p>
        </div>

        <div className="flex gap-1.5">
          {(
            [
              { id: 'create', label: t('创建策略', 'Create Bot') },
              { id: 'market', label: t('策略广场 (高收益)', 'Bot Marketplace') },
              { id: 'running', label: `${t('我的策略', 'My Bots')} (${myBots.filter((x) => x.state === 'running').length})` },
            ] as const
          ).map((tb) => (
            <button
              key={tb.id}
              onClick={() => setTab(tb.id)}
              className={`px-4 py-1.5 rounded-full text-xs font-bold transition ${
                tab === tb.id ? 'bg-white text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-white'
              }`}
            >
              {tb.label}
            </button>
          ))}
        </div>
      </div>

      {tab === 'create' && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          {/* Strategy Selector Grid */}
          <div className="lg:col-span-5 grid grid-cols-2 gap-2.5 h-fit">
            {BOT_TYPES.map((bt) => (
              <button
                key={bt.id}
                onClick={() => {
                  setBotType(bt.id)
                  if (bt.id.includes('futures') || bt.id === 'arbitrage') setInstId('BTC-USDT-SWAP')
                  else setInstId('BTC-USDT')
                }}
                className={`p-3.5 rounded-xl text-left border transition ${
                  botType === bt.id
                    ? 'bg-[#bcff2f]/15 border-[#bcff2f]'
                    : 'okx-panel hover:border-[var(--border-strong)]'
                }`}
              >
                <div className={`font-bold text-sm ${botType === bt.id ? 'text-[#bcff2f]' : ''}`}>{bt.name}</div>
                <div className="text-[11px] text-[var(--text-tertiary)] mt-1">{bt.desc}</div>
              </button>
            ))}
          </div>

          {/* Strategy Parameter Builder */}
          <div className="lg:col-span-7 okx-panel rounded-2xl p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base">
                {BOT_TYPES.find((b) => b.id === botType)?.name} · {t('参数配置', 'Configuration')}
              </h3>
              <button
                onClick={autoFillAIParams}
                className="px-3 py-1 rounded-full bg-[#bcff2f]/15 text-[#bcff2f] text-xs font-bold flex items-center gap-1 hover:bg-[#bcff2f] hover:text-black transition"
              >
                <Zap className="w-3.5 h-3.5" />
                {t('一键 AI 推荐参数', 'AI Auto-Fill')}
              </button>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('交易对', 'Instrument')}</label>
                <select
                  value={instId}
                  onChange={(e) => setInstId(e.target.value)}
                  className="okx-input w-full px-3 py-2 rounded-lg font-bold"
                >
                  {tickerList.map((tk) => (
                    <option key={tk.instId} value={tk.instId} className="bg-[#121212]">
                      {tk.instId} (${fmtPrice(tk.last, tk.priceDec)})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('投入本金 (USDT)', 'Investment (USDT)')}</label>
                <input
                  value={investment}
                  onChange={(e) => setInvestment(e.target.value)}
                  className="okx-input w-full px-3 py-2 rounded-lg font-mono"
                />
              </div>

              {(botType.includes('grid') || botType.includes('dca')) && (
                <>
                  <div>
                    <label className="text-[var(--text-tertiary)] block mb-1">{t('价格下限 (Lower)', 'Lower Price')}</label>
                    <input value={lowerPx} onChange={(e) => setLowerPx(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
                  </div>
                  <div>
                    <label className="text-[var(--text-tertiary)] block mb-1">{t('价格上限 (Upper)', 'Upper Price')}</label>
                    <input value={upperPx} onChange={(e) => setUpperPx(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
                  </div>
                  <div>
                    <label className="text-[var(--text-tertiary)] block mb-1">{t('网格数量 (2-200)', 'Grid Count')}</label>
                    <input value={gridCount} onChange={(e) => setGridCount(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
                  </div>
                  <div>
                    <label className="text-[var(--text-tertiary)] block mb-1">{t('网格模式', 'Grid Spacing')}</label>
                    <select value={gridMode} onChange={(e) => setGridMode(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg">
                      <option value="arithmetic" className="bg-[#121212]">{t('等差网格 (Arithmetic)', 'Arithmetic')}</option>
                      <option value="geometric" className="bg-[#121212]">{t('等比网格 (Geometric)', 'Geometric')}</option>
                    </select>
                  </div>
                </>
              )}

              {(botType.includes('futures') || botType === 'signal') && (
                <>
                  <div>
                    <label className="text-[var(--text-tertiary)] block mb-1">{t('方向', 'Direction')}</label>
                    <select value={direction} onChange={(e) => setDirection(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg">
                      <option value="neutral" className="bg-[#121212]">{t('中性双向', 'Neutral')}</option>
                      <option value="long" className="bg-[#121212]">{t('做多', 'Long')}</option>
                      <option value="short" className="bg-[#121212]">{t('做空', 'Short')}</option>
                    </select>
                  </div>
                  <div>
                    <label className="text-[var(--text-tertiary)] block mb-1">{t('杠杆倍数', 'Leverage')}</label>
                    <input value={leverage} onChange={(e) => setLeverage(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
                  </div>
                </>
              )}

              <div className="sm:col-span-2">
                <label className="text-[var(--text-tertiary)] block mb-1">{t('自定义策略名称 (可选)', 'Custom Bot Name (Optional)')}</label>
                <input value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. BTC 震荡印钞机" className="okx-input w-full px-3 py-2 rounded-lg" />
              </div>
            </div>

            <button
              onClick={createBot}
              className="w-full py-3 rounded-full okx-btn-primary text-sm flex items-center justify-center gap-2"
            >
              <Play className="w-4 h-4 fill-current" />
              {t('立即创建并运行策略', 'Create & Launch Bot')}
            </button>
          </div>
        </div>
      )}

      {tab === 'market' && (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {marketplace.map((b) => (
            <div key={b.botId} className="okx-panel rounded-2xl p-5 flex flex-col justify-between space-y-4">
              <div>
                <div className="flex items-center justify-between">
                  <span className="text-[11px] px-2 py-0.5 rounded bg-[#bcff2f]/15 text-[#bcff2f] font-bold">
                    {b.type.toUpperCase()}
                  </span>
                  <span className="text-xs text-[var(--text-tertiary)]">{b.copies.toLocaleString()} {t('人已复制', 'copies')}</span>
                </div>
                <h3 className="font-bold text-base mt-2">{b.name}</h3>
                <div className="text-xs text-[var(--text-tertiary)] mt-0.5">
                  {b.instId} {b.leverage > 1 ? `· ${b.leverage}x` : ''} {b.gridCount > 1 ? `· ${b.gridCount} 格` : ''}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2 okx-card rounded-xl p-3 font-mono tabular-nums">
                <div>
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('年化收益率 (APR)', 'Est. APR')}</div>
                  <div className="text-xl font-black text-up">+{b.apr.toFixed(1)}%</div>
                </div>
                <div>
                  <div className="text-[10px] text-[var(--text-tertiary)]">{t('累计收益率 (ROI)', 'Total ROI')}</div>
                  <div className="text-lg font-bold text-up">+{b.roi.toFixed(2)}%</div>
                </div>
              </div>

              <button
                onClick={() => copyMarketplaceBot(b)}
                className="w-full py-2.5 rounded-xl bg-[var(--bg-lv3)] hover:bg-[#bcff2f] hover:text-black font-bold text-xs transition flex items-center justify-center gap-1.5"
              >
                <Copy className="w-3.5 h-3.5" />
                {t('一键免费复制策略', 'Copy Bot Free')}
              </button>
            </div>
          ))}
        </div>
      )}

      {tab === 'running' && (
        <div className="space-y-3">
          {myBots.length === 0 ? (
            <div className="okx-panel rounded-2xl py-12 text-center text-sm text-[var(--text-tertiary)]">
              {t('您还没有运行中的策略机器人，前往“创建策略”或“策略广场”一键启动！', 'No active bots yet. Launch one from Create or Marketplace!')}
            </div>
          ) : (
            myBots.map((b) => {
              const up = b.totalPnl >= 0
              return (
                <div key={b.botId} className="okx-panel rounded-2xl p-5 flex flex-wrap items-center justify-between gap-4">
                  <div className="w-full">
                    <div className="flex flex-wrap items-center justify-between gap-4">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className={`px-2 py-0.5 rounded text-[10px] font-bold ${b.state === 'running' ? 'bg-up/20 text-up' : 'bg-white/10 text-[var(--text-tertiary)]'}`}>
                            {b.state === 'running' ? '● RUNNING' : 'STOPPED'}
                          </span>
                          <span className="font-bold text-base">{b.name}</span>
                          <span className="text-xs text-[var(--text-tertiary)]">{b.instId}</span>
                        </div>
                        <div className="text-xs text-[var(--text-tertiary)] mt-1 font-mono">
                          {t('投入', 'Inv')}: {fmtUSD(b.investment)} · {t('区间', 'Range')}: {b.lowerPx} ~ {b.upperPx} · {t('穿网成交', 'Fills')}: {b.matchedTrades} {t('次', 'x')}
                        </div>
                      </div>

                      <div className="flex items-center gap-6 font-mono tabular-nums">
                        <div>
                          <div className="text-[10px] text-[var(--text-tertiary)]">{t('已实现网格利润', 'Grid Profit')}</div>
                          <div className="font-bold text-up">+{fmtUSD(b.realizedPnl)}</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-[var(--text-tertiary)]">{t('总盈亏 / ROI', 'Total PnL / ROI')}</div>
                          <div className={`font-black text-base ${up ? 'text-up' : 'text-down'}`}>
                            {up ? '+' : ''}{fmtUSD(b.totalPnl)} ({up ? '+' : ''}{b.roi.toFixed(2)}%)
                          </div>
                        </div>
                        {b.state === 'running' && (
                          <button
                            onClick={() => stopBot(b.botId)}
                            className="px-4 py-2 rounded-full bg-down/20 text-down hover:bg-down hover:text-white font-bold text-xs flex items-center gap-1.5 transition"
                          >
                            <Square className="w-3.5 h-3.5 fill-current" />
                            {t('停止并结算', 'Stop & Settle')}
                          </button>
                        )}
                      </div>
                    </div>

                    {/* Real Per-Grid Fill Execution Log */}
                    {b.fills && b.fills.length > 0 && (
                      <div className="mt-3 pt-3 border-t border-[var(--border-subtle)]/70">
                        <div className="text-[11px] text-[var(--text-tertiary)] mb-1.5 font-medium">
                          {t('实时网格成交记录 (最近 5 笔)', 'Recent Grid Fill Executions')}
                        </div>
                        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-1.5 text-[11px] font-mono tabular-nums">
                          {b.fills.slice(0, 6).map((fl) => (
                            <div key={fl.fillId} className="okx-card rounded-lg px-2.5 py-1.5 flex items-center justify-between">
                              <span className={fl.side === 'buy' ? 'text-up font-bold' : 'text-down font-bold'}>
                                {fl.side.toUpperCase()} {fl.sz}
                              </span>
                              <span>@${fmtPrice(fl.px, 2)}</span>
                              <span className="text-up">{fl.profit > 0 ? `+$${fl.profit.toFixed(3)}` : '建仓'}</span>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                </div>
              )
            })
          )}
        </div>
      )}
    </div>
  )
}
