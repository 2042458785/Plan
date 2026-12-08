import React, { Suspense, lazy } from 'react'
import { ExchangeProvider, useExchange } from './context/ExchangeContext'
import { Navbar } from './components/Navbar'

const HomePage = lazy(() => import('./pages/HomePage').then((m) => ({ default: m.HomePage })))
const MarketsPage = lazy(() => import('./pages/MarketsPage').then((m) => ({ default: m.MarketsPage })))
const TradePage = lazy(() => import('./pages/TradePage').then((m) => ({ default: m.TradePage })))
const OptionsPage = lazy(() => import('./pages/OptionsPage').then((m) => ({ default: m.OptionsPage })))
const EventsPage = lazy(() => import('./pages/EventsPage').then((m) => ({ default: m.EventsPage })))
const ConvertPage = lazy(() => import('./pages/ConvertPage').then((m) => ({ default: m.ConvertPage })))
const BotsPage = lazy(() => import('./pages/BotsPage').then((m) => ({ default: m.BotsPage })))
const CopyTradingPage = lazy(() => import('./pages/CopyTradingPage').then((m) => ({ default: m.CopyTradingPage })))
const EarnPage = lazy(() => import('./pages/EarnPage').then((m) => ({ default: m.EarnPage })))
const P2PPage = lazy(() => import('./pages/P2PPage').then((m) => ({ default: m.P2PPage })))
const AssetsPage = lazy(() => import('./pages/AssetsPage').then((m) => ({ default: m.AssetsPage })))
const AccountPage = lazy(() => import('./pages/AccountPage').then((m) => ({ default: m.AccountPage })))

const PageFallback: React.FC = () => (
  <div className="max-w-[1440px] mx-auto px-4 py-12 flex items-center justify-center">
    <div className="flex items-center gap-3 text-xs text-[var(--text-tertiary)] font-mono">
      <span className="w-2 h-2 rounded-full bg-white animate-pulse" />
      <span>Loading terminal module...</span>
    </div>
  </div>
)

const RouterView: React.FC = () => {
  const { page } = useExchange()

  return (
    <div className="min-h-screen flex flex-col">
      <Navbar />
      <main className="flex-1 min-w-0 max-w-full overflow-x-hidden pb-16 lg:pb-0">
        <Suspense fallback={<PageFallback />}>
          {page === 'home' && <HomePage />}
          {page === 'markets' && <MarketsPage />}
          {page === 'trade' && <TradePage />}
          {page === 'options' && <OptionsPage />}
          {page === 'events' && <EventsPage />}
          {page === 'convert' && <ConvertPage />}
          {page === 'bots' && <BotsPage />}
          {page === 'copy' && <CopyTradingPage />}
          {page === 'earn' && <EarnPage />}
          {page === 'p2p' && <P2PPage />}
          {page === 'assets' && <AssetsPage />}
          {page === 'account' && <AccountPage />}
        </Suspense>
      </main>
    </div>
  )
}

export default function App() {
  return (
    <ExchangeProvider>
      <RouterView />
    </ExchangeProvider>
  )
}
