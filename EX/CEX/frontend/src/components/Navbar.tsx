import React, { useEffect, useState } from 'react'
import {
  Activity,
  ArrowLeftRight,
  Bot,
  CandlestickChart,
  ChevronDown,
  Coins,
  CreditCard,
  FlaskConical,
  Globe,
  Home,
  Layers,
  Moon,
  RefreshCw,
  Search,
  Settings,
  Shield,
  Sun,
  Users,
  Wallet,
  X,
  Zap,
} from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiGet, apiPost, fmtPrice, fmtUSD } from '../services/api'
import { PageKey } from '../types/exchange'
import { CoinIcon } from './CoinIcon'

export const Navbar: React.FC = () => {
  const {
    page,
    setPage,
    openTrade,
    tickerList,
    overview,
    user,
    demoMode,
    toggleDemoMode,
    lang,
    toggleLang,
    darkMode,
    toggleDarkMode,
    asiaColors,
    toggleAsiaColors,
    hideBalances,
    wsLive,
    refreshAccount,
    notify,
    t,
  } = useExchange()

  const [openMenu, setOpenMenu] = useState<'none' | 'trade' | 'strategy' | 'earn' | 'prefs'>('none')
  const [searchOpen, setSearchOpen] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [feedStatus, setFeedStatus] = useState<string>('OKX LIVE')

  useEffect(() => {
    apiGet<{ feedStatus?: string }>('/api/v5/system/status')
      .then((d) => {
        if (d.feedStatus) setFeedStatus(d.feedStatus)
      })
      .catch(() => {})
  }, [])

  // Global Cmd+K / Ctrl+K quick market search shortcut
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setSearchOpen((v) => !v)
      } else if (e.key === 'Escape') {
        setSearchOpen(false)
        setOpenMenu('none')
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const resetDemo = async () => {
    try {
      await apiPost('/api/v5/account/reset-demo')
      await refreshAccount()
      notify(t('模拟盘资产已重置为 100,000 USDT + BTC/ETH/SOL', 'Demo balances reset'))
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  const go = (p: PageKey) => {
    setPage(p)
    setOpenMenu('none')
  }

  const searchResults = tickerList
    .filter((tk) => {
      if (!searchQuery.trim()) return tk.isHot
      const q = searchQuery.toLowerCase()
      return tk.instId.toLowerCase().includes(q) || tk.name.toLowerCase().includes(q) || tk.baseCcy.toLowerCase().includes(q)
    })
    .slice(0, 10)

  return (
    <>
      {demoMode && (
        <div className="bg-[#1f2908] border-b border-[#bcff2f]/30 text-[#d5ff7d] px-4 py-1 text-xs flex items-center justify-between">
          <div className="flex items-center gap-2">
            <FlaskConical className="w-3.5 h-3.5 text-[#bcff2f]" />
            <span className="font-medium">
              {t(
                'OKX 模拟交易模式 (Demo Trading) · 实盘全球行情同步，零风险体验全部交易功能',
                'OKX Demo Trading · Real Global Market Feed with Paper Funds'
              )}
            </span>
          </div>
          <div className="flex items-center gap-3">
            <button onClick={resetDemo} className="flex items-center gap-1 hover:text-white transition">
              <RefreshCw className="w-3 h-3" />
              {t('重置资金', 'Reset')}
            </button>
            <button onClick={toggleDemoMode} className="px-2 py-0.5 rounded bg-[#bcff2f] text-black font-bold">
              {t('切回实盘', 'Live Mode')}
            </button>
          </div>
        </div>
      )}

      <header
        className="sticky top-0 z-40 h-[52px] border-b border-[var(--border-subtle)] bg-[var(--bg-base)]/95 backdrop-blur-md"
        onMouseLeave={() => setOpenMenu('none')}
      >
        <div className="h-full px-4 flex items-center justify-between gap-3">
          {/* Left: Authentic OKX 5-Square Mark + Clean Mega-Menu */}
          <div className="flex items-center gap-6">
            <button onClick={() => go('home')} className="flex items-center gap-2 shrink-0">
              <div className="grid grid-cols-3 gap-[2px] w-[22px] h-[22px]">
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
              </div>
              <span className="font-black text-[18px] tracking-tighter">OKX</span>
            </button>

            <nav className="hidden lg:flex items-center gap-1 text-[13px] font-medium">
              <button
                onClick={() => go('p2p')}
                className={`px-3 py-1.5 rounded-lg transition ${page === 'p2p' ? 'text-[var(--text-primary)] bg-white/10' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
              >
                {t('买币', 'Buy Crypto')}
              </button>

              <button
                onClick={() => go('markets')}
                className={`px-3 py-1.5 rounded-lg transition ${page === 'markets' ? 'text-[var(--text-primary)] bg-white/10' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
              >
                {t('行情', 'Markets')}
              </button>

              {/* Trade Dropdown */}
              <div className="relative" onMouseEnter={() => setOpenMenu('trade')}>
                <button
                  onClick={() => go('trade')}
                  className={`px-3 py-1.5 rounded-lg transition flex items-center gap-1 ${
                    page === 'trade' || page === 'options' || page === 'convert'
                      ? 'text-[var(--text-primary)] bg-white/10'
                      : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <span>{t('交易', 'Trade')}</span>
                  <ChevronDown className="w-3.5 h-3.5 opacity-70" />
                </button>
                {openMenu === 'trade' && (
                  <div className="absolute left-0 top-full pt-1 w-64 z-50">
                    <div className="okx-panel rounded-xl p-2 shadow-2xl border border-[var(--border-strong)] space-y-0.5">
                      <DropdownItem
                        icon={<CandlestickChart className="w-4 h-4" />}
                        title={t('现货与杠杆交易', 'Spot & Margin')}
                        desc={t('全球实时深度 · 跨币种统一账户', 'Live L2 book & unified margin')}
                        onClick={() => { openTrade('BTC-USDT'); setOpenMenu('none') }}
                      />
                      <DropdownItem
                        icon={<Activity className="w-4 h-4" />}
                        title={t('永续与交割合约', 'Perpetuals & Futures')}
                        desc={t('最高 125x · 资金费率 · 一键反手', 'Up to 125x · Real mark price')}
                        onClick={() => { openTrade('BTC-USDT-SWAP'); setOpenMenu('none') }}
                      />
                      <DropdownItem
                        icon={<Layers className="w-4 h-4" />}
                        title={t('欧式期权 T 型报价', 'Options Chain')}
                        desc={t('真实 IV 微笑 · Greeks · 到期收益图', 'Live IV, Greeks & payoff curve')}
                        onClick={() => go('options')}
                      />
                      <DropdownItem
                        icon={<Zap className="w-4 h-4" />}
                        title={t('事件合约 (涨跌预测)', 'Event Contracts')}
                        desc={t('30秒~1小时实盘自动结算 · 1.80x', 'Binary Up/Down live settlement')}
                        onClick={() => go('events')}
                      />
                      <DropdownItem
                        icon={<ArrowLeftRight className="w-4 h-4" />}
                        title={t('0 费率闪兑', 'Convert (0 Fee)')}
                        desc={t('机构 RFQ 锁价 · 零滑点瞬时兑换', 'Instant RFQ locked quotes')}
                        onClick={() => go('convert')}
                      />
                    </div>
                  </div>
                )}
              </div>

              {/* Strategy & Copy Dropdown */}
              <div className="relative" onMouseEnter={() => setOpenMenu('strategy')}>
                <button
                  onClick={() => go('bots')}
                  className={`px-3 py-1.5 rounded-lg transition flex items-center gap-1 ${
                    page === 'bots' || page === 'copy'
                      ? 'text-[var(--text-primary)] bg-white/10'
                      : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <span>{t('策略与跟单', 'Bots & Copy')}</span>
                  <ChevronDown className="w-3.5 h-3.5 opacity-70" />
                </button>
                {openMenu === 'strategy' && (
                  <div className="absolute left-0 top-full pt-1 w-64 z-50">
                    <div className="okx-panel rounded-xl p-2 shadow-2xl border border-[var(--border-strong)] space-y-0.5">
                      <DropdownItem
                        icon={<Bot className="w-4 h-4" />}
                        title={t('策略交易机器人', 'Trading Bots')}
                        desc={t('现货/合约网格 · 马丁格尔 · 套利', 'Grid, Martingale, Arb & Fills')}
                        onClick={() => go('bots')}
                      />
                      <DropdownItem
                        icon={<Users className="w-4 h-4" />}
                        title={t('明星带单跟单', 'Copy Trading')}
                        desc={t('一键镜像顶级交易员与收益曲线', 'Mirror verified lead traders')}
                        onClick={() => go('copy')}
                      />
                    </div>
                  </div>
                )}
              </div>

              <button
                onClick={() => go('earn')}
                className={`px-3 py-1.5 rounded-lg transition ${page === 'earn' ? 'text-[var(--text-primary)] bg-white/10' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
              >
                {t('金融赚币', 'Earn & Loans')}
              </button>

              <button
                onClick={() => go('assets')}
                className={`px-3 py-1.5 rounded-lg transition ${page === 'assets' ? 'text-[var(--text-primary)] bg-white/10' : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'}`}
              >
                {t('资产与 PoR', 'Assets & PoR')}
              </button>
            </nav>
          </div>

          {/* Right: Search ⌘K, Live Feed Pill, Assets, Demo, Prefs, Profile */}
          <div className="flex items-center gap-2 shrink-0">
            <button
              onClick={() => setSearchOpen(true)}
              className="hidden sm:flex items-center gap-2 px-3 py-1.5 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs text-[var(--text-secondary)] transition"
            >
              <Search className="w-3.5 h-3.5" />
              <span className="hidden xl:inline">{t('搜索币种/合约', 'Search')}</span>
              <kbd className="text-[10px] px-1 rounded bg-white/10 font-mono">⌘K</kbd>
            </button>

            <div
              className="hidden xl:flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-[var(--bg-lv2)] border border-[var(--border-subtle)] text-[11px]"
              title="Real-Time Market Feed Status"
            >
              <span className={`w-1.5 h-1.5 rounded-full ${wsLive ? 'bg-[#00b865] animate-pulse' : 'bg-amber-400'}`} />
              <span className="font-mono text-[var(--text-secondary)]">{feedStatus}</span>
            </div>

            <button
              onClick={() => go('assets')}
              className="hidden md:flex items-center gap-1.5 px-3 py-1.5 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs font-mono font-semibold tabular-nums transition"
            >
              <Wallet className="w-3.5 h-3.5 text-[var(--text-secondary)]" />
              <span>{hideBalances ? '******' : fmtUSD(overview?.totalEqUsd)}</span>
            </button>

            <button
              onClick={toggleDemoMode}
              className={`px-3 py-1.5 rounded-full text-xs font-semibold transition border ${
                demoMode
                  ? 'bg-[#bcff2f]/15 text-[#bcff2f] border-[#bcff2f]/50'
                  : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
            >
              {demoMode ? t('模拟盘', 'Demo') : t('模拟交易', 'Demo')}
            </button>

            {/* Clean Preferences Popover */}
            <div className="relative">
              <button
                onClick={() => setOpenMenu(openMenu === 'prefs' ? 'none' : 'prefs')}
                className="p-2 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-[var(--text-secondary)] hover:text-[var(--text-primary)] transition"
                title={t('偏好设置', 'Preferences')}
              >
                <Settings className="w-3.5 h-3.5" />
              </button>
              {openMenu === 'prefs' && (
                <div className="absolute right-0 top-full mt-1.5 w-56 okx-panel rounded-xl p-3 shadow-2xl border border-[var(--border-strong)] space-y-2.5 text-xs z-50">
                  <div className="flex items-center justify-between">
                    <span className="text-[var(--text-secondary)]">{t('外观主题', 'Theme')}</span>
                    <button onClick={toggleDarkMode} className="px-2.5 py-1 rounded-md bg-[var(--bg-lv3)] flex items-center gap-1 font-medium">
                      {darkMode ? <Sun className="w-3.5 h-3.5 text-amber-400" /> : <Moon className="w-3.5 h-3.5" />}
                      {darkMode ? 'Dark' : 'Light'}
                    </button>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="text-[var(--text-secondary)]">{t('涨跌配色', 'Candle Colors')}</span>
                    <button onClick={toggleAsiaColors} className="px-2.5 py-1 rounded-md bg-[var(--bg-lv3)] font-medium">
                      {asiaColors ? t('红涨绿跌', 'Red ↑') : t('绿涨红跌', 'Green ↑')}
                    </button>
                  </div>
                  <div className="flex items-center justify-between">
                    <span className="text-[var(--text-secondary)]">{t('界面语言', 'Language')}</span>
                    <button onClick={toggleLang} className="px-2.5 py-1 rounded-md bg-[var(--bg-lv3)] flex items-center gap-1 font-medium">
                      <Globe className="w-3.5 h-3.5" />
                      {lang === 'zh' ? '简体中文' : 'English'}
                    </button>
                  </div>
                </div>
              )}
            </div>

            <button
              onClick={() => go('account')}
              className="flex items-center gap-1.5 pl-1 pr-2.5 py-1 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] transition"
            >
              <span className="w-6 h-6 rounded-full bg-white text-black font-black text-xs flex items-center justify-center">
                {user?.nickname?.slice(0, 1).toUpperCase() || 'A'}
              </span>
              <span className="hidden xl:inline text-xs font-semibold max-w-[136px] truncate">
                {user?.nickname || 'Trader'}
              </span>
              <Shield className="w-3 h-3 text-[#00b865] hidden xl:inline" />
            </button>
          </div>
        </div>
      </header>

      {/* Global ⌘K Quick Market Search Modal */}
      {searchOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-start justify-center pt-20 p-4"
          onClick={() => setSearchOpen(false)}
        >
          <div
            className="okx-panel rounded-2xl w-full max-w-lg overflow-hidden border border-[var(--border-strong)] shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-2.5 px-4 py-3 border-b border-[var(--border-subtle)]">
              <Search className="w-4 h-4 text-[var(--text-tertiary)]" />
              <input
                autoFocus
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder={t('输入币种或合约代码 (如 BTC-USDT-SWAP, ETH, SOL)...', 'Search BTC, ETH, SOL-USDT-SWAP...')}
                className="flex-1 bg-transparent text-sm outline-none"
              />
              <button onClick={() => setSearchOpen(false)} className="text-[var(--text-tertiary)] hover:text-white">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="max-h-80 overflow-y-auto divide-y divide-[var(--border-subtle)]/50">
              {searchResults.map((tk) => {
                const up = tk.changePct24h >= 0
                return (
                  <button
                    key={tk.instId}
                    onClick={() => {
                      openTrade(tk.instId)
                      setSearchOpen(false)
                      setSearchQuery('')
                    }}
                    className="w-full px-4 py-2.5 flex items-center justify-between hover:bg-white/5 transition"
                  >
                    <div className="flex items-center gap-2.5">
                      <CoinIcon ccy={tk.baseCcy} size={24} />
                      <div className="text-left">
                        <div className="text-sm font-bold flex items-center gap-1.5">
                          <span>{tk.instId}</span>
                          <span className="text-[10px] px-1.5 py-0.5 rounded bg-[var(--bg-lv3)] text-[var(--text-secondary)]">
                            {tk.instType}
                          </span>
                        </div>
                        <div className="text-[11px] text-[var(--text-tertiary)]">{tk.name} · {tk.sector}</div>
                      </div>
                    </div>
                    <div className="text-right font-mono tabular-nums text-xs">
                      <div className="font-bold">${fmtPrice(tk.last, tk.priceDec)}</div>
                      <div className={up ? 'text-up' : 'text-down'}>
                        {up ? '+' : ''}{tk.changePct24h.toFixed(2)}%
                      </div>
                    </div>
                  </button>
                )
              })}
            </div>
          </div>
        </div>
      )}

      {/* Mobile Bottom Tab Bar */}
      <nav className="lg:hidden fixed bottom-0 left-0 right-0 z-40 bg-[var(--bg-lv1)]/95 backdrop-blur-md border-t border-[var(--border-subtle)] flex items-center justify-around py-1.5 px-1">
        {(
          [
            { key: 'home', zh: '首页', en: 'Home', icon: <Home className="w-4 h-4" /> },
            { key: 'markets', zh: '行情', en: 'Markets', icon: <Activity className="w-4 h-4" /> },
            { key: 'trade', zh: '交易', en: 'Trade', icon: <CandlestickChart className="w-4 h-4" /> },
            { key: 'bots', zh: '策略', en: 'Bots', icon: <Bot className="w-4 h-4" /> },
            { key: 'earn', zh: '金融', en: 'Earn', icon: <Coins className="w-4 h-4" /> },
            { key: 'assets', zh: '资产', en: 'Assets', icon: <Wallet className="w-4 h-4" /> },
          ] as { key: PageKey; zh: string; en: string; icon: React.ReactNode }[]
        ).map((item) => (
          <button
            key={item.key}
            onClick={() => go(item.key)}
            className={`flex flex-col items-center gap-0.5 px-2 py-0.5 text-[10px] font-medium ${
              page === item.key ? 'text-[var(--text-primary)] font-bold' : 'text-[var(--text-tertiary)]'
            }`}
          >
            {item.icon}
            <span>{t(item.zh, item.en)}</span>
          </button>
        ))}
      </nav>
    </>
  )
}

const DropdownItem: React.FC<{
  icon: React.ReactNode
  title: string
  desc: string
  onClick: () => void
}> = ({ icon, title, desc, onClick }) => (
  <button
    onClick={onClick}
    className="w-full p-2.5 rounded-lg hover:bg-white/5 flex items-start gap-3 text-left transition"
  >
    <div className="p-1.5 rounded-lg bg-[var(--bg-lv2)] text-[var(--text-primary)] mt-0.5">{icon}</div>
    <div>
      <div className="text-xs font-bold text-[var(--text-primary)]">{title}</div>
      <div className="text-[11px] text-[var(--text-tertiary)] mt-0.5">{desc}</div>
    </div>
  </button>
)
