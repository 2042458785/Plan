import React, { useCallback, useEffect, useState } from 'react'
import {
  ArrowDownToLine,
  ArrowLeftRight,
  ArrowUpFromLine,
  CheckCircle2,
  Copy,
  FileText,
  ShieldCheck,
  Wallet,
  X,
} from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtUSD } from '../services/api'
import { ChainNetwork, DepositWithdrawRecord, LedgerBill, ProofOfReserves } from '../types/exchange'
import { CoinIcon } from '../components/CoinIcon'
import { QRCodeSVG } from '../components/QRCodeSVG'
import { Sparkline } from '../components/Sparkline'

export const AssetsPage: React.FC = () => {
  const { overview, hideBalances, refreshAccount, notify, t } = useExchange()
  const [tab, setTab] = useState<'overview' | 'funding' | 'trading' | 'earn' | 'bills' | 'por'>('overview')
  const [bills, setBills] = useState<LedgerBill[]>([])
  const [dwHistory, setDwHistory] = useState<DepositWithdrawRecord[]>([])
  const [chains, setChains] = useState<Record<string, ChainNetwork[]>>({})
  const [por, setPor] = useState<ProofOfReserves | null>(null)
  const [clientVerified, setClientVerified] = useState<boolean | null>(null)

  // Modals
  const [modal, setModal] = useState<'none' | 'transfer' | 'deposit' | 'withdraw'>('none')
  const [trfCcy, setTrfCcy] = useState('USDT')
  const [trfFrom, setTrfFrom] = useState<'funding' | 'trading' | 'earn'>('funding')
  const [trfTo, setTrfTo] = useState<'funding' | 'trading' | 'earn'>('trading')
  const [trfAmt, setTrfAmt] = useState('1000')

  const [dwCcy, setDwCcy] = useState('USDT')
  const [dwChain, setDwChain] = useState('TRC20')
  const [dwAddr, setDwAddr] = useState('')
  const [depAddr, setDepAddr] = useState('')
  const [dwAmt, setDwAmt] = useState('5000')

  const loadExtra = useCallback(async () => {
    try {
      const [b, dw, ch, p] = await Promise.all([
        apiGet<LedgerBill[]>('/api/v5/asset/bills?limit=60'),
        apiGet<DepositWithdrawRecord[]>('/api/v5/asset/history'),
        apiGet<Record<string, ChainNetwork[]>>('/api/v5/public/chains'),
        apiGet<ProofOfReserves>('/api/v5/asset/por'),
      ])
      setBills(b)
      setDwHistory(dw)
      setChains(ch)
      setPor(p)
    } catch {}
  }, [])

  useEffect(() => {
    loadExtra()
  }, [loadExtra])

  useEffect(() => {
    const nets = chains[dwCcy]
    if (nets && nets.length > 0 && !nets.some((n) => n.chain === dwChain)) {
      setDwChain(nets[0].chain)
    }
  }, [dwCcy, chains, dwChain])

  useEffect(() => {
    if (modal === 'deposit') {
      apiGet<{ address: string }>(`/api/v5/asset/deposit-address?ccy=${dwCcy}&chain=${dwChain}`)
        .then((r) => setDepAddr(r.address))
        .catch(() => {})
    }
  }, [modal, dwCcy, dwChain])

  const submitTransfer = async () => {
    try {
      await apiPost('/api/v5/asset/transfer', {
        ccy: trfCcy,
        from: trfFrom,
        to: trfTo,
        amt: parseFloat(trfAmt) || 0,
      })
      notify(t(`划转成功：${trfAmt} ${trfCcy} (${trfFrom} → ${trfTo})`, 'Transfer completed'))
      setModal('none')
      await Promise.all([refreshAccount(), loadExtra()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const submitDeposit = async () => {
    try {
      await apiPost('/api/v5/asset/deposit', {
        ccy: dwCcy,
        chain: dwChain,
        amt: parseFloat(dwAmt) || 0,
      })
      notify(t(`链上充币已确认入账：+${dwAmt} ${dwCcy} (${dwChain})`, `Deposit credited: +${dwAmt} ${dwCcy}`))
      setModal('none')
      await Promise.all([refreshAccount(), loadExtra()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const submitWithdraw = async () => {
    try {
      await apiPost('/api/v5/asset/withdraw', {
        ccy: dwCcy,
        chain: dwChain,
        addr: dwAddr,
        amt: parseFloat(dwAmt) || 0,
      })
      notify(t(`提币已广播上链：${dwAmt} ${dwCcy} (${dwChain})`, `Withdrawal broadcast: ${dwAmt} ${dwCcy}`))
      setModal('none')
      await Promise.all([refreshAccount(), loadExtra()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  // Real browser-side WebCrypto SHA-256 Merkle Tree Verification!
  const verifyMerkleInBrowser = async () => {
    if (!por) return
    const sha256Hex = async (str: string) => {
      const buf = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(str))
      return Array.from(new Uint8Array(buf))
        .map((b) => b.toString(16).padStart(2, '0'))
        .join('')
    }
    let cur = por.userLeafHash
    for (const step of por.merklePath) {
      cur = step.position === 'left' ? await sha256Hex(`node:${step.hash}:${cur}`) : await sha256Hex(`node:${cur}:${step.hash}`)
    }
    const ok = cur === por.merkleRoot
    setClientVerified(ok)
    notify(
      ok
        ? t('浏览器本地 SHA-256 默克尔路径独立验真通过！100% 匹配根哈希', 'Browser SHA-256 Merkle Proof Verified 100%!')
        : t('默克尔根哈希校验不匹配', 'Merkle verification failed'),
      ok ? 'success' : 'error'
    )
  }

  const visibleBalances = (overview?.balances || []).filter((b) => {
    if (tab === 'funding' || tab === 'trading' || tab === 'earn') return b.bucket === tab
    return true
  })

  // Aggregate total equity by coin across all buckets for SVG Donut Chart
  const coinSlices = React.useMemo(() => {
    const map: Record<string, number> = {}
    for (const b of overview?.balances || []) {
      map[b.ccy] = (map[b.ccy] || 0) + b.eqUsd
    }
    const palette = ['#ffffff', '#00b865', '#f7931a', '#627eea', '#9945ff', '#38bdf8', '#f59e0b']
    const sorted = Object.entries(map)
      .filter(([, v]) => v > 0.01)
      .sort((a, b) => b[1] - a[1])
    const tot = sorted.reduce((acc, [, v]) => acc + v, 0) || 1
    return sorted.slice(0, 6).map(([ccy, usd], idx) => ({
      ccy,
      usd,
      pct: (usd / tot) * 100,
      color: palette[idx % palette.length],
    }))
  }, [overview?.balances])

  const totalEq = overview?.totalEqUsd || 1

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      {/* Top Equity Hero */}
      <div className="okx-panel rounded-2xl p-6 flex flex-wrap items-center justify-between gap-6">
        <div>
          <div className="text-xs text-[var(--text-tertiary)] flex items-center gap-1.5">
            <Wallet className="w-4 h-4 text-[#bcff2f]" />
            {t('资产总览 (复式记账实时核算)', 'Total Assets Overview')}
          </div>
          <div className="mt-2 flex items-baseline gap-3">
            <span className="text-3xl sm:text-4xl font-black font-mono tabular-nums">
              {hideBalances ? '********' : fmtUSD(overview?.totalEqUsd)}
            </span>
            <span className="text-sm text-[var(--text-tertiary)] font-mono">
              ≈ {hideBalances ? '***' : `${overview?.totalEqBtc?.toFixed(5) || 0} BTC`}
            </span>
          </div>

          <div className="mt-4 flex flex-wrap gap-4 text-xs font-mono">
            <div>
              <span className="text-[var(--text-tertiary)]">{t('交易账户', 'Trading')}: </span>
              <b>{hideBalances ? '***' : fmtUSD(overview?.tradingEqUsd)}</b>
            </div>
            <div>
              <span className="text-[var(--text-tertiary)]">{t('资金账户', 'Funding')}: </span>
              <b>{hideBalances ? '***' : fmtUSD(overview?.fundingEqUsd)}</b>
            </div>
            <div>
              <span className="text-[var(--text-tertiary)]">{t('金融账户', 'Earn')}: </span>
              <b>{hideBalances ? '***' : fmtUSD(overview?.earnEqUsd)}</b>
            </div>
          </div>

          {/* Allocation Progress Bar */}
          <div className="mt-3 w-full max-w-md h-2 rounded-full overflow-hidden flex bg-[var(--bg-lv3)]">
            <div className="bg-[#bcff2f]" style={{ width: `${((overview?.tradingEqUsd || 0) / totalEq) * 100}%` }} />
            <div className="bg-[#25a750]" style={{ width: `${((overview?.fundingEqUsd || 0) / totalEq) * 100}%` }} />
            <div className="bg-sky-400" style={{ width: `${((overview?.earnEqUsd || 0) / totalEq) * 100}%` }} />
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-4">
          {overview?.equityCurve && overview.equityCurve.length > 1 && (
            <div className="hidden xl:flex flex-col items-end pr-4 border-r border-[var(--border-subtle)]">
              <span className="text-[10px] text-[var(--text-tertiary)] mb-1">{t('实时净值曲线', 'Live Equity Curve')}</span>
              <Sparkline data={overview.equityCurve} positive={(overview.todayPnlUsd ?? 0) >= 0} width={140} height={36} />
            </div>
          )}
          <div className="flex flex-wrap gap-2.5">
            <button
              onClick={() => setModal('deposit')}
              className="px-5 py-2.5 rounded-full okx-btn-primary text-xs flex items-center gap-1.5"
            >
              <ArrowDownToLine className="w-4 h-4" />
              {t('多链充币', 'Deposit')}
            </button>
            <button
              onClick={() => setModal('withdraw')}
              className="px-5 py-2.5 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-strong)] font-bold text-xs flex items-center gap-1.5"
            >
              <ArrowUpFromLine className="w-4 h-4" />
              {t('链上提币', 'Withdraw')}
            </button>
            <button
              onClick={() => setModal('transfer')}
              className="px-5 py-2.5 rounded-full border border-[var(--border-strong)] hover:border-white font-bold text-xs flex items-center gap-1.5"
            >
              <ArrowLeftRight className="w-4 h-4" />
              {t('资金划转 (0费)', 'Transfer')}
            </button>
          </div>
        </div>
      </div>

      {/* Sub-Navigation */}
      <div className="flex flex-wrap gap-1.5 text-xs">
        {(
          [
            { id: 'overview', label: t('全部资产', 'All Assets') },
            { id: 'trading', label: t('交易账户', 'Trading Account') },
            { id: 'funding', label: t('资金账户', 'Funding Account') },
            { id: 'earn', label: t('金融账户', 'Earn Account') },
            { id: 'bills', label: t('复式账单明细', 'Ledger Bills') },
            { id: 'por', label: t('🛡️ 储备金证明 (PoR)', '🛡️ Proof of Reserves') },
          ] as const
        ).map((tb) => (
          <button
            key={tb.id}
            onClick={() => setTab(tb.id)}
            className={`px-4 py-1.5 rounded-full font-bold transition ${
              tab === tb.id ? 'bg-[#bcff2f] text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)]'
            }`}
          >
            {tb.label}
          </button>
        ))}
      </div>

      {/* Balances Table + Interactive SVG Asset Allocation Donut Chart */}
      {(tab === 'overview' || tab === 'funding' || tab === 'trading' || tab === 'earn') && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          {tab === 'overview' && coinSlices.length > 0 && (
            <div className="lg:col-span-4 okx-panel rounded-2xl p-5 flex flex-col justify-between">
              <h3 className="font-bold text-sm mb-3">{t('资产币种分布 (按实盘市价)', 'Asset Allocation by Coin')}</h3>
              <div className="flex items-center justify-center py-2">
                <AllocationDonutSVG slices={coinSlices} totalLabel={hideBalances ? '****' : fmtUSD(overview?.totalEqUsd)} />
              </div>
              <div className="space-y-2 mt-4 text-xs">
                {coinSlices.map((sl) => (
                  <div key={sl.ccy} className="flex items-center justify-between font-mono">
                    <div className="flex items-center gap-2 font-sans">
                      <span className="w-2.5 h-2.5 rounded-full" style={{ backgroundColor: sl.color }} />
                      <CoinIcon ccy={sl.ccy} size={18} />
                      <span className="font-bold">{sl.ccy}</span>
                    </div>
                    <div className="text-right">
                      <span className="font-bold">{sl.pct.toFixed(1)}%</span>
                      <span className="text-[var(--text-tertiary)] ml-2">{hideBalances ? '***' : fmtUSD(sl.usd)}</span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          <div className={`${tab === 'overview' && coinSlices.length > 0 ? 'lg:col-span-8' : 'lg:col-span-12'} okx-panel rounded-2xl overflow-hidden`}>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-xs text-[var(--text-tertiary)] bg-[var(--bg-lv0)] border-b border-[var(--border-subtle)]">
                  <th className="text-left py-3 px-4">{t('币种', 'Asset')}</th>
                  <th className="text-left py-3 px-3">{t('账户类型', 'Bucket')}</th>
                  <th className="text-right py-3 px-3">{t('可用余额', 'Available')}</th>
                  <th className="text-right py-3 px-3">{t('下单冻结', 'Frozen')}</th>
                  <th className="text-right py-3 px-3">{t('保证金折算率', 'Collateral Haircut')}</th>
                  <th className="text-right py-3 px-4">{t('估值 (USD)', 'Equity USD')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-subtle)]/50 font-mono tabular-nums">
                {visibleBalances.map((b, i) => (
                  <tr key={`${b.bucket}-${b.ccy}-${i}`} className="hover:bg-white/5">
                    <td className="py-3 px-4 font-sans font-bold">
                      <div className="flex items-center gap-2">
                        <CoinIcon ccy={b.ccy} size={22} />
                        <span>{b.ccy}</span>
                      </div>
                    </td>
                    <td className="py-3 px-3 font-sans text-xs">
                      <span className="px-2 py-0.5 rounded bg-[var(--bg-lv3)] text-[var(--text-secondary)] uppercase">
                        {b.bucket}
                      </span>
                    </td>
                    <td className="py-3 px-3 text-right">{hideBalances ? '***' : b.availBal.toFixed(6)}</td>
                    <td className="py-3 px-3 text-right text-[var(--text-tertiary)]">{hideBalances ? '***' : b.frozenBal.toFixed(6)}</td>
                    <td className="py-3 px-3 text-right text-[#bcff2f]">{Math.round(b.disEqRatio * 100)}%</td>
                    <td className="py-3 px-4 text-right font-bold">{hideBalances ? '***' : fmtUSD(b.eqUsd)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          </div>
        </div>
      )}

      {/* Double-Entry Bills Ledger + Deposit/Withdraw History */}
      {tab === 'bills' && (
        <div className="space-y-4">
          {dwHistory.length > 0 && (
            <div className="okx-panel rounded-2xl p-5 space-y-3">
              <h3 className="font-bold text-sm">{t('充提记录', 'Deposit & Withdraw History')}</h3>
              <div className="space-y-2 text-xs font-mono">
                {dwHistory.map((r) => (
                  <div key={r.id} className="okx-card rounded-xl p-3 flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <span className={`px-1.5 py-0.5 rounded font-bold mr-2 ${r.type === 'deposit' ? 'bg-up/20 text-up' : 'bg-down/20 text-down'}`}>
                        {r.type.toUpperCase()}
                      </span>
                      <b>{r.amt} {r.ccy}</b> ({r.chain}) · Tx: {r.txId.slice(0, 18)}...
                    </div>
                    <div className="text-[var(--text-tertiary)]">{r.state} · {new Date(r.ts).toLocaleString()}</div>
                  </div>
                ))}
              </div>
            </div>
          )}

          <div className="okx-panel rounded-2xl p-5">
            <h3 className="font-bold text-sm mb-3 flex items-center gap-1.5">
              <FileText className="w-4 h-4 text-[#bcff2f]" />
              {t('不可篡改复式账单流水', 'Double-Entry Ledger Bills')}
            </h3>
            <div className="overflow-x-auto">
              <table className="w-full text-xs font-mono tabular-nums">
                <thead>
                  <tr className="text-[var(--text-tertiary)] border-b border-[var(--border-subtle)]">
                    <th className="text-left pb-2">{t('时间', 'Time')}</th>
                    <th className="text-left pb-2">{t('类型', 'Type')}</th>
                    <th className="text-left pb-2">{t('账户 / 币种', 'Bucket / Asset')}</th>
                    <th className="text-right pb-2">{t('变动金额', 'Change')}</th>
                    <th className="text-right pb-2">{t('变动后余额', 'Balance')}</th>
                    <th className="text-left pb-2 pl-4">{t('备注', 'Notes')}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-subtle)]/40">
                  {bills.map((b) => (
                    <tr key={b.billId}>
                      <td className="py-2 text-[var(--text-tertiary)]">{new Date(b.ts).toLocaleTimeString()}</td>
                      <td className="py-2 font-bold text-[#bcff2f]">{b.type}</td>
                      <td className="py-2">{b.bucket} · {b.ccy}</td>
                      <td className={`py-2 text-right font-bold ${b.balChg >= 0 ? 'text-up' : 'text-down'}`}>
                        {b.balChg >= 0 ? '+' : ''}{b.balChg.toFixed(6)}
                      </td>
                      <td className="py-2 text-right">{b.bal.toFixed(6)}</td>
                      <td className="py-2 pl-4 font-sans text-[var(--text-secondary)]">{b.notes}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* Proof of Reserves SHA-256 Merkle Tree Verifier */}
      {tab === 'por' && por && (
        <div className="space-y-4">
          <div className="okx-panel rounded-2xl p-6 space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div>
                <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-up/15 text-up text-xs font-bold mb-2">
                  <ShieldCheck className="w-4 h-4" />
                  {t('100%+ 超额储备金证明 · SHA-256 默克尔树自主验真', '100%+ Over-Collateralized Merkle Proof of Reserves')}
                </div>
                <h2 className="text-xl font-black">{t('审计批次', 'Audit Snapshot')}: {por.auditId}</h2>
                <p className="text-xs text-[var(--text-secondary)] mt-1">
                  {t('点击右侧按钮，在您的浏览器本地使用 WebCrypto SHA-256 逐层计算哈希，独立验证您的资产已 100% 计入交易所默克尔树。', 'Independently recompute your SHA-256 Merkle inclusion proof locally in your browser.')}
                </p>
              </div>
              <button
                onClick={verifyMerkleInBrowser}
                className="px-6 py-3 rounded-xl bg-[#bcff2f] hover:brightness-95 text-black font-black text-xs flex items-center gap-2"
              >
                <CheckCircle2 className="w-4 h-4" />
                {t('立即本地执行 SHA-256 验真', 'Run Browser SHA-256 Verification')}
              </button>
            </div>

            {clientVerified !== null && (
              <div className={`p-3.5 rounded-xl border text-xs font-bold flex items-center gap-2 ${
                clientVerified ? 'bg-up/15 border-up text-up' : 'bg-down/15 border-down text-down'
              }`}>
                <CheckCircle2 className="w-4 h-4" />
                {clientVerified
                  ? t('验证成功！本地计算出的 Merkle Root 与交易所公示根哈希完全一致。', 'VERIFIED! Locally computed SHA-256 Merkle Root matches the published root.')
                  : t('验证失败', 'Verification mismatch')}
              </div>
            )}

            {/* Reserve Ratio Cards */}
            <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
              {Object.entries(por.reserveRatios).map(([ccy, ratio]) => (
                <div key={ccy} className="okx-card rounded-xl p-3.5 font-mono">
                  <div className="text-xs text-[var(--text-tertiary)] font-sans">{ccy} {t('储备率', 'Ratio')}</div>
                  <div className="text-2xl font-black text-up mt-1">{ratio.toFixed(1)}%</div>
                  <div className="text-[10px] text-[var(--text-tertiary)] mt-1">
                    {t('钱包储备', 'Holdings')}: {(por.exchangeHoldings[ccy] || 0).toLocaleString()}
                  </div>
                </div>
              ))}
            </div>

            {/* Cryptographic Proof Details */}
            <div className="okx-card rounded-xl p-4 space-y-3 text-xs font-mono">
              <div>
                <div className="text-[10px] text-[var(--text-tertiary)] font-sans">Merkle Root (SHA-256)</div>
                <div className="text-[#bcff2f] break-all font-bold">{por.merkleRoot}</div>
              </div>
              <div>
                <div className="text-[10px] text-[var(--text-tertiary)] font-sans">{t('您的账户叶子哈希 (User Leaf Hash)', 'Your User Leaf Hash')}</div>
                <div className="break-all">{por.userLeafHash}</div>
              </div>
              <div>
                <div className="text-[10px] text-[var(--text-tertiary)] font-sans mb-1">{t('默克尔验证路径 (Sibling Proof Path)', 'Merkle Sibling Path')}</div>
                <div className="space-y-1">
                  {por.merklePath.map((st, idx) => (
                    <div key={idx} className="flex items-center gap-2 bg-black/30 px-2.5 py-1.5 rounded">
                      <span className="px-1.5 py-0.5 rounded bg-[#bcff2f]/15 text-[#bcff2f] text-[10px] uppercase">{st.position}</span>
                      <span className="truncate">{st.hash}</span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Transfer Modal */}
      {modal === 'transfer' && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 text-xs">
            <div className="flex items-center justify-between">
              <h3 className="font-black text-base">{t('内部账户瞬时划转 (0 手续费)', 'Instant Internal Transfer')}</h3>
              <button onClick={() => setModal('none')}><X className="w-4 h-4" /></button>
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('币种', 'Currency')}</label>
              <select value={trfCcy} onChange={(e) => setTrfCcy(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-bold">
                {['USDT', 'USDC', 'BTC', 'ETH', 'SOL', 'OKB'].map((c) => <option key={c} value={c} className="bg-[#121212]">{c}</option>)}
              </select>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('从', 'From')}</label>
                <select value={trfFrom} onChange={(e) => setTrfFrom(e.target.value as any)} className="okx-input w-full px-3 py-2 rounded-lg">
                  <option value="funding" className="bg-[#121212]">{t('资金账户', 'Funding')}</option>
                  <option value="trading" className="bg-[#121212]">{t('交易账户', 'Trading')}</option>
                  <option value="earn" className="bg-[#121212]">{t('金融账户', 'Earn')}</option>
                </select>
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('到', 'To')}</label>
                <select value={trfTo} onChange={(e) => setTrfTo(e.target.value as any)} className="okx-input w-full px-3 py-2 rounded-lg">
                  <option value="trading" className="bg-[#121212]">{t('交易账户', 'Trading')}</option>
                  <option value="funding" className="bg-[#121212]">{t('资金账户', 'Funding')}</option>
                  <option value="earn" className="bg-[#121212]">{t('金融账户', 'Earn')}</option>
                </select>
              </div>
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('划转数量', 'Amount')}</label>
              <input value={trfAmt} onChange={(e) => setTrfAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
            </div>
            <button onClick={submitTransfer} className="w-full py-3 rounded-full okx-btn-primary text-sm">
              {t('确认划转', 'Confirm Transfer')}
            </button>
          </div>
        </div>
      )}

      {/* Multi-Chain Deposit Modal */}
      {modal === 'deposit' && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 text-xs">
            <div className="flex items-center justify-between">
              <h3 className="font-black text-base">{t('多链充币 (支持模拟链上确认)', 'Multi-Chain Deposit')}</h3>
              <button onClick={() => setModal('none')}><X className="w-4 h-4" /></button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('充币币种', 'Asset')}</label>
                <select value={dwCcy} onChange={(e) => setDwCcy(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-bold">
                  {Object.keys(chains).map((c) => <option key={c} value={c} className="bg-[#121212]">{c}</option>)}
                </select>
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('充值网络', 'Network')}</label>
                <select value={dwChain} onChange={(e) => setDwChain(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg">
                  {(chains[dwCcy] || []).map((n) => <option key={n.chain} value={n.chain} className="bg-[#121212]">{n.displayName}</option>)}
                </select>
              </div>
            </div>
            <div className="okx-card rounded-xl p-3.5 flex items-center gap-3.5">
              <QRCodeSVG value={depAddr || `${dwCcy}:${dwChain}`} size={92} />
              <div className="min-w-0 flex-1 space-y-1.5">
                <div className="text-[10px] text-[var(--text-tertiary)]">{t('您的专属多链充值地址', 'Deposit Address')} ({dwChain})</div>
                <div className="font-mono text-[11px] break-all text-[var(--text-primary)] font-semibold">{depAddr || 'Generating...'}</div>
                <button
                  onClick={() => {
                    navigator.clipboard?.writeText(depAddr)
                    notify(t('地址已复制', 'Address copied'), 'info')
                  }}
                  className="px-2.5 py-1 rounded-md bg-white/10 hover:bg-white/20 inline-flex items-center gap-1 text-[11px]"
                >
                  <Copy className="w-3 h-3" /> {t('复制地址', 'Copy')}
                </button>
              </div>
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('模拟链上入账金额', 'Simulate On-Chain Deposit Amount')}</label>
              <input value={dwAmt} onChange={(e) => setDwAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
            </div>
            <button onClick={submitDeposit} className="w-full py-3 rounded-full okx-btn-primary text-sm">
              {t('触发链上确认并入账资金账户', 'Credit On-Chain Deposit')}
            </button>
          </div>
        </div>
      )}

      {/* Multi-Chain Withdraw Modal */}
      {modal === 'withdraw' && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 text-xs">
            <div className="flex items-center justify-between">
              <h3 className="font-black text-base">{t('链上提币 (从资金账户转出)', 'On-Chain Withdrawal')}</h3>
              <button onClick={() => setModal('none')}><X className="w-4 h-4" /></button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('提币币种', 'Asset')}</label>
                <select value={dwCcy} onChange={(e) => setDwCcy(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-bold">
                  {Object.keys(chains).map((c) => <option key={c} value={c} className="bg-[#121212]">{c}</option>)}
                </select>
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('提币网络', 'Network')}</label>
                <select value={dwChain} onChange={(e) => setDwChain(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg">
                  {(chains[dwCcy] || []).map((n) => (
                    <option key={n.chain} value={n.chain} className="bg-[#121212]">
                      {n.chain} (Fee {n.fee} {dwCcy})
                    </option>
                  ))}
                </select>
              </div>
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('目标链上地址', 'Destination Address')}</label>
              <input
                value={dwAddr}
                onChange={(e) => setDwAddr(e.target.value)}
                placeholder="0x... / T... / bc1q..."
                className="okx-input w-full px-3 py-2 rounded-lg font-mono"
              />
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('提币数量', 'Amount')}</label>
              <input value={dwAmt} onChange={(e) => setDwAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
            </div>
            <button onClick={submitWithdraw} className="w-full py-3 rounded-xl bg-down text-white font-black text-sm">
              {t('确认安全提币', 'Confirm Withdrawal')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}

const AllocationDonutSVG: React.FC<{
  slices: { ccy: string; pct: number; color: string }[]
  totalLabel: string
}> = ({ slices, totalLabel }) => {
  const R = 62
  const C = 2 * Math.PI * R
  let offset = 0
  return (
    <svg width="176" height="176" viewBox="0 0 176 176">
      <circle cx="88" cy="88" r={R} fill="none" stroke="#1f1f1f" strokeWidth="18" />
      {slices.map((s) => {
        const dash = (s.pct / 100) * C
        const seg = (
          <circle
            key={s.ccy}
            cx="88"
            cy="88"
            r={R}
            fill="none"
            stroke={s.color}
            strokeWidth="18"
            strokeDasharray={`${Math.max(0, dash - 2)} ${C}`}
            strokeDashoffset={-offset}
            transform="rotate(-90 88 88)"
          />
        )
        offset += dash
        return seg
      })}
      <text x="88" y="83" textAnchor="middle" fill="#888" fontSize="10">
        Total Equity
      </text>
      <text x="88" y="101" textAnchor="middle" fill="#ffffff" fontSize="13" fontWeight="800" fontFamily="monospace">
        {totalLabel}
      </text>
    </svg>
  )
}
