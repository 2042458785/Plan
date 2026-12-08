import React, { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { apiGet, apiPost, exchangeWS, setDemoHeader } from '../services/api'
import { AccountOverview, PageKey, Ticker, UserProfile } from '../types/exchange'

interface ToastItem {
  id: number
  type: 'success' | 'error' | 'info'
  text: string
}

interface ExchangeContextValue {
  page: PageKey
  setPage: (p: PageKey) => void
  selectedInst: string
  openTrade: (instId: string) => void
  tickers: Record<string, Ticker>
  tickerList: Ticker[]
  user: UserProfile | null
  overview: AccountOverview | null
  demoMode: boolean
  toggleDemoMode: () => void
  lang: 'zh' | 'en'
  toggleLang: () => void
  darkMode: boolean
  toggleDarkMode: () => void
  asiaColors: boolean
  toggleAsiaColors: () => void
  hideBalances: boolean
  toggleHideBalances: () => void
  wsLive: boolean
  refreshAccount: () => Promise<void>
  toggleFavorite: (instId: string) => Promise<void>
  notify: (text: string, type?: 'success' | 'error' | 'info') => void
  t: (zh: string, en: string) => string
}

const ExchangeContext = createContext<ExchangeContextValue | null>(null)

const VALID_PAGES: PageKey[] = [
  'home',
  'markets',
  'trade',
  'options',
  'events',
  'convert',
  'bots',
  'copy',
  'earn',
  'p2p',
  'assets',
  'account',
]

function parseRouteFromURL(): { page: PageKey; instId?: string } {
  const parts = window.location.pathname.replace(/^\/+|\/+$/g, '').split('/').filter(Boolean)
  if (parts.length === 0) return { page: 'home' }
  const first = parts[0] as PageKey
  if (first === 'trade') {
    return { page: 'trade', instId: parts[1] ? decodeURIComponent(parts[1]) : undefined }
  }
  if (VALID_PAGES.includes(first)) {
    return { page: first }
  }
  return { page: 'home' }
}

function routeToPath(p: PageKey, instId?: string): string {
  if (p === 'home') return '/'
  if (p === 'trade') return `/trade/${encodeURIComponent(instId || 'BTC-USDT-SWAP')}`
  return `/${p}`
}

export const ExchangeProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const initialRoute = parseRouteFromURL()
  const [page, setPageState] = useState<PageKey>(initialRoute.page)
  const [selectedInst, setSelectedInst] = useState<string>(initialRoute.instId || 'BTC-USDT-SWAP')
  const [tickers, setTickers] = useState<Record<string, Ticker>>({})
  const [user, setUser] = useState<UserProfile | null>(null)
  const [overview, setOverview] = useState<AccountOverview | null>(null)
  const [demoMode, setDemoMode] = useState<boolean>(() => localStorage.getItem('okx_cex_demo') === '1')
  const [lang, setLang] = useState<'zh' | 'en'>(() => (localStorage.getItem('okx_cex_lang') === 'en' ? 'en' : 'zh'))
  const [darkMode, setDarkMode] = useState<boolean>(true)
  const [asiaColors, setAsiaColors] = useState<boolean>(false)
  const [hideBalances, setHideBalances] = useState<boolean>(false)
  const [wsLive, setWsLive] = useState<boolean>(false)
  const [toasts, setToasts] = useState<ToastItem[]>([])

  const setPage = useCallback(
    (next: PageKey) => {
      setPageState(next)
      const target = routeToPath(next, selectedInst)
      if (window.location.pathname !== target) {
        window.history.pushState(null, '', target)
      }
    },
    [selectedInst]
  )

  useEffect(() => {
    const onPop = () => {
      const r = parseRouteFromURL()
      setPageState(r.page)
      if (r.instId) setSelectedInst(r.instId)
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const notify = useCallback((text: string, type: 'success' | 'error' | 'info' = 'success') => {
    const id = Date.now() + Math.random()
    setToasts((prev) => [...prev.slice(-3), { id, type, text }])
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((x) => x.id !== id))
    }, 3600)
  }, [])

  const t = useCallback((zh: string, en: string) => (lang === 'zh' ? zh : en), [lang])

  useEffect(() => {
    document.documentElement.classList.toggle('dark', darkMode)
  }, [darkMode])

  useEffect(() => {
    document.documentElement.classList.toggle('asia-colors', asiaColors)
  }, [asiaColors])

  const refreshAccount = useCallback(async () => {
    try {
      const [prof, ov] = await Promise.all([
        apiGet<UserProfile>('/api/v5/user/profile'),
        apiGet<AccountOverview>('/api/v5/asset/overview'),
      ])
      setUser(prof)
      setOverview(ov)
    } catch {
      // backend warming up
    }
  }, [])

  useEffect(() => {
    setDemoHeader(demoMode)
    refreshAccount()
  }, [demoMode, refreshAccount])

  // Initial load of all tickers + live WS subscription
  useEffect(() => {
    let active = true
    apiGet<Ticker[]>('/api/v5/market/tickers')
      .then((list) => {
        if (!active) return
        const map: Record<string, Ticker> = {}
        list.forEach((tk) => {
          map[tk.instId] = tk
        })
        setTickers(map)
      })
      .catch(() => {})

    exchangeWS.connect()
    exchangeWS.subscribe('tickers', '*')
    exchangeWS.subscribe('alerts', '*')
    const off = exchangeWS.onMessage((msg) => {
      if (msg.arg.channel === 'tickers' && msg.data?.instId) {
        setWsLive(true)
        setTickers((prev) => ({
          ...prev,
          [msg.data.instId]: msg.data,
        }))
      } else if (msg.arg.channel === 'alerts' && msg.data?.instId) {
        const isEn = localStorage.getItem('okx_cex_lang') === 'en'
        notify(
          !isEn
            ? `🔔 价格预警触发：${msg.data.instId} 已达到 $${msg.data.targetPx} ${msg.data.note ? `(${msg.data.note})` : ''}`
            : `🔔 Price Alert: ${msg.data.instId} reached $${msg.data.targetPx} ${msg.data.note ? `(${msg.data.note})` : ''}`,
          'info'
        )
      }
    })

    const poll = window.setInterval(() => {
      refreshAccount()
    }, 5000)

    return () => {
      active = false
      off()
      window.clearInterval(poll)
    }
  }, [refreshAccount])

  const openTrade = useCallback((instId: string) => {
    setSelectedInst(instId)
    setPageState('trade')
    const target = routeToPath('trade', instId)
    if (window.location.pathname !== target) {
      window.history.pushState(null, '', target)
    }
  }, [])

  const toggleDemoMode = useCallback(() => {
    setDemoMode((prev) => {
      const next = !prev
      setDemoHeader(next)
      notify(
        next
          ? t('已切换至模拟交易模式（100,000 USDT 仿真资金）', 'Switched to Demo Trading (100,000 USDT)')
          : t('已切换回实盘交易账户', 'Switched back to Live Trading Account'),
        'info'
      )
      return next
    })
  }, [notify, t])

  const toggleFavorite = useCallback(
    async (instId: string) => {
      try {
        const favs = await apiPost<string[]>('/api/v5/user/favorites', { instId })
        setUser((prev) => (prev ? { ...prev, favorites: favs } : prev))
      } catch (e: any) {
        notify(e.message, 'error')
      }
    },
    [notify]
  )

  const tickerList = Object.values(tickers)

  return (
    <ExchangeContext.Provider
      value={{
        page,
        setPage,
        selectedInst,
        openTrade,
        tickers,
        tickerList,
        user,
        overview,
        demoMode,
        toggleDemoMode,
        lang,
        toggleLang: () =>
          setLang((l) => {
            const next = l === 'zh' ? 'en' : 'zh'
            localStorage.setItem('okx_cex_lang', next)
            return next
          }),
        darkMode,
        toggleDarkMode: () => setDarkMode((d) => !d),
        asiaColors,
        toggleAsiaColors: () => setAsiaColors((c) => !c),
        hideBalances,
        toggleHideBalances: () => setHideBalances((h) => !h),
        wsLive,
        refreshAccount,
        toggleFavorite,
        notify,
        t,
      }}
    >
      {children}
      {/* OKX Floating Toast Stack */}
      <div className="fixed bottom-16 md:bottom-5 right-4 z-50 flex flex-col gap-2 max-w-sm">
        {toasts.map((item) => (
          <div
            key={item.id}
            className={`px-4 py-2.5 rounded-lg text-sm font-medium shadow-2xl border backdrop-blur-md transition-all ${
              item.type === 'error'
                ? 'bg-[#2a111f]/95 border-[#eb4b6d]/60 text-[#ff9bb0]'
                : item.type === 'info'
                ? 'bg-[#1a1a1a]/95 border-white/30 text-white'
                : 'bg-[#112418]/95 border-[#25a750]/60 text-[#9cf5b9]'
            }`}
          >
            {item.text}
          </div>
        ))}
      </div>
    </ExchangeContext.Provider>
  )
}

export function useExchange() {
  const ctx = useContext(ExchangeContext)
  if (!ctx) throw new Error('useExchange must be used within ExchangeProvider')
  return ctx
}
