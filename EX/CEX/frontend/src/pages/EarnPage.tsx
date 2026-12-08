import React, { useCallback, useEffect, useState } from 'react'
import { Coins, Landmark, Rocket, ShieldCheck, X } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtCompact, fmtUSD } from '../services/api'
import { EarnProduct, EarnSubscription, LoanPosition } from '../types/exchange'
import { CoinIcon } from '../components/CoinIcon'

export const EarnPage: React.FC = () => {
  const { tickers, refreshAccount, notify, t } = useExchange()
  const [section, setSection] = useState<'all' | 'simple' | 'staking' | 'structured' | 'jumpstart' | 'loans'>('all')
  const [products, setProducts] = useState<EarnProduct[]>([])
  const [subs, setSubs] = useState<EarnSubscription[]>([])
  const [loans, setLoans] = useState<LoanPosition[]>([])

  // Subscribe modal
  const [selProd, setSelProd] = useState<EarnProduct | null>(null)
  const [subAmt, setSubAmt] = useState('500')

  // Loan form
  const [borrowCcy, setBorrowCcy] = useState('USDT')
  const [borrowAmt, setBorrowAmt] = useState('3000')
  const [collatCcy, setCollatCcy] = useState('BTC')
  const [collatAmt, setCollatAmt] = useState('0.08')

  const loadData = useCallback(async () => {
    try {
      const [p, s, l] = await Promise.all([
        apiGet<EarnProduct[]>('/api/v5/earn/products'),
        apiGet<EarnSubscription[]>('/api/v5/earn/positions'),
        apiGet<LoanPosition[]>('/api/v5/loan/positions'),
      ])
      setProducts(p)
      setSubs(s)
      setLoans(l)
    } catch {}
  }, [])

  useEffect(() => {
    loadData()
    const iv = window.setInterval(loadData, 3500)
    return () => window.clearInterval(iv)
  }, [loadData])

  const filteredProducts = products.filter((p) => {
    if (section === 'all') return true
    if (section === 'simple') return p.category === 'simple_flexible' || p.category === 'simple_fixed'
    if (section === 'staking') return p.category === 'onchain_staking'
    if (section === 'structured') return p.category === 'dual_invest' || p.category === 'shark_fin'
    if (section === 'jumpstart') return p.category === 'jumpstart'
    return false
  })

  const handleSubscribe = async () => {
    if (!selProd) return
    try {
      await apiPost('/api/v5/earn/subscribe', {
        productId: selProd.productId,
        amt: parseFloat(subAmt) || selProd.minAmt,
      })
      notify(t(`申购成功：${selProd.name} (${subAmt} ${selProd.ccy})`, `Subscribed to ${selProd.name}`))
      setSelProd(null)
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleRedeem = async (subId: string) => {
    try {
      await apiPost('/api/v5/earn/redeem', { subId })
      notify(t('本金与实时利息已赎回至资金账户', 'Redeemed principal & accrued yield'))
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleBorrow = async () => {
    try {
      await apiPost('/api/v5/loan/borrow', {
        borrowCcy,
        borrowAmt: parseFloat(borrowAmt) || 0,
        collateralCcy: collatCcy,
        collateralAmt: parseFloat(collatAmt) || 0,
      })
      notify(t(`质押借币成功：${borrowAmt} ${borrowCcy} 已到账交易账户`, `Borrowed ${borrowAmt} ${borrowCcy}`))
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const handleRepay = async (loanId: string) => {
    try {
      await apiPost('/api/v5/loan/repay', { loanId })
      notify(t('借款已还清，质押品已释放', 'Loan repaid & collateral released'))
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  // Live LTV Preview
  const collatPx = collatCcy === 'USDT' ? 1 : tickers[`${collatCcy}-USDT`]?.last || (collatCcy === 'BTC' ? 97000 : 3650)
  const borrowPx = borrowCcy === 'USDT' || borrowCcy === 'USDC' ? 1 : tickers[`${borrowCcy}-USDT`]?.last || 1
  const previewLTV =
    (parseFloat(collatAmt) || 0) * collatPx > 0
      ? (((parseFloat(borrowAmt) || 0) * borrowPx) / ((parseFloat(collatAmt) || 0) * collatPx)) * 100
      : 0

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black flex items-center gap-2">
            <Coins className="w-6 h-6 text-[#bcff2f]" />
            {t('OKX 金融赚币 & 质押借币', 'OKX Grow, Earn & Crypto Loans')}
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            {t('简单赚币、链上质押、双币赢、保本鲨鱼鳍、Jumpstart 新币挖矿与弹性 LTV 质押借贷', 'Simple Earn, On-Chain Staking, Dual Investment, Shark Fin, Jumpstart & Crypto Loans')}
          </p>
        </div>

        <div className="flex flex-wrap gap-1.5 text-xs">
          {(
            [
              { id: 'all', label: t('全部理财', 'All Earn') },
              { id: 'simple', label: t('简单赚币', 'Simple Earn') },
              { id: 'staking', label: t('链上质押', 'Staking') },
              { id: 'structured', label: t('双币赢 / 鲨鱼鳍', 'Structured') },
              { id: 'jumpstart', label: 'Jumpstart' },
              { id: 'loans', label: t('质押借币 (Loans)', 'Crypto Loans') },
            ] as const
          ).map((tb) => (
            <button
              key={tb.id}
              onClick={() => setSection(tb.id)}
              className={`px-3.5 py-1.5 rounded-full font-bold transition ${
                section === tb.id ? 'bg-white text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-white'
              }`}
            >
              {tb.label}
            </button>
          ))}
        </div>
      </div>

      {/* Active Earn Positions */}
      {subs.length > 0 && section !== 'loans' && (
        <div className="okx-panel rounded-2xl p-5 space-y-3">
          <h3 className="font-bold text-sm">{t('我的持仓赚币 (实时计息)', 'My Active Earn Positions (Live Yield)')}</h3>
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
            {subs.map((s) => (
              <div key={s.subId} className="okx-card rounded-xl p-4 flex flex-col justify-between gap-3">
                <div className="flex items-start justify-between">
                  <div>
                    <div className="font-bold text-sm">{s.productName}</div>
                    <div className="text-[11px] text-[var(--text-tertiary)]">APR {s.apr}% · {s.state.toUpperCase()}</div>
                  </div>
                  <span className="text-xs font-mono font-bold text-[#bcff2f]">{s.principal} {s.ccy}</span>
                </div>
                <div className="flex items-center justify-between text-xs font-mono">
                  <span className="text-[var(--text-tertiary)]">{t('已产生收益', 'Accrued Yield')}:</span>
                  <span className="text-up font-bold">+{s.accruedYield.toFixed(6)} {s.ccy}</span>
                </div>
                {s.state === 'earning' && (
                  <button
                    onClick={() => handleRedeem(s.subId)}
                    className="w-full py-1.5 rounded-lg bg-[var(--bg-lv3)] hover:bg-[#bcff2f] hover:text-black text-xs font-bold transition"
                  >
                    {t('立即赎回 (本息到账)', 'Redeem Instantly')}
                  </button>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      {section !== 'loans' ? (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {filteredProducts.map((p) => (
            <div key={p.productId} className="okx-panel rounded-2xl p-5 flex flex-col justify-between space-y-4 hover:border-[#bcff2f]/50 transition">
              <div>
                <div className="flex items-center justify-between">
                  <span className="text-[10px] px-2 py-0.5 rounded bg-[#bcff2f]/15 text-[#bcff2f] font-bold">{p.tag}</span>
                  <span className="text-[11px] text-[var(--text-tertiary)]">{p.riskLevel}</span>
                </div>
                <h3 className="font-bold text-base mt-2 flex items-center gap-2">
                  <CoinIcon ccy={p.ccy} size={22} />
                  {p.category === 'jumpstart' && <Rocket className="w-4 h-4 text-amber-400" />}
                  <span>{p.name}</span>
                </h3>
                <div className="mt-3 flex items-baseline gap-2">
                  <span className="text-3xl font-black text-up font-mono">
                    {p.maxApr ? `${p.apr}% ~ ${p.maxApr}%` : `${p.apr.toFixed(2)}%`}
                  </span>
                  <span className="text-xs text-[var(--text-tertiary)]">APR</span>
                </div>
                <div className="text-xs text-[var(--text-tertiary)] mt-2 space-y-0.5">
                  <div>{t('期限', 'Term')}: {p.termDays === 0 ? t('活期 (随存随取)', 'Flexible') : `${p.termDays} ${t('天', 'Days')}`}</div>
                  <div>{t('总质押规模', 'TVL')}: {fmtCompact(p.totalStaked)} {p.ccy}</div>
                  {p.targetPx ? <div>{t('挂钩目标价', 'Target Strike')}: ${p.targetPx.toLocaleString()}</div> : null}
                  {p.rangeLow ? <div>{t('高息区间', 'Yield Range')}: ${p.rangeLow.toLocaleString()} ~ ${p.rangeHigh?.toLocaleString()}</div> : null}
                </div>
              </div>
              <button
                onClick={() => {
                  setSelProd(p)
                  setSubAmt(String(Math.max(p.minAmt, p.ccy === 'USDT' ? 500 : p.minAmt * 10)))
                }}
                className="w-full py-2.5 rounded-full okx-btn-primary text-xs transition"
              >
                {t('立即申购赚币', 'Subscribe Now')}
              </button>
            </div>
          ))}
        </div>
      ) : (
        /* Crypto Loans Desk */
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div className="lg:col-span-5 okx-panel rounded-2xl p-6 space-y-4">
            <h3 className="font-bold text-base flex items-center gap-2">
              <Landmark className="w-5 h-5 text-[#bcff2f]" />
              {t('活期质押借币 (支持多币种抵押)', 'Flexible Crypto Loan')}
            </h3>
            <div className="space-y-3 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="text-[var(--text-tertiary)] block mb-1">{t('借入币种', 'Borrow Asset')}</label>
                  <select value={borrowCcy} onChange={(e) => setBorrowCcy(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-bold">
                    {['USDT', 'USDC', 'ETH', 'SOL'].map((c) => <option key={c} value={c} className="bg-[#121212]">{c}</option>)}
                  </select>
                </div>
                <div>
                  <label className="text-[var(--text-tertiary)] block mb-1">{t('借入数量', 'Borrow Amount')}</label>
                  <input value={borrowAmt} onChange={(e) => setBorrowAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="text-[var(--text-tertiary)] block mb-1">{t('质押币种', 'Collateral Asset')}</label>
                  <select value={collatCcy} onChange={(e) => setCollatCcy(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-bold">
                    {['BTC', 'ETH', 'SOL', 'OKB'].map((c) => <option key={c} value={c} className="bg-[#121212]">{c}</option>)}
                  </select>
                </div>
                <div>
                  <label className="text-[var(--text-tertiary)] block mb-1">{t('质押数量', 'Collateral Amount')}</label>
                  <input value={collatAmt} onChange={(e) => setCollatAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
                </div>
              </div>

              <div className="okx-card rounded-xl p-3.5 space-y-1.5 font-mono">
                <div className="flex justify-between">
                  <span className="text-[var(--text-tertiary)]">{t('初始质押率 (LTV)', 'Initial LTV')}</span>
                  <span className={`font-black ${previewLTV > 70 ? 'text-down' : 'text-up'}`}>{previewLTV.toFixed(2)}% (Max 70%)</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-[var(--text-tertiary)]">{t('补仓预警 / 强平 LTV', 'Margin Call / Liq LTV')}</span>
                  <span>78% / 85%</span>
                </div>
                <div className="flex justify-between">
                  <span className="text-[var(--text-tertiary)]">{t('年化借款利率', 'Annual Rate')}</span>
                  <span className="text-[#bcff2f]">6.25%</span>
                </div>
              </div>
            </div>

            <button
              onClick={handleBorrow}
              className="w-full py-3 rounded-full okx-btn-primary text-sm"
            >
              {t('确认质押借币', 'Confirm Borrow')}
            </button>
          </div>

          <div className="lg:col-span-7 okx-panel rounded-2xl p-6 space-y-4">
            <h3 className="font-bold text-base">{t('我的借币订单', 'Active Crypto Loans')} ({loans.length})</h3>
            {loans.length === 0 ? (
              <div className="text-xs text-[var(--text-tertiary)] py-12 text-center">
                {t('暂无进行中的质押借币，左侧输入 BTC/ETH 质押数量即可瞬时借出 USDT', 'No active loans. Collateralize BTC or ETH on the left to borrow USDT.')}
              </div>
            ) : (
              <div className="space-y-3">
                {loans.map((ln) => (
                  <div key={ln.loanId} className="okx-card rounded-xl p-4 flex flex-wrap items-center justify-between gap-4">
                    <div>
                      <div className="font-bold flex items-center gap-2">
                        <span>{t('借入', 'Borrowed')} {ln.borrowAmt} {ln.borrowCcy}</span>
                        <span className={`text-[10px] px-1.5 py-0.5 rounded font-bold ${ln.state === 'active' ? 'bg-up/20 text-up' : 'bg-white/10 text-[var(--text-tertiary)]'}`}>
                          {ln.state.toUpperCase()}
                        </span>
                      </div>
                      <div className="text-xs text-[var(--text-tertiary)] mt-1 font-mono">
                        {t('质押物', 'Collateral')}: {ln.collateralAmt} {ln.collateralCcy} · {t('应计利息', 'Interest')}: {ln.accruedInterest.toFixed(6)} {ln.borrowCcy}
                      </div>
                    </div>
                    <div className="flex items-center gap-4 font-mono">
                      <div className="text-right">
                        <div className="text-[10px] text-[var(--text-tertiary)]">Live LTV</div>
                        <div className={`font-black ${ln.currentLtv > 75 ? 'text-down' : 'text-up'}`}>{ln.currentLtv.toFixed(2)}%</div>
                      </div>
                      {ln.state === 'active' && (
                        <button
                          onClick={() => handleRepay(ln.loanId)}
                          className="px-4 py-2 rounded-xl bg-[#bcff2f] text-black font-bold text-xs"
                        >
                          {t('一键还款解押', 'Repay & Unlock')}
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Subscribe Modal */}
      {selProd && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-black text-base">{selProd.name}</h3>
              <button onClick={() => setSelProd(null)}><X className="w-4 h-4" /></button>
            </div>
            <div className="okx-card rounded-xl p-3.5 text-xs space-y-1.5">
              <div className="flex justify-between">
                <span className="text-[var(--text-tertiary)]">APR</span>
                <span className="font-mono font-black text-up text-base">{selProd.apr}%</span>
              </div>
              <div className="flex justify-between">
                <span className="text-[var(--text-tertiary)]">{t('起投门槛', 'Min Amount')}</span>
                <span className="font-mono">{selProd.minAmt} {selProd.ccy}</span>
              </div>
              <div className="flex items-center gap-1 text-[11px] text-[#bcff2f] pt-1">
                <ShieldCheck className="w-3.5 h-3.5" />
                {t('自动从资金/交易账户扣款，按秒实时计息', 'Auto-deducts from Funding/Trading; live interest accrual')}
              </div>
            </div>
            <div>
              <label className="text-xs text-[var(--text-tertiary)] block mb-1">{t('申购金额', 'Amount')} ({selProd.ccy})</label>
              <input value={subAmt} onChange={(e) => setSubAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
            </div>
            <button onClick={handleSubscribe} className="w-full py-3 rounded-full okx-btn-primary text-sm">
              {t('确认申购', 'Confirm Subscription')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
