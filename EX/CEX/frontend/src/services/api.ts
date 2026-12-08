let authToken = localStorage.getItem('okx_cex_token') || ''
let demoModeFlag = localStorage.getItem('okx_cex_demo') === '1'

export function setAuthToken(tok: string) {
  authToken = tok
  if (tok) localStorage.setItem('okx_cex_token', tok)
  else localStorage.removeItem('okx_cex_token')
  exchangeWS.authenticate(tok)
}

export function setDemoHeader(enabled: boolean) {
  demoModeFlag = enabled
  localStorage.setItem('okx_cex_demo', enabled ? '1' : '0')
}

export async function apiRequest<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string> | undefined),
  }
  if (authToken) {
    headers['Authorization'] = `Bearer ${authToken}`
  }
  if (demoModeFlag) {
    headers['X-Demo-Mode'] = '1'
  }
  const res = await fetch(path, { ...options, headers })
  const json = await res.json()
  if (!res.ok || json.code !== '0') {
    throw new Error(json.msg || `HTTP ${res.status}`)
  }
  return json.data as T
}

export const apiGet = <T,>(path: string) => apiRequest<T>(path)

export const apiPost = <T,>(path: string, body?: unknown) =>
  apiRequest<T>(path, {
    method: 'POST',
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })

export const apiDelete = <T,>(path: string) =>
  apiRequest<T>(path, { method: 'DELETE' })

type WSListener = (msg: { arg: { channel: string; instId?: string }; data: any }) => void

class ExchangeWS {
  private ws: WebSocket | null = null
  private listeners = new Set<WSListener>()
  private subs = new Set<string>()
  private reconnectTimer: number | null = null
  private connected = false

  connect() {
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return
    }
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const qs = authToken ? `?token=${encodeURIComponent(authToken)}` : ''
    const url = `${proto}//${window.location.host}/ws/v5/public${qs}`
    try {
      this.ws = new WebSocket(url)
    } catch {
      this.scheduleReconnect()
      return
    }

    this.ws.onopen = () => {
      this.connected = true
      if (authToken) {
        this.ws?.send(JSON.stringify({ op: 'login', token: authToken }))
      }
      if (this.subs.size > 0) {
        const args = Array.from(this.subs).map((k) => {
          const [channel, instId] = k.split(':')
          return instId === '*' ? { channel } : { channel, instId }
        })
        this.ws?.send(JSON.stringify({ op: 'subscribe', args }))
      }
    }

    this.ws.onmessage = (ev) => {
      if (ev.data === 'pong') return
      try {
        const parsed = JSON.parse(ev.data)
        if (parsed?.arg?.channel) {
          this.listeners.forEach((fn) => fn(parsed))
        }
      } catch {
        // ignore non-json frames
      }
    }

    this.ws.onclose = () => {
      this.connected = false
      this.scheduleReconnect()
    }
    this.ws.onerror = () => {
      this.ws?.close()
    }
  }

  private scheduleReconnect() {
    if (this.reconnectTimer !== null) return
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = null
      this.connect()
    }, 2000)
  }

  subscribe(channel: string, instId = '*') {
    const key = `${channel}:${instId}`
    this.subs.add(key)
    if (this.ws && this.connected && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(
        JSON.stringify({
          op: 'subscribe',
          args: [instId === '*' ? { channel } : { channel, instId }],
        })
      )
    }
  }

  unsubscribe(channel: string, instId = '*') {
    const key = `${channel}:${instId}`
    this.subs.delete(key)
    if (this.ws && this.connected && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(
        JSON.stringify({
          op: 'unsubscribe',
          args: [instId === '*' ? { channel } : { channel, instId }],
        })
      )
    }
  }

  authenticate(token: string) {
    if (token && this.ws && this.connected && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ op: 'login', token }))
    }
  }

  onMessage(fn: WSListener) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }
}

export const exchangeWS = new ExchangeWS()

export function fmtPrice(val: number | undefined, dec = 2): string {
  if (val === undefined || Number.isNaN(val)) return '--'
  if (val > 0 && val < 0.001) return val.toFixed(Math.max(dec, 6))
  return val.toLocaleString('en-US', {
    minimumFractionDigits: dec,
    maximumFractionDigits: dec,
  })
}

export function fmtCompact(val: number | undefined): string {
  if (val === undefined || Number.isNaN(val)) return '--'
  const abs = Math.abs(val)
  if (abs >= 1e9) return `${(val / 1e9).toFixed(2)}B`
  if (abs >= 1e6) return `${(val / 1e6).toFixed(2)}M`
  if (abs >= 1e3) return `${(val / 1e3).toFixed(2)}K`
  return val.toFixed(2)
}

export function fmtUSD(val: number | undefined): string {
  if (val === undefined || Number.isNaN(val)) return '$0.00'
  return (
    (val < 0 ? '-$' : '$') +
    Math.abs(val).toLocaleString('en-US', {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    })
  )
}
