import React from 'react'

const COIN_META: Record<string, { bg: string; fg: string; sym: string }> = {
  BTC: { bg: '#F7931A', fg: '#FFFFFF', sym: '₿' },
  ETH: { bg: '#627EEA', fg: '#FFFFFF', sym: 'Ξ' },
  SOL: { bg: '#9945FF', fg: '#FFFFFF', sym: '◎' },
  USDT: { bg: '#26A17B', fg: '#FFFFFF', sym: '₮' },
  USDC: { bg: '#2775CA', fg: '#FFFFFF', sym: '$' },
  USDG: { bg: '#16A34A', fg: '#FFFFFF', sym: '$' },
  OKB: { bg: '#111111', fg: '#FFFFFF', sym: '❖' },
  BNB: { bg: '#F3BA2F', fg: '#111111', sym: '◆' },
  XRP: { bg: '#23292F', fg: '#FFFFFF', sym: '✕' },
  DOGE: { bg: '#C2A633', fg: '#FFFFFF', sym: 'Ð' },
  TON: { bg: '#0098EA', fg: '#FFFFFF', sym: '▽' },
  SUI: { bg: '#4DA2FF', fg: '#FFFFFF', sym: '💧' },
  ADA: { bg: '#0033AD', fg: '#FFFFFF', sym: '₳' },
  AVAX: { bg: '#E84142', fg: '#FFFFFF', sym: '▲' },
  LINK: { bg: '#2A5ADA', fg: '#FFFFFF', sym: '⬡' },
  ARB: { bg: '#28A0F0', fg: '#FFFFFF', sym: 'A' },
  OP: { bg: '#FF0420', fg: '#FFFFFF', sym: 'OP' },
  NEAR: { bg: '#00C08B', fg: '#000000', sym: 'N' },
  AAVE: { bg: '#B6509E', fg: '#FFFFFF', sym: 'A' },
  PEPE: { bg: '#3E9A2E', fg: '#FFFFFF', sym: 'P' },
  WIF: { bg: '#D97706', fg: '#FFFFFF', sym: 'W' },
  MON: { bg: '#836EF9', fg: '#FFFFFF', sym: 'M' },
  MEGA: { bg: '#EC4899', fg: '#FFFFFF', sym: 'ME' },
}

export const CoinIcon: React.FC<{ ccy: string; size?: number }> = ({ ccy, size = 26 }) => {
  const key = (ccy || 'BTC').toUpperCase()
  const meta = COIN_META[key] || { bg: '#2E2E2E', fg: '#FFFFFF', sym: key.slice(0, 2) }
  const isOKB = key === 'OKB'

  return (
    <span
      style={{
        width: size,
        height: size,
        backgroundColor: meta.bg,
        color: meta.fg,
        fontSize: Math.max(10, Math.round(size * 0.44)),
      }}
      className={`inline-flex items-center justify-center rounded-full font-black shrink-0 select-none ${
        isOKB ? 'ring-1 ring-white/30' : ''
      }`}
    >
      {meta.sym}
    </span>
  )
}
