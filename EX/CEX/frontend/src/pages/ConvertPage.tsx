import React, { useCallback, useEffect, useState } from 'react'
import { ArrowDownUp, CheckCircle2, Clock, Sparkles } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost } from '../services/api'
import { ConvertQuote, ConvertRecord } from '../types/exchange'
import { CoinIcon } from '../components/CoinIcon'

const COINS = ['USDT', 'BTC', 'ETH', 'SOL', 'OKB', 'BNB', 'XRP', 'DOGE', 'TON', 'SUI', 'USDC']

export const ConvertPage: React.FC = () => {
  const { overview, refreshAccount, notify, t } = useExchange()
  const [fromCcy, setFromCcy] = useState('USDT')
  const [toCcy, setToCcy] = useState('BTC')
  const [fromAmt, setFromAmt] = useState('1000')
  const [quote, setQuote] = useState<ConvertQuote | null>(null)
  const [countdown, setCountdown] = useState(0)
  const [history, setHistory] = useState<ConvertRecord[]>([])
  const [loading, setLoading] = useState(false)

  const loadHistory = useCallback(() => {
    apiGet<ConvertRecord[]>('/api/v5/convert/history').then(setHistory).catch(() => {})
  }, [])

  useEffect(() => {
    loadHistory()
  }, [loadHistory])

  useEffect(() => {
    if (!quote) return
    const iv = window.setInterval(() => {
      const rem = Math.max(0, Math.ceil((quote.expiresAt - Date.now()) / 1000))
      setCountdown(rem)
    }, 250)
    return () => window.clearInterval(iv)
  }, [quote])

  const getBal = (ccy: string) => {
    return (overview?.balances || [])
      .filter((b) => b.ccy === ccy && (b.bucket === 'trading' || b.bucket === 'funding'))
      .reduce((acc, b) => acc + b.availBal, 0)
  }

  const fetchQuote = async () => {
    const amt = parseFloat(fromAmt)
    if (!amt || amt <= 0) return
    setLoading(true)
    try {
      const q = await apiPost<ConvertQuote>('/api/v5/convert/quote', { fromCcy, toCcy, fromAmt: amt })
      setQuote(q)
      setCountdown(10)
    } catch (e: any) {
      notify(e.message, 'error')
    } finally {
      setLoading(false)
    }
  }

  const executeSwap = async () => {
    if (!quote) return
    setLoading(true)
    try {
      const rec = await apiPost<ConvertRecord>('/api/v5/convert/execute', { quoteId: quote.quoteId })
      notify(t(`闪兑成功！已获得 ${rec.toAmt} ${rec.toCcy}`, `Converted to ${rec.toAmt} ${rec.toCcy}`))
      setQuote(null)
      await refreshAccount()
      loadHistory()
    } catch (e: any) {
      notify(e.message, 'error')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="max-w-3xl mx-auto px-4 py-8 pb-20 space-y-6">
      <div className="text-center space-y-2">
        <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-[#bcff2f]/15 text-[#bcff2f] text-xs font-bold">
          <Sparkles className="w-3.5 h-3.5" />
          {t('0 手续费 · 0 滑点 · 机构级 RFQ 大额锁价闪兑', '0 Fee · 0 Slippage · Institutional RFQ Convert')}
        </div>
        <h1 className="text-3xl font-black">{t('OKX 零费率闪兑', 'Zero-Fee Instant Convert')}</h1>
      </div>

      <div className="okx-panel rounded-2xl p-6 space-y-4">
        {/* From Card */}
        <div className="okx-card rounded-xl p-4 space-y-2">
          <div className="flex justify-between text-xs text-[var(--text-tertiary)]">
            <span>{t('消耗', 'From')}</span>
            <span>
              {t('可用', 'Avail')}: <b className="font-mono text-[var(--text-primary)]">{getBal(fromCcy).toFixed(4)} {fromCcy}</b>
            </span>
          </div>
          <div className="flex items-center gap-3">
            <CoinIcon ccy={fromCcy} size={30} />
            <select
              value={fromCcy}
              onChange={(e) => {
                setFromCcy(e.target.value)
                setQuote(null)
              }}
              className="bg-[var(--bg-lv3)] px-3 py-2 rounded-lg font-bold text-sm outline-none"
            >
              {COINS.map((c) => (
                <option key={c} value={c} className="bg-[#121212]">{c}</option>
              ))}
            </select>
            <input
              value={fromAmt}
              onChange={(e) => {
                setFromAmt(e.target.value)
                setQuote(null)
              }}
              className="flex-1 bg-transparent text-right text-2xl font-black font-mono outline-none"
              placeholder="0.00"
            />
          </div>
        </div>

        {/* Flip Button */}
        <div className="flex justify-center -my-2 relative z-10">
          <button
            onClick={() => {
              setFromCcy(toCcy)
              setToCcy(fromCcy)
              setQuote(null)
            }}
            className="p-2.5 rounded-full bg-[var(--bg-lv3)] border border-[var(--border-strong)] hover:border-[#bcff2f] hover:text-[#bcff2f] transition"
          >
            <ArrowDownUp className="w-4 h-4" />
          </button>
        </div>

        {/* To Card */}
        <div className="okx-card rounded-xl p-4 space-y-2">
          <div className="flex justify-between text-xs text-[var(--text-tertiary)]">
            <span>{t('获得 (预估)', 'To (Estimated)')}</span>
            <span>{t('当前持有', 'Balance')}: <b className="font-mono text-[var(--text-primary)]">{getBal(toCcy).toFixed(4)} {toCcy}</b></span>
          </div>
          <div className="flex items-center gap-3">
            <CoinIcon ccy={toCcy} size={30} />
            <select
              value={toCcy}
              onChange={(e) => {
                setToCcy(e.target.value)
                setQuote(null)
              }}
              className="bg-[var(--bg-lv3)] px-3 py-2 rounded-lg font-bold text-sm outline-none"
            >
              {COINS.map((c) => (
                <option key={c} value={c} className="bg-[#121212]">{c}</option>
              ))}
            </select>
            <div className="flex-1 text-right text-2xl font-black font-mono text-[#bcff2f] tabular-nums">
              {quote ? quote.toAmt : '--'}
            </div>
          </div>
        </div>

        {/* Quote Breakdown */}
        {quote && (
          <div className="okx-card rounded-xl p-3.5 text-xs space-y-1.5 border border-[#bcff2f]/40">
            <div className="flex justify-between">
              <span className="text-[var(--text-tertiary)]">{t('实时锁价汇率', 'Locked Rate')}</span>
              <span className="font-mono font-bold">1 {quote.fromCcy} = {quote.rate} {quote.toCcy}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-tertiary)]">{t('手续费', 'Fee')}</span>
              <span className="text-up font-bold">0 {quote.toCcy} (0%)</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[var(--text-tertiary)]">{t('报价有效期', 'Quote Lock')}</span>
              <span className="font-mono text-amber-400 flex items-center gap-1">
                <Clock className="w-3.5 h-3.5" /> {countdown}s
              </span>
            </div>
          </div>
        )}

        {!quote || countdown <= 0 ? (
          <button
            disabled={loading}
            onClick={fetchQuote}
            className="w-full py-3.5 rounded-full okx-btn-primary text-sm transition"
          >
            {loading ? t('正在获取机构报价...', 'Fetching RFQ Quote...') : t('预览 0 手续费闪兑报价', 'Preview 0-Fee Quote')}
          </button>
        ) : (
          <button
            disabled={loading}
            onClick={executeSwap}
            className="w-full py-3.5 rounded-xl bg-up hover:brightness-110 text-white font-black text-sm transition flex items-center justify-center gap-2"
          >
            <CheckCircle2 className="w-4 h-4" />
            {t(`立即确认闪兑 (${countdown}s)`, `Confirm Instant Convert (${countdown}s)`)}
          </button>
        )}
      </div>

      {/* History */}
      <div className="okx-panel rounded-2xl p-5">
        <h3 className="font-bold text-sm mb-3">{t('闪兑记录', 'Convert History')}</h3>
        {history.length === 0 ? (
          <div className="text-xs text-[var(--text-tertiary)] text-center py-6">{t('暂无闪兑记录', 'No convert history yet')}</div>
        ) : (
          <div className="space-y-2 text-xs font-mono">
            {history.map((h) => (
              <div key={h.id} className="okx-card rounded-lg p-3 flex items-center justify-between">
                <div>
                  <span className="font-bold">{h.fromAmt} {h.fromCcy}</span>
                  <span className="mx-2 text-[#bcff2f]">→</span>
                  <span className="font-bold text-up">{h.toAmt} {h.toCcy}</span>
                </div>
                <div className="text-[var(--text-tertiary)]">{new Date(h.ts).toLocaleString()}</div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
