import React from 'react'

interface SparklineProps {
  data?: number[]
  positive?: boolean
  width?: number
  height?: number
}

export const Sparkline: React.FC<SparklineProps> = ({
  data,
  positive = true,
  width = 88,
  height = 28,
}) => {
  if (!data || data.length < 2) {
    return <div style={{ width, height }} className="opacity-30" />
  }
  const min = Math.min(...data)
  const max = Math.max(...data)
  const range = max - min || 1
  const pts = data
    .map((v, i) => {
      const x = (i / (data.length - 1)) * width
      const y = height - 2 - ((v - min) / range) * (height - 4)
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  const color = positive ? 'var(--up-color)' : 'var(--down-color)'
  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} className="overflow-visible">
      <polyline fill="none" stroke={color} strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" points={pts} />
    </svg>
  )
}
