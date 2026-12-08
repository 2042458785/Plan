import React, { useCallback, useEffect, useState } from 'react'
import { BadgeCheck, CreditCard, MessageSquare, Send, ShieldCheck, X } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost } from '../services/api'
import { P2PAd, P2POrder } from '../types/exchange'

export const P2PPage: React.FC = () => {
  const { refreshAccount, notify, t } = useExchange()
  const [side, setSide] = useState<'buy' | 'sell'>('buy')
  const [fiat, setFiat] = useState<'CNY' | 'USD'>('CNY')
  const [ads, setAds] = useState<P2PAd[]>([])
  const [orders, setOrders] = useState<P2POrder[]>([])
  const [selectedAd, setSelectedAd] = useState<P2PAd | null>(null)
  const [fiatAmt, setFiatAmt] = useState('1000')
  const [payMethod, setPayMethod] = useState('')
  const [activeOrder, setActiveOrder] = useState<P2POrder | null>(null)
  const [chatText, setChatText] = useState('')
  const [publishOpen, setPublishOpen] = useState(false)
  const [pubPrice, setPubPrice] = useState('7.24')
  const [pubAvail, setPubAvail] = useState('10000')
  const [pubTerms, setPubTerms] = useState('实名转账，核实秒放币，蓝盾保障。')

  const publishAd = async () => {
    try {
      await apiPost('/api/v5/p2p/ad', {
        side,
        cryptoCcy: 'USDT',
        fiatCcy: fiat,
        price: parseFloat(pubPrice) || 7.24,
        available: parseFloat(pubAvail) || 5000,
        minLimit: 100,
        maxLimit: 50000,
        paymentMethods: fiat === 'CNY' ? ['支付宝', '微信支付', '银行卡'] : ['Wise', 'Bank Transfer'],
        terms: pubTerms,
      })
      notify(t('您的 C2C 商家广告已发布上线！', 'Your P2P ad is now live!'))
      setPublishOpen(false)
      await loadData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const loadData = useCallback(async () => {
    try {
      const [adList, ordList] = await Promise.all([
        apiGet<P2PAd[]>(`/api/v5/p2p/ads?side=${side}&fiat=${fiat}`),
        apiGet<P2POrder[]>('/api/v5/p2p/orders'),
      ])
      setAds(adList)
      setOrders(ordList)
      if (activeOrder) {
        const fresh = ordList.find((x) => x.orderId === activeOrder.orderId)
        if (fresh) setActiveOrder(fresh)
      }
    } catch {}
  }, [side, fiat, activeOrder?.orderId])

  useEffect(() => {
    loadData()
  }, [loadData])

  const createOrder = async () => {
    if (!selectedAd) return
    try {
      const ord = await apiPost<P2POrder>('/api/v5/p2p/order', {
        adId: selectedAd.adId,
        fiatAmt: parseFloat(fiatAmt) || selectedAd.minLimit,
        paymentMethod: payMethod || selectedAd.paymentMethods[0],
      })
      notify(t('C2C 担保订单已创建，数字资产已由平台托管锁定', 'P2P Escrow order created'))
      setSelectedAd(null)
      setActiveOrder(ord)
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const runAction = async (orderId: string, action: 'mark_paid' | 'release' | 'cancel' | 'appeal') => {
    try {
      const ord = await apiPost<P2POrder>('/api/v5/p2p/order/action', { orderId, action })
      setActiveOrder(ord)
      notify(
        action === 'release'
          ? t('交易已完成！数字资产已划入您的资金账户', 'Crypto released to your Funding account!')
          : t('订单状态已更新', 'Order state updated')
      )
      await Promise.all([loadData(), refreshAccount()])
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const sendChat = async () => {
    if (!activeOrder || !chatText.trim()) return
    try {
      const ord = await apiPost<P2POrder>('/api/v5/p2p/order/chat', {
        orderId: activeOrder.orderId,
        content: chatText.trim(),
      })
      setActiveOrder(ord)
      setChatText('')
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-black flex items-center gap-2">
            <CreditCard className="w-6 h-6 text-[#bcff2f]" />
            {t('C2C 蓝盾买币 / P2P 担保交易', 'OKX P2P & Buy Crypto')}
          </h1>
          <p className="text-xs text-[var(--text-secondary)] mt-1">
            {t('0 手续费 · 平台全程数字资产托管 · 严选高成单蓝盾认证商家 · 实时订单聊天', 'Zero-fee verified merchants with full escrow lifecycle & live order chat')}
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="flex rounded-full bg-[var(--bg-lv2)] p-1 text-xs">
            <button
              onClick={() => setSide('buy')}
              className={`px-4 py-1.5 rounded-full font-bold transition ${side === 'buy' ? 'bg-up text-white' : 'text-[var(--text-secondary)]'}`}
            >
              {t('我要买币', 'Buy')}
            </button>
            <button
              onClick={() => setSide('sell')}
              className={`px-4 py-1.5 rounded-full font-bold transition ${side === 'sell' ? 'bg-down text-white' : 'text-[var(--text-secondary)]'}`}
            >
              {t('我要卖币', 'Sell')}
            </button>
          </div>

          <select
            value={fiat}
            onChange={(e) => setFiat(e.target.value as 'CNY' | 'USD')}
            className="okx-input px-3 py-1.5 rounded-full text-xs font-bold"
          >
            <option value="CNY" className="bg-[#121212]">CNY ¥</option>
            <option value="USD" className="bg-[#121212]">USD $</option>
          </select>

          <button
            onClick={() => setPublishOpen(true)}
            className="px-4 py-1.5 rounded-full okx-btn-primary text-xs"
          >
            + {t('发布广告', 'Post Ad')}
          </button>
        </div>
      </div>

      {/* Merchant Ads List */}
      <div className="okx-panel rounded-2xl overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-xs text-[var(--text-tertiary)] bg-[var(--bg-lv0)] border-b border-[var(--border-subtle)]">
                <th className="text-left py-3 px-4">{t('认证商家', 'Merchant')}</th>
                <th className="text-left py-3 px-3">{t('单价', 'Price')}</th>
                <th className="text-left py-3 px-3">{t('可用数量 / 限额', 'Available / Limits')}</th>
                <th className="text-left py-3 px-3">{t('支付方式', 'Payment Methods')}</th>
                <th className="text-right py-3 px-4">{t('交易 (0 手续费)', 'Action')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]/50">
              {ads.map((ad) => (
                <tr key={ad.adId} className="hover:bg-white/5">
                  <td className="py-4 px-4">
                    <div className="font-bold flex items-center gap-1.5">
                      <span>{ad.merchantName}</span>
                      {ad.verified && <BadgeCheck className="w-4 h-4 text-sky-400" />}
                    </div>
                    <div className="text-[11px] text-[var(--text-tertiary)] mt-0.5">
                      {ad.orders30d} {t('单', 'orders')} · {ad.completionRate}% {t('成单率', 'completion')} · ~{ad.avgReleaseMin}m {t('放行', 'release')}
                    </div>
                  </td>
                  <td className="py-4 px-3 font-mono font-black text-lg tabular-nums">
                    {ad.fiatCcy === 'CNY' ? '¥' : '$'}{ad.price.toFixed(ad.price > 100 ? 0 : 2)}
                    <span className="text-xs font-normal text-[var(--text-tertiary)] ml-1">/ {ad.cryptoCcy}</span>
                  </td>
                  <td className="py-4 px-3 text-xs font-mono tabular-nums">
                    <div>{ad.available.toLocaleString()} {ad.cryptoCcy}</div>
                    <div className="text-[var(--text-tertiary)]">{ad.minLimit.toLocaleString()} - {ad.maxLimit.toLocaleString()} {ad.fiatCcy}</div>
                  </td>
                  <td className="py-4 px-3">
                    <div className="flex flex-wrap gap-1.5">
                      {ad.paymentMethods.map((pm) => (
                        <span key={pm} className="text-[11px] px-2 py-0.5 rounded bg-[var(--bg-lv3)] text-[var(--text-secondary)]">
                          {pm}
                        </span>
                      ))}
                    </div>
                  </td>
                  <td className="py-4 px-4 text-right">
                    <button
                      onClick={() => {
                        setSelectedAd(ad)
                        setFiatAmt(String(Math.max(ad.minLimit, 1000)))
                        setPayMethod(ad.paymentMethods[0] || '')
                      }}
                      className={`px-5 py-2 rounded-full text-xs font-black text-white transition ${
                        side === 'buy' ? 'bg-up hover:brightness-110' : 'bg-down hover:brightness-110'
                      }`}
                    >
                      {side === 'buy' ? `${t('购买', 'Buy')} ${ad.cryptoCcy}` : `${t('出售', 'Sell')} ${ad.cryptoCcy}`}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* My P2P Escrow Orders */}
      <div className="okx-panel rounded-2xl p-5 space-y-3">
        <h3 className="font-bold text-sm flex items-center gap-1.5">
          <ShieldCheck className="w-4 h-4 text-[#bcff2f]" />
          {t('我的 C2C 担保订单', 'My P2P Escrow Orders')} ({orders.length})
        </h3>
        {orders.length === 0 ? (
          <div className="text-xs text-[var(--text-tertiary)] py-6 text-center">{t('暂无 C2C 订单，点击上方商家即可下单体验完整担保托管与实时聊天', 'No P2P orders yet.')}</div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            {orders.map((o) => (
              <div
                key={o.orderId}
                onClick={() => setActiveOrder(o)}
                className="okx-card rounded-xl p-4 cursor-pointer hover:border-[#bcff2f]/60 transition flex items-center justify-between"
              >
                <div>
                  <div className="font-bold text-sm flex items-center gap-2">
                    <span className={o.side === 'buy' ? 'text-up' : 'text-down'}>{o.side === 'buy' ? t('买入', 'BUY') : t('卖出', 'SELL')} {o.cryptoCcy}</span>
                    <span>· {o.merchantName}</span>
                  </div>
                  <div className="text-xs text-[var(--text-tertiary)] mt-1 font-mono">
                    {o.fiatAmt} {o.fiatCcy} → {o.cryptoAmt} {o.cryptoCcy} ({o.paymentMethod})
                  </div>
                </div>
                <div className="text-right">
                  <span className={`px-2 py-0.5 rounded text-[11px] font-bold ${
                    o.state === 'completed' ? 'bg-up/20 text-up' : o.state === 'canceled' ? 'bg-white/10 text-[var(--text-tertiary)]' : 'bg-amber-500/20 text-amber-400'
                  }`}>
                    {o.state.toUpperCase()}
                  </span>
                  <div className="text-[10px] text-[#bcff2f] mt-1">{t('点击进入订单详情与聊天 →', 'Open Escrow Chat →')}</div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Order Creation Modal */}
      {selectedAd && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-black text-base">{selectedAd.merchantName} · {side === 'buy' ? t('购买', 'Buy') : t('出售', 'Sell')} {selectedAd.cryptoCcy}</h3>
              <button onClick={() => setSelectedAd(null)}><X className="w-4 h-4" /></button>
            </div>
            <p className="text-xs text-[var(--text-secondary)] bg-[var(--bg-lv2)] p-3 rounded-xl">{selectedAd.terms}</p>
            <div className="space-y-3 text-xs">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('法币金额', 'Fiat Amount')} ({selectedAd.fiatCcy})</label>
                <input value={fiatAmt} onChange={(e) => setFiatAmt(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono text-sm" />
                <div className="text-[11px] text-[var(--text-tertiary)] mt-1 font-mono">
                  {t('预计获得', 'Receive')}: <b className="text-[#bcff2f]">{((parseFloat(fiatAmt) || 0) / selectedAd.price).toFixed(4)} {selectedAd.cryptoCcy}</b>
                </div>
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('选择支付方式', 'Payment Method')}</label>
                <select value={payMethod} onChange={(e) => setPayMethod(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg">
                  {selectedAd.paymentMethods.map((pm) => <option key={pm} value={pm} className="bg-[#121212]">{pm}</option>)}
                </select>
              </div>
            </div>
            <button onClick={createOrder} className="w-full py-3 rounded-xl bg-[#bcff2f] text-black font-black text-sm">
              {t('0 手续费下单 (托管锁定资产)', 'Place Escrow Order (0 Fee)')}
            </button>
          </div>
        </div>
      )}

      {/* Active Escrow Order + Live Chat Drawer */}
      {activeOrder && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="okx-panel rounded-2xl p-5 w-full max-w-2xl grid grid-cols-1 md:grid-cols-2 gap-4">
            <div className="space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="font-black text-base">{t('C2C 担保订单', 'Escrow Order')} #{activeOrder.orderId}</h3>
                  <div className="text-xs text-amber-400 font-bold mt-0.5">{t('状态', 'Status')}: {activeOrder.state.toUpperCase()}</div>
                </div>
                <button className="md:hidden" onClick={() => setActiveOrder(null)}><X className="w-4 h-4" /></button>
              </div>

              <div className="okx-card rounded-xl p-3.5 text-xs space-y-2 font-mono">
                <div className="flex justify-between"><span className="text-[var(--text-tertiary)]">{t('商家', 'Merchant')}</span><b>{activeOrder.merchantName}</b></div>
                <div className="flex justify-between"><span className="text-[var(--text-tertiary)]">{t('法币总额', 'Fiat')}</span><b>{activeOrder.fiatAmt} {activeOrder.fiatCcy}</b></div>
                <div className="flex justify-between"><span className="text-[var(--text-tertiary)]">{t('托管数量', 'Crypto')}</span><b className="text-[#bcff2f]">{activeOrder.cryptoAmt} {activeOrder.cryptoCcy}</b></div>
                <div className="flex justify-between"><span className="text-[var(--text-tertiary)]">{t('支付方式', 'Method')}</span><b>{activeOrder.paymentMethod}</b></div>
              </div>

              {activeOrder.state !== 'completed' && activeOrder.state !== 'canceled' && (
                <div className="space-y-2">
                  {activeOrder.state === 'unpaid' && (
                    <button
                      onClick={() => runAction(activeOrder.orderId, 'mark_paid')}
                      className="w-full py-2.5 rounded-xl bg-[#bcff2f] text-black font-black text-xs"
                    >
                      {t('1. 我已完成转账付款', '1. Mark as Paid')}
                    </button>
                  )}
                  <button
                    onClick={() => runAction(activeOrder.orderId, 'release')}
                    className="w-full py-2.5 rounded-xl bg-up text-white font-black text-xs"
                  >
                    {t('2. 核实收款并放币入账', '2. Confirm & Release Crypto')}
                  </button>
                  <div className="grid grid-cols-2 gap-2">
                    <button onClick={() => runAction(activeOrder.orderId, 'cancel')} className="py-2 rounded-xl bg-[var(--bg-lv3)] text-xs font-semibold">
                      {t('取消订单', 'Cancel')}
                    </button>
                    <button onClick={() => runAction(activeOrder.orderId, 'appeal')} className="py-2 rounded-xl bg-down/20 text-down text-xs font-semibold">
                      {t('申请客服申诉', 'Appeal')}
                    </button>
                  </div>
                </div>
              )}
            </div>

            {/* Live Order Chat */}
            <div className="flex flex-col okx-card rounded-xl p-3 h-[340px]">
              <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-2 mb-2 text-xs font-bold">
                <span className="flex items-center gap-1.5"><MessageSquare className="w-3.5 h-3.5 text-[#bcff2f]" /> {t('商家实时对话', 'Escrow Chat')}</span>
                <button onClick={() => setActiveOrder(null)}><X className="w-4 h-4" /></button>
              </div>
              <div className="flex-1 overflow-y-auto space-y-2 text-xs pr-1">
                {activeOrder.messages.map((m) => (
                  <div
                    key={m.id}
                    className={`p-2 rounded-lg max-w-[90%] ${
                      m.sender === 'user'
                        ? 'ml-auto bg-[#bcff2f] text-black font-medium'
                        : m.sender === 'system'
                        ? 'mx-auto text-center text-[11px] bg-white/5 text-[var(--text-tertiary)]'
                        : 'bg-[var(--bg-lv3)] text-white'
                    }`}
                  >
                    {m.content}
                  </div>
                ))}
              </div>
              <div className="flex gap-1.5 pt-2 mt-2 border-t border-[var(--border-subtle)]">
                <input
                  value={chatText}
                  onChange={(e) => setChatText(e.target.value)}
                  onKeyDown={(e) => e.key === 'Enter' && sendChat()}
                  placeholder={t('输入消息发给商家...', 'Message merchant...')}
                  className="okx-input flex-1 px-2.5 py-1.5 rounded-lg text-xs"
                />
                <button onClick={sendChat} className="px-3 rounded-lg bg-[#bcff2f] text-black">
                  <Send className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
      {/* Publish P2P Merchant Ad Modal */}
      {publishOpen && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4" onClick={() => setPublishOpen(false)}>
          <div className="okx-panel rounded-2xl p-6 w-full max-w-md space-y-4 border border-[var(--border-strong)] text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-base">{t('发布 C2C 商家广告', 'Publish P2P Merchant Ad')} ({fiat})</h3>
              <button onClick={() => setPublishOpen(false)}><X className="w-4 h-4" /></button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('单价', 'Price')} ({fiat})</label>
                <input value={pubPrice} onChange={(e) => setPubPrice(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
              <div>
                <label className="text-[var(--text-tertiary)] block mb-1">{t('挂单数量 (USDT)', 'Quantity (USDT)')}</label>
                <input value={pubAvail} onChange={(e) => setPubAvail(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
              </div>
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('交易条款', 'Terms')}</label>
              <input value={pubTerms} onChange={(e) => setPubTerms(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg" />
            </div>
            <button onClick={publishAd} className="w-full py-3 rounded-full okx-btn-primary text-sm">
              {t('立即上线挂单', 'Publish Live Ad')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
