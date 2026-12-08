import React, { useMemo } from 'react'

// Deterministic crisp QR-style matrix visual for deposit addresses & TOTP URIs
export const QRCodeSVG: React.FC<{ value: string; size?: number }> = ({ value, size = 148 }) => {
  const grid = useMemo(() => {
    const N = 21
    const cells: boolean[][] = Array.from({ length: N }, () => Array(N).fill(false))

    const drawFinder = (r0: number, c0: number) => {
      for (let r = 0; r < 7; r++) {
        for (let c = 0; c < 7; c++) {
          const border = r === 0 || r === 6 || c === 0 || c === 6
          const inner = r >= 2 && r <= 4 && c >= 2 && c <= 4
          cells[r0 + r][c0 + c] = border || inner
        }
      }
    }
    drawFinder(0, 0)
    drawFinder(0, N - 7)
    drawFinder(N - 7, 0)

    // Deterministic hash fill for payload region
    let seed = 2166136261
    for (let i = 0; i < value.length; i++) {
      seed ^= value.charCodeAt(i)
      seed = Math.imul(seed, 16777619)
    }

    for (let r = 0; r < N; r++) {
      for (let c = 0; c < N; c++) {
        const inFinder =
          (r < 8 && c < 8) || (r < 8 && c >= N - 8) || (r >= N - 8 && c < 8)
        if (inFinder) continue
        seed = Math.imul(seed ^ (r * 31 + c * 17), 16777619)
        cells[r][c] = ((seed >>> 16) & 1) === 1
      }
    }
    return cells
  }, [value])

  const N = grid.length
  const pad = 2
  const view = N + pad * 2

  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${view} ${view}`}
      className="bg-white rounded-xl p-1.5 shadow-inner shrink-0"
    >
      <rect width={view} height={view} fill="#ffffff" />
      {grid.map((row, r) =>
        row.map((on, c) =>
          on ? <rect key={`${r}-${c}`} x={c + pad} y={r + pad} width={1} height={1} fill="#000000" /> : null
        )
      )}
    </svg>
  )
}
