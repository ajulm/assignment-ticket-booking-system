export type Ticket = { id: number; label: string }

export type Tier = {
  id: string
  name: string
  priceCents: number
  available: number
  tickets: Ticket[]
}

/** Quantity per tier ID, e.g. { vip: 2, ga: 1 }. */
export type Items = Record<string, number>

/** The tickets a buyer has selected, per tier ID. */
export type Choice = Record<string, Ticket[]>

export type Booking = {
  id: string
  status: 'pending' | 'paying' | 'confirmed' | 'declined' | 'cancelled' | 'expired'
  items: Items
  totalCents: number
  /** Empty once the tickets have been released. */
  tickets: string[]
  /** Only set while pending. */
  expiresInSeconds?: number
}

/**
 * The API refused the request, so it changed nothing. Any other error (no
 * connection, timeout, 5xx) means the outcome is unknown.
 */
export class RefusedError extends Error {
  code: string

  constructor(code: string, message: string) {
    super(message)
    this.code = code
  }
}

/** Users are mocked: every new tab is a new buyer. */
export const userId = loadUserId()

function loadUserId() {
  const id = sessionStorage.getItem('userId') ?? `buyer-${crypto.randomUUID().slice(0, 8)}`
  sessionStorage.setItem('userId', id)
  return id
}

export async function getTickets(): Promise<Tier[]> {
  return (await request('/api/tickets')).tiers
}

export async function getBooking(id: string): Promise<Booking> {
  return (await request(`/api/bookings/${id}`)).booking
}

export async function reserve(key: string, choice: Choice): Promise<Booking> {
  const items = Object.entries(choice)
    .filter(([, tickets]) => tickets.length > 0)
    .map(([tier, tickets]) => ({
      tier,
      quantity: tickets.length,
      ticketIds: tickets.map((ticket) => ticket.id),
    }))
  const body = { items }
  return (await request('/api/bookings', { method: 'POST', body, headers: { 'Idempotency-Key': key } })).booking
}

export async function pay(id: string, simulatePayment: 'success' | 'failure'): Promise<Booking> {
  // The server may take 15 seconds to charge and settle.
  const options = { method: 'POST', body: { simulatePayment }, timeout: 20_000 }
  return (await request(`/api/bookings/${id}/pay`, options)).booking
}

export async function cancel(id: string): Promise<Booking> {
  return (await request(`/api/bookings/${id}/cancel`, { method: 'POST' })).booking
}

type Options = { method?: string; body?: unknown; headers?: Record<string, string>; timeout?: number }

async function request(path: string, { method, body, headers, timeout = 10_000 }: Options = {}) {
  const response = await fetch(path, {
    method,
    headers: { 'X-User-Id': userId, 'Content-Type': 'application/json', ...headers },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(timeout),
  })
  const data = await response.json()
  // The status code alone is not enough: a declined payment is a 402 and an expired
  // booking a 409, but both carry a normal booking.
  if (response.ok || data.booking) return data
  if (response.status < 500) throw new RefusedError(data.error, data.message)
  throw new Error(data.message)
}
