import React from 'react'
import { ExchangeProvider, useExchange } from './context/ExchangeContext'
import { Navbar } from './components/Navbar'
import { HomePage } from './pages/HomePage'
import { MarketsPage } from './pages/MarketsPage'
import { TradePage } from './pages/TradePage'
import { OptionsPage } from './pages/OptionsPage'
import { EventsPage } from './pages/EventsPage'
import { ConvertPage } from './pages/ConvertPage'
import { BotsPage } from './pages/BotsPage'
import { CopyTradingPage } from './pages/CopyTradingPage'
import { EarnPage } from './pages/EarnPage'
import { P2PPage } from './pages/P2PPage'
import { AssetsPage } from './pages/AssetsPage'
import { AccountPage } from './pages/AccountPage'

const RouterView: React.FC = () => {
  const { page } = useExchange()

  return (
    <div className="min-h-screen flex flex-col">
      <Navbar />
      <main className="flex-1">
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
