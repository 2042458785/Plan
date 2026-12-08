import React, { useCallback, useEffect, useState } from 'react'
import { Award, CheckCircle2, Copy, Key, Lock, Shield, Trash2, UserCheck, Users } from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiDelete, apiGet, apiPost, fmtUSD, setAuthToken } from '../services/api'
import { APIKeyItem, SubAccountItem, VIPTier } from '../types/exchange'
import { QRCodeSVG } from '../components/QRCodeSVG'

export const AccountPage: React.FC = () => {
  const { user, refreshAccount, notify, t } = useExchange()
  const [tab, setTab] = useState<'security' | 'unified' | 'apikeys' | 'vip' | 'sub' | 'auth'>('security')

  const [apiKeys, setApiKeys] = useState<APIKeyItem[]>([])
  const [newKeyResult, setNewKeyResult] = useState<APIKeyItem | null>(null)
  const [keyLabel, setKeyLabel] = useState('QuantTradingBot')
  const [keyPass, setKeyPass] = useState('okx2026')
  const [vipTiers, setVipTiers] = useState<VIPTier[]>([])
  const [subs, setSubs] = useState<SubAccountItem[]>([])
  const [subLabel, setSubLabel] = useState('')

  // Security inputs
  const [totpCode, setTotpCode] = useState('123456')
  const [antiPhish, setAntiPhish] = useState(user?.antiPhishingCode || 'OKX-SAFE-2026')

  // Auth form
  const [authMode, setAuthMode] = useState<'login' | 'register'>('register')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [nickname, setNickname] = useState('')

  const loadAccountData = useCallback(async () => {
    try {
      const [keys, vips, subList] = await Promise.all([
        apiGet<APIKeyItem[]>('/api/v5/user/apikeys'),
        apiGet<VIPTier[]>('/api/v5/public/vip-tiers'),
        apiGet<SubAccountItem[]>('/api/v5/user/subaccounts'),
      ])
      setApiKeys(keys)
      setVipTiers(vips)
      setSubs(subList)
    } catch {}
  }, [])

  useEffect(() => {
    loadAccountData()
  }, [loadAccountData])

  const switchAcctMode = async (acctLv: string) => {
    try {
      await apiPost('/api/v5/user/account-mode', { acctLv })
      notify(t(`已切换统一账户模式为: ${acctLv}`, `Unified Account Mode updated to ${acctLv}`))
      await refreshAccount()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const upgradeKYC = async (kycLv: number) => {
    try {
      await apiPost('/api/v5/user/kyc', { kycLv })
      notify(t(`KYC Lv.${kycLv} 身份认证已通过！`, `KYC Lv.${kycLv} verified!`))
      await refreshAccount()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const enableTOTP = async () => {
    try {
      await apiPost('/api/v5/user/totp-enable', { code: totpCode })
      notify(t('Google Authenticator 2FA 已成功启用！', 'TOTP 2FA Enabled!'))
      await refreshAccount()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const saveAntiPhish = async () => {
    try {
      await apiPost('/api/v5/user/anti-phishing', { code: antiPhish })
      notify(t('防钓鱼码已更新', 'Anti-phishing code saved'))
      await refreshAccount()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const createAPIKey = async () => {
    try {
      const k = await apiPost<APIKeyItem>('/api/v5/user/apikeys', {
        label: keyLabel,
        passphrase: keyPass,
        permissions: ['read', 'trade'],
      })
      setNewKeyResult(k)
      notify(t('OKX v5 HMAC-SHA256 API Key 创建成功！请妥善保存 Secret', 'API Key created!'))
      await loadAccountData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const deleteAPIKey = async (keyId: string) => {
    try {
      await apiDelete(`/api/v5/user/apikeys?keyId=${keyId}`)
      notify(t('API Key 已吊销', 'API Key revoked'), 'info')
      await loadAccountData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const createSub = async () => {
    if (!subLabel.trim()) return
    try {
      await apiPost('/api/v5/user/subaccounts', { label: subLabel.trim(), type: 'standard' })
      setSubLabel('')
      notify(t('子账户已创建', 'Sub-account created'))
      await loadAccountData()
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const submitAuth = async () => {
    try {
      const path = authMode === 'register' ? '/api/v5/auth/register' : '/api/v5/auth/login'
      const res = await apiPost<{ user: any; token: string }>(path, { email, password, nickname })
      setAuthToken(res.token)
      notify(t(`欢迎回来，${res.user.nickname}！JWT 会话已建立`, `Signed in as ${res.user.nickname}`))
      await Promise.all([refreshAccount(), loadAccountData()])
      setTab('security')
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  return (
    <div className="max-w-[1440px] mx-auto px-4 py-6 pb-20 space-y-6">
      {/* User Identity Banner */}
      <div className="okx-panel rounded-2xl p-6 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-4">
          <div className="w-14 h-14 rounded-2xl bg-[#bcff2f] text-black font-black text-2xl flex items-center justify-center">
            {user?.nickname?.slice(0, 1).toUpperCase() || 'A'}
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-xl font-black">{user?.nickname || 'AlphaTrader'}</h1>
              <span className="px-2 py-0.5 rounded bg-[#bcff2f]/20 text-[#bcff2f] text-xs font-bold">VIP{user?.vipLv ?? 0}</span>
              <span className="px-2 py-0.5 rounded bg-up/20 text-up text-xs font-bold">KYC Lv.{user?.kycLv ?? 1}</span>
            </div>
            <div className="text-xs text-[var(--text-tertiary)] font-mono mt-1">
              UID: {user?.uid} · {user?.email} · {t('邀请码', 'Referral')}: <b className="text-[#bcff2f]">{user?.referralCode}</b> ({t('累计返佣', 'Rebate')}: {fmtUSD(user?.referralEarnings)})
            </div>
          </div>
        </div>

        <div className="flex flex-wrap gap-1.5 text-xs">
          {(
            [
              { id: 'security', label: t('安全中心 & KYC', 'Security & KYC') },
              { id: 'unified', label: t('统一账户模式', 'Unified Account') },
              { id: 'apikeys', label: t('v5 API Key', 'API Keys') },
              { id: 'vip', label: t('VIP 费率表', 'VIP Fees') },
              { id: 'sub', label: t('子账户管理', 'Sub-Accounts') },
              { id: 'auth', label: t('切换 / 注册账号', 'Sign In / Up') },
            ] as const
          ).map((tb) => (
            <button
              key={tb.id}
              onClick={() => setTab(tb.id)}
              className={`px-3.5 py-1.5 rounded-full font-bold transition ${
                tab === tb.id ? 'bg-white text-black' : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] hover:text-white'
              }`}
            >
              {tb.label}
            </button>
          ))}
        </div>
      </div>

      {/* Security & KYC */}
      {tab === 'security' && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div className="lg:col-span-6 okx-panel rounded-2xl p-6 space-y-5">
            <h3 className="font-bold text-base flex items-center gap-2">
              <Shield className="w-5 h-5 text-[#bcff2f]" />
              {t('双重安全防护 (RFC 6238 TOTP 2FA & 防钓鱼)', '2FA & Anti-Phishing')}
            </h3>

            <div className="okx-card rounded-xl p-4 space-y-3 text-xs">
              <div className="flex items-center justify-between">
                <span className="font-bold flex items-center gap-1.5"><Lock className="w-4 h-4 text-[#bcff2f]" /> Google Authenticator (TOTP)</span>
                <span className={`px-2 py-0.5 rounded font-bold ${user?.totpEnabled ? 'bg-up/20 text-up' : 'bg-amber-500/20 text-amber-400'}`}>
                  {user?.totpEnabled ? t('已启用', 'ENABLED') : t('未开启', 'INACTIVE')}
                </span>
              </div>
              <div className="flex items-center gap-3.5 bg-black/30 p-3 rounded-xl">
                <QRCodeSVG value={`otpauth://totp/OKX-CEX:${user?.email || 'trader'}?secret=${user?.totpSecret || 'DEMO'}&issuer=OKX-Pro-CEX`} size={84} />
                <div className="font-mono text-[11px] break-all space-y-1">
                  <div className="text-[10px] text-[var(--text-tertiary)] font-sans">{t('使用 Google Authenticator 扫码或输入密钥', 'Scan with Google Authenticator or enter key')}</div>
                  <div>Secret: <b className="text-white">{user?.totpSecret}</b></div>
                </div>
              </div>
              {!user?.totpEnabled && (
                <div className="flex gap-2">
                  <input value={totpCode} onChange={(e) => setTotpCode(e.target.value)} placeholder="6-digit TOTP (or 123456)" className="okx-input flex-1 px-3 py-1.5 rounded-lg font-mono" />
                  <button onClick={enableTOTP} className="px-4 py-1.5 rounded-full okx-btn-primary">{t('验证并开启', 'Enable 2FA')}</button>
                </div>
              )}
            </div>

            <div className="okx-card rounded-xl p-4 space-y-2 text-xs">
              <div className="font-bold">{t('防钓鱼安全码 (Anti-Phishing Code)', 'Anti-Phishing Code')}</div>
              <div className="flex gap-2">
                <input value={antiPhish} onChange={(e) => setAntiPhish(e.target.value)} className="okx-input flex-1 px-3 py-1.5 rounded-lg font-mono" />
                <button onClick={saveAntiPhish} className="px-4 py-1.5 rounded-lg bg-[var(--bg-lv3)] hover:bg-[#bcff2f] hover:text-black font-bold transition">{t('保存', 'Save')}</button>
              </div>
            </div>

            <div className="okx-card rounded-xl p-4 space-y-2 text-xs">
              <div className="font-bold flex items-center gap-1.5"><UserCheck className="w-4 h-4 text-[#bcff2f]" /> {t('KYC 分级身份认证', 'KYC Verification Tiers')}</div>
              <div className="grid grid-cols-3 gap-2 pt-1">
                {[1, 2, 3].map((lv) => {
                  const done = (user?.kycLv ?? 0) >= lv
                  return (
                    <button
                      key={lv}
                      onClick={() => upgradeKYC(lv)}
                      className={`p-3 rounded-xl border text-left transition ${done ? 'bg-up/15 border-up' : 'bg-[var(--bg-lv3)] border-[var(--border-strong)] hover:border-white'}`}
                    >
                      <div className="font-bold">KYC Lv.{lv}</div>
                      <div className="text-[10px] text-[var(--text-tertiary)] mt-0.5">
                        {done ? t('✓ 已认证', '✓ Verified') : t('点击一键认证', 'Verify Now')}
                      </div>
                    </button>
                  )
                })}
              </div>
            </div>
          </div>

          <div className="lg:col-span-6 okx-panel rounded-2xl p-6 space-y-3">
            <h3 className="font-bold text-base">{t('安全操作审计日志', 'Security Activity Logs')}</h3>
            <div className="space-y-2 text-xs">
              {(user?.securityLogs || []).map((lg) => (
                <div key={lg.id} className="okx-card rounded-xl p-3 flex items-center justify-between">
                  <div>
                    <div className="font-bold">{lg.action}</div>
                    <div className="text-[11px] text-[var(--text-tertiary)]">{lg.device} · {lg.ip} · {lg.location}</div>
                  </div>
                  <div className="text-right">
                    <span className="text-up font-bold">{lg.status}</span>
                    <div className="text-[10px] text-[var(--text-tertiary)]">{new Date(lg.ts).toLocaleString()}</div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {/* Unified Account 4-Mode Switcher */}
      {tab === 'unified' && (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
          {[
            { id: 'spot', name: '现货模式', desc: '仅支持现货与期权买方，零强平风险，适合新手稳健交易。' },
            { id: 'single_ccy', name: '单币种保证金模式', desc: '同一结算币种下的全仓仓位共享保证金，盈亏实时互抵。' },
            { id: 'multi_ccy', name: '跨币种保证金模式', desc: '账户内 BTC/ETH/SOL/USDT 等全部资产按折算率统一折合 USD 充当保证金！' },
            { id: 'portfolio', name: '组合保证金模式 (PM)', desc: '面向做市商与专业机构：基于期权/永续/交割风险对冲矩阵大幅降低保证金占用。' },
          ].map((m) => {
            const active = user?.acctLv === m.id
            return (
              <div
                key={m.id}
                onClick={() => switchAcctMode(m.id)}
                className={`p-5 rounded-2xl border cursor-pointer transition flex flex-col justify-between space-y-4 ${
                  active ? 'bg-[#bcff2f]/10 border-[#bcff2f]' : 'okx-panel hover:border-[var(--border-strong)]'
                }`}
              >
                <div>
                  <div className="flex items-center justify-between">
                    <span className="font-black text-base">{m.name}</span>
                    {active && <CheckCircle2 className="w-5 h-5 text-[#bcff2f]" />}
                  </div>
                  <p className="text-xs text-[var(--text-secondary)] mt-2 leading-relaxed">{m.desc}</p>
                </div>
                <div className={`text-xs font-bold ${active ? 'text-[#bcff2f]' : 'text-[var(--text-tertiary)]'}`}>
                  {active ? t('当前已启用', 'Active Mode') : t('点击切换至此模式 →', 'Switch Mode →')}
                </div>
              </div>
            )
          })}
        </div>
      )}

      {/* Real OKX v5 HMAC-SHA256 API Key Generator */}
      {tab === 'apikeys' && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <div className="lg:col-span-5 okx-panel rounded-2xl p-6 space-y-4 text-xs">
            <h3 className="font-bold text-base flex items-center gap-2">
              <Key className="w-5 h-5 text-[#bcff2f]" />
              {t('创建 OKX v5 兼容 API Key', 'Create OKX v5 API Key')}
            </h3>
            <p className="text-[var(--text-secondary)]">
              {t('完全兼容 OK-ACCESS-KEY / OK-ACCESS-SIGN (HMAC-SHA256) / OK-ACCESS-TIMESTAMP / OK-ACCESS-PASSPHRASE 鉴权协议。', 'Supports real OK-ACCESS-KEY & HMAC-SHA256 request signing.')}
            </p>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('API 备注名', 'Label')}</label>
              <input value={keyLabel} onChange={(e) => setKeyLabel(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg" />
            </div>
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">Passphrase</label>
              <input value={keyPass} onChange={(e) => setKeyPass(e.target.value)} className="okx-input w-full px-3 py-2 rounded-lg font-mono" />
            </div>
            <button onClick={createAPIKey} className="w-full py-3 rounded-full okx-btn-primary text-sm">
              {t('生成 v5 API Key & Secret', 'Generate API Key')}
            </button>

            {newKeyResult && (
              <div className="okx-card rounded-xl p-3.5 border border-[#bcff2f]/60 space-y-2 font-mono text-[11px]">
                <div className="text-[#bcff2f] font-sans font-bold">{t('请立即保存 Secret (仅展示一次):', 'Save your Secret now:')}</div>
                <div className="break-all">APIKey: <b>{newKeyResult.apiKey}</b></div>
                <div className="break-all">Secret: <b className="text-up">{newKeyResult.secretPlain}</b></div>
                <button
                  onClick={() => {
                    navigator.clipboard?.writeText(`APIKey=${newKeyResult.apiKey}\nSecret=${newKeyResult.secretPlain}`)
                    notify(t('已复制 API 凭证', 'Copied credentials'), 'info')
                  }}
                  className="px-3 py-1 rounded bg-white/10 hover:bg-white/20 flex items-center gap-1"
                >
                  <Copy className="w-3 h-3" /> {t('复制凭证', 'Copy')}
                </button>
              </div>
            )}
          </div>

          <div className="lg:col-span-7 okx-panel rounded-2xl p-6 space-y-3">
            <h3 className="font-bold text-base">{t('已创建的 API 列表', 'Active API Keys')} ({apiKeys.length})</h3>
            {apiKeys.length === 0 ? (
              <div className="text-xs text-[var(--text-tertiary)] py-10 text-center">{t('暂无 API Key，在左侧即可一键生成程序化量化交易密钥', 'No API keys yet.')}</div>
            ) : (
              <div className="space-y-2.5 text-xs font-mono">
                {apiKeys.map((k) => (
                  <div key={k.keyId} className="okx-card rounded-xl p-4 flex items-center justify-between gap-3">
                    <div>
                      <div className="font-sans font-bold text-sm">{k.label}</div>
                      <div className="text-[var(--text-secondary)] mt-1">Key: {k.apiKey}</div>
                      <div className="text-[var(--text-tertiary)]">Secret: {k.secretMask} · Perms: {k.permissions.join(', ')}</div>
                    </div>
                    <button onClick={() => deleteAPIKey(k.keyId)} className="p-2 rounded-lg bg-down/15 text-down hover:bg-down hover:text-white">
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* VIP Fee Schedule */}
      {tab === 'vip' && (
        <div className="okx-panel rounded-2xl overflow-hidden">
          <div className="p-4 border-b border-[var(--border-subtle)] flex items-center gap-2 font-bold text-sm">
            <Award className="w-4 h-4 text-[#bcff2f]" />
            {t('VIP 等级与现货/合约手续费率表', 'VIP Fee Tier Schedule')}
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-xs font-mono tabular-nums">
              <thead>
                <tr className="text-[var(--text-tertiary)] bg-[var(--bg-lv0)] border-b border-[var(--border-subtle)]">
                  <th className="text-left py-3 px-4">{t('等级', 'Tier')}</th>
                  <th className="text-right py-3 px-3">{t('30日交易额门槛', '30d Volume')}</th>
                  <th className="text-right py-3 px-3">{t('OKB 持仓门槛', 'OKB Holding')}</th>
                  <th className="text-right py-3 px-3">{t('现货 Maker / Taker', 'Spot M / T')}</th>
                  <th className="text-right py-3 px-3">{t('合约 Maker / Taker', 'Perp M / T')}</th>
                  <th className="text-right py-3 px-4">{t('24h 提币额度', '24h Withdraw Limit')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-subtle)]/50">
                {vipTiers.map((v) => (
                  <tr key={v.level} className={user?.vipLv === v.level ? 'bg-[#bcff2f]/10' : ''}>
                    <td className="py-3 px-4 font-sans font-bold">
                      {v.name} {user?.vipLv === v.level && <span className="ml-1 text-[10px] text-[#bcff2f]">(当前)</span>}
                    </td>
                    <td className="py-3 px-3 text-right">${v.minVol30d.toLocaleString()}</td>
                    <td className="py-3 px-3 text-right">{v.minOkb.toLocaleString()} OKB</td>
                    <td className="py-3 px-3 text-right">{(v.spotMaker * 100).toFixed(3)}% / {(v.spotTaker * 100).toFixed(3)}%</td>
                    <td className="py-3 px-3 text-right">{(v.futuresMaker * 100).toFixed(3)}% / {(v.futuresTaker * 100).toFixed(3)}%</td>
                    <td className="py-3 px-4 text-right">{v.withdrawCap}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Sub-Accounts */}
      {tab === 'sub' && (
        <div className="okx-panel rounded-2xl p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h3 className="font-bold text-base flex items-center gap-2"><Users className="w-5 h-5 text-[#bcff2f]" /> {t('机构子账户管理', 'Sub-Account Management')}</h3>
            <div className="flex gap-2 text-xs">
              <input value={subLabel} onChange={(e) => setSubLabel(e.target.value)} placeholder={t('输入子账户名称...', 'New sub-account label...')} className="okx-input px-3 py-1.5 rounded-lg" />
              <button onClick={createSub} className="px-4 py-1.5 rounded-lg bg-[#bcff2f] text-black font-bold">{t('创建子账户', 'Create Sub')}</button>
            </div>
          </div>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {subs.map((s) => (
              <div key={s.subId} className="okx-card rounded-xl p-4 text-xs space-y-1">
                <div className="font-bold text-sm">{s.label}</div>
                <div className="text-[var(--text-tertiary)] font-mono">{s.subId} · {s.type.toUpperCase()}</div>
                <div className="font-mono font-bold text-[#bcff2f] pt-1">{t('资产估值', 'Equity')}: {fmtUSD(s.eqUsd)}</div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Register / Login Account Switcher */}
      {tab === 'auth' && (
        <div className="max-w-md mx-auto okx-panel rounded-2xl p-6 space-y-4 text-xs">
          <div className="grid grid-cols-2 gap-1 bg-[var(--bg-lv2)] p-1 rounded-xl">
            <button onClick={() => setAuthMode('register')} className={`py-2 rounded-lg font-bold ${authMode === 'register' ? 'bg-[#bcff2f] text-black' : ''}`}>
              {t('注册新账号 (送体验金)', 'Register')}
            </button>
            <button onClick={() => setAuthMode('login')} className={`py-2 rounded-lg font-bold ${authMode === 'login' ? 'bg-[#bcff2f] text-black' : ''}`}>
              {t('邮箱密码登录', 'Sign In')}
            </button>
          </div>
          {authMode === 'register' && (
            <div>
              <label className="text-[var(--text-tertiary)] block mb-1">{t('昵称', 'Nickname')}</label>
              <input value={nickname} onChange={(e) => setNickname(e.target.value)} placeholder="QuantMaster" className="okx-input w-full px-3 py-2 rounded-lg" />
            </div>
          )}
          <div>
            <label className="text-[var(--text-tertiary)] block mb-1">{t('邮箱', 'Email')}</label>
            <input value={email} onChange={(e) => setEmail(e.target.value)} placeholder="trader@okx-cex.io" className="okx-input w-full px-3 py-2 rounded-lg" />
          </div>
          <div>
            <label className="text-[var(--text-tertiary)] block mb-1">{t('密码 (>=6位)', 'Password')}</label>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="••••••" className="okx-input w-full px-3 py-2 rounded-lg" />
          </div>
          <button onClick={submitAuth} className="w-full py-3 rounded-xl bg-[#bcff2f] text-black font-black text-sm">
            {authMode === 'register' ? t('立即注册并初始化双账户资产', 'Register Account') : t('登录', 'Sign In')}
          </button>
          <div className="text-[11px] text-[var(--text-tertiary)] text-center">
            {t('默认预置 VIP 账号: trader@okx-cex.io / okx123456', 'Default VIP account: trader@okx-cex.io / okx123456')}
          </div>
        </div>
      )}
    </div>
  )
}
