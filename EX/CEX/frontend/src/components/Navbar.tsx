import React from 'react'
import {
  Activity,
  ArrowLeftRight,
  Bot,
  Briefcase,
  CandlestickChart,
  Coins,
  CreditCard,
  FlaskConical,
  Globe,
  Home,
  Layers,
  Moon,
  RefreshCw,
  Shield,
  Sun,
  Users,
  Wallet,
} from 'lucide-react'
import { useExchange } from '../context/ExchangeContext'
import { apiPost, fmtUSD } from '../services/api'
import { PageKey } from '../types/exchange'

export const Navbar: React.FC = () => {
  const {
    page,
    setPage,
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

  const navItems: { key: PageKey; zh: string; en: string; icon: React.ReactNode }[] = [
    { key: 'home', zh: '首页', en: 'Home', icon: <Home className="w-3.5 h-3.5" /> },
    { key: 'p2p', zh: '买币/C2C', en: 'Buy Crypto', icon: <CreditCard className="w-3.5 h-3.5" /> },
    { key: 'markets', zh: '行情', en: 'Markets', icon: <Activity className="w-3.5 h-3.5" /> },
    { key: 'trade', zh: '交易', en: 'Trade', icon: <CandlestickChart className="w-3.5 h-3.5" /> },
    { key: 'options', zh: '期权', en: 'Options', icon: <Layers className="w-3.5 h-3.5" /> },
    { key: 'convert', zh: '闪兑', en: 'Convert', icon: <ArrowLeftRight className="w-3.5 h-3.5" /> },
    { key: 'bots', zh: '策略', en: 'Bots', icon: <Bot className="w-3.5 h-3.5" /> },
    { key: 'copy', zh: '跟单', en: 'Copy', icon: <Users className="w-3.5 h-3.5" /> },
    { key: 'earn', zh: '金融', en: 'Earn', icon: <Coins className="w-3.5 h-3.5" /> },
    { key: 'assets', zh: '资产', en: 'Assets', icon: <Wallet className="w-3.5 h-3.5" /> },
    { key: 'account', zh: '安全/API', en: 'Account', icon: <Shield className="w-3.5 h-3.5" /> },
  ]

  const resetDemo = async () => {
    try {
      await apiPost('/api/v5/account/reset-demo')
      await refreshAccount()
      notify(t('模拟盘资产已重置为 100,000 USDT + BTC/ETH/SOL', 'Demo balances reset to 100,000 USDT'))
    } catch (e: any) {
      notify(e.message, 'error')
    }
  }

  return (
    <>
      {demoMode && (
        <div className="bg-[#bcff2f] text-black px-4 py-1.5 text-xs font-semibold flex items-center justify-between">
          <div className="flex items-center gap-2">
            <FlaskConical className="w-3.5 h-3.5" />
            <span>
              {t(
                '当前处于 OKX 模拟交易模式 (Demo Trading) · 零风险体验现货/125x合约/期权/网格机器人',
                'OKX Demo Trading Active · Paper Trade Spot, 125x Perps, Options & Bots'
              )}
            </span>
          </div>
          <div className="flex items-center gap-3">
            <button
              onClick={resetDemo}
              className="flex items-center gap-1 bg-black/15 hover:bg-black/25 px-2 py-0.5 rounded transition"
            >
              <RefreshCw className="w-3 h-3" />
              {t('重置模拟资金', 'Reset Demo')}
            </button>
            <button onClick={toggleDemoMode} className="underline font-bold">
              {t('切回实盘', 'Back to Live')}
            </button>
          </div>
        </div>
      )}

      <header className="sticky top-0 z-40 border-b border-[var(--border-subtle)] bg-[var(--bg-base)]/95 backdrop-blur-md">
        <div className="max-w-[1680px] mx-auto px-3 h-14 flex items-center justify-between gap-2">
          {/* Left: Authentic OKX 5-Square Brand Mark + Nav */}
          <div className="flex items-center gap-1 lg:gap-4 min-w-0">
            <button
              onClick={() => setPage('home')}
              className="flex items-center gap-2 shrink-0 group pr-2"
            >
              <div className="grid grid-cols-3 gap-[2px] w-6 h-6 p-[2px]">
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-[#bcff2f] rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
                <span />
                <span className="bg-current rounded-[1px]" />
              </div>
              <div className="flex flex-col text-left leading-none">
                <span className="font-black text-base tracking-tight">OKX</span>
                <span className="text-[9px] text-[#bcff2f] font-bold tracking-widest">PRO CEX</span>
              </div>
            </button>

            <nav className="hidden lg:flex items-center gap-0.5 overflow-x-auto">
              {navItems.map((item) => {
                const active = page === item.key
                return (
                  <button
                    key={item.key}
                    onClick={() => setPage(item.key)}
                    className={`px-2.5 py-1.5 rounded-md text-[13px] font-medium transition whitespace-nowrap flex items-center gap-1.5 ${
                      active
                        ? 'text-[#bcff2f] bg-white/10'
                        : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)] hover:bg-white/5'
                    }`}
                  >
                    {item.icon}
                    <span>{t(item.zh, item.en)}</span>
                  </button>
                )
              })}
            </nav>
          </div>

          {/* Right: Live Equity, Demo Switch, Preferences */}
          <div className="flex items-center gap-1.5 sm:gap-2 shrink-0">
            <div
              className="hidden xl:flex items-center gap-1.5 text-[11px] px-2 py-1 rounded-full bg-[var(--bg-lv2)] border border-[var(--border-subtle)]"
              title="WebSocket Real-Time Feed"
            >
              <span className={`w-1.5 h-1.5 rounded-full ${wsLive ? 'bg-[#25a750] animate-pulse' : 'bg-yellow-500'}`} />
              <span className="text-[var(--text-secondary)]">{wsLive ? 'WS Live' : 'Sync'}</span>
            </div>

            <button
              onClick={() => setPage('assets')}
              className="hidden sm:flex items-center gap-2 px-3 py-1.5 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs font-medium transition"
            >
              <Briefcase className="w-3.5 h-3.5 text-[#bcff2f]" />
              <span className="tabular-nums font-semibold">
                {hideBalances ? '******' : fmtUSD(overview?.totalEqUsd)}
              </span>
            </button>

            <button
              onClick={toggleDemoMode}
              className={`px-2.5 py-1.5 rounded-full text-xs font-semibold transition flex items-center gap-1 border ${
                demoMode
                  ? 'bg-[#bcff2f] text-black border-[#bcff2f]'
                  : 'bg-[var(--bg-lv2)] text-[var(--text-secondary)] border-[var(--border-subtle)] hover:text-[var(--text-primary)]'
              }`}
              title={t('切换模拟交易/实盘', 'Toggle Demo Trading')}
            >
              <FlaskConical className="w-3.5 h-3.5" />
              <span className="hidden md:inline">{demoMode ? t('模拟盘', 'Demo') : t('模拟交易', 'Demo')}</span>
            </button>

            <button
              onClick={toggleAsiaColors}
              className="px-2 py-1.5 rounded-md bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] text-[11px] font-medium border border-[var(--border-subtle)]"
              title={t('切换绿涨红跌 / 红涨绿跌', 'Toggle Up/Down Color Convention')}
            >
              {asiaColors ? t('红涨', 'R↑') : t('绿涨', 'G↑')}
            </button>

            <button
              onClick={toggleLang}
              className="p-1.5 rounded-md bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)] text-xs flex items-center gap-1"
              title="Language"
            >
              <Globe className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">{lang.toUpperCase()}</span>
            </button>

            <button
              onClick={toggleDarkMode}
              className="p-1.5 rounded-md bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)]"
              title="Theme"
            >
              {darkMode ? <Sun className="w-3.5 h-3.5 text-yellow-400" /> : <Moon className="w-3.5 h-3.5" />}
            </button>

            <button
              onClick={() => setPage('account')}
              className="flex items-center gap-1.5 pl-1.5 pr-2.5 py-1 rounded-full bg-[var(--bg-lv2)] hover:bg-[var(--bg-lv3)] border border-[var(--border-subtle)]"
            >
              <span className="w-6 h-6 rounded-full bg-[#bcff2f] text-black font-bold text-xs flex items-center justify-center">
                {user?.nickname?.slice(0, 1).toUpperCase() || 'A'}
              </span>
              <span className="hidden xl:inline text-xs font-medium max-w-[90px] truncate">
                {user?.nickname || 'Trader'}
              </span>
              {user && user.vipLv > 0 && (
                <span className="hidden xl:inline text-[10px] px-1.5 py-0.5 rounded bg-[#bcff2f]/20 text-[#bcff2f] font-bold">
                  VIP{user.vipLv}
                </span>
              )}
            </button>
          </div>
        </div>
      </header>

      {/* Mobile Bottom Tab Bar (mirrors OKX APK bottom navigation) */}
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
        ).map((item) => {
          const active = page === item.key
          return (
            <button
              key={item.key}
              onClick={() => setPage(item.key)}
              className={`flex flex-col items-center gap-0.5 px-2 py-0.5 text-[10px] font-medium ${
                active ? 'text-[#bcff2f]' : 'text-[var(--text-tertiary)]'
              }`}
            >
              {item.icon}
              <span>{t(item.zh, item.en)}</span>
            </button>
          )
        })}
      </nav>
    </>
  )
}
