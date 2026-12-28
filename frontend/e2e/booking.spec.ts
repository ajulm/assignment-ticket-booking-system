import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

const heading = (page: Page, name: string) => page.getByRole('heading', { name })
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name })

async function choose(page: Page, tier: string, quantity: number) {
  for (let i = 0; i < quantity; i++) await button(page, `Add one ${tier} ticket`).click()
}

async function reserveOne(page: Page) {
  await page.goto('/')
  await choose(page, 'General Admission', 1)
  await button(page, 'Reserve').click()
}

async function available(request: APIRequestContext, tier: string): Promise<number> {
  await new Promise((resolve) => setTimeout(resolve, 1100)) // the API caches the list for a second
  const { tiers } = await (await request.get('/api/tickets')).json()
  return tiers.find((t: { id: string }) => t.id === tier).available
}

test('book and pay', async ({ page }) => {
  await page.goto('/')
  await choose(page, 'VIP', 2)
  await choose(page, 'General Admission', 1)
  await expect(page.getByText('Total $210.00')).toBeVisible()
  await button(page, 'Reserve').click()

  await expect(heading(page, 'Tickets reserved')).toBeVisible()
  await expect(page.getByRole('timer')).toHaveText(/^1:0[0-2]$/)
  await button(page, 'Pay $210.00').click()

  await expect(heading(page, 'Booking confirmed')).toBeVisible()
  await expect(page.getByRole('list', { name: 'Your tickets' }).getByRole('listitem')).toHaveCount(3)
  await button(page, 'Book more').click()
  await expect(page.getByText('Total $0.00')).toBeVisible()
})

test('declined payment releases the tickets', async ({ page, request }) => {
  const before = await available(request, 'ga')
  await reserveOne(page)
  await button(page, 'Simulate declined payment').click()
  await expect(heading(page, 'Payment failed')).toBeVisible()
  expect(await available(request, 'ga')).toBe(before)
  await button(page, 'Choose again').click()
  await expect(button(page, 'Reserve')).toBeEnabled()
})

test('cancel releases the tickets', async ({ page, request }) => {
  const before = await available(request, 'ga')
  await reserveOne(page)
  await button(page, 'Cancel').click()
  await expect(heading(page, 'Booking cancelled')).toBeVisible()
  expect(await available(request, 'ga')).toBe(before)
})

test('reload keeps the reservation and its countdown', async ({ page }) => {
  await reserveOne(page)
  await expect(page.getByRole('timer')).toHaveText('0:57', { timeout: 10_000 })
  await page.reload()
  await expect(page.getByRole('timer')).toHaveText(/^0:5[4-8]$/)
  await button(page, /^Pay/).click()
  await expect(heading(page, 'Booking confirmed')).toBeVisible()
})

test('lost reserve answer, then try again: one booking', async ({ page, request }) => {
  const before = await available(request, 'ga')
  const keys: (string | undefined)[] = []
  await page.route('**/api/bookings', async (route) => {
    keys.push(route.request().headers()['idempotency-key'])
    if (keys.length > 1) return route.continue()
    await route.fetch() // the server does its work, but the browser never hears of it
    await route.abort()
  })

  await reserveOne(page)
  await expect(button(page, 'Add one General Admission ticket')).toBeDisabled()
  await button(page, 'Try again').click()
  await expect(heading(page, 'Tickets reserved')).toBeVisible()
  expect(keys).toHaveLength(2)
  expect(keys[0]).toBe(keys[1])
  expect(await available(request, 'ga')).toBe(before - 1)
})

test('API unreachable while reserving, then start over', async ({ page }) => {
  await page.route('**/api/bookings', (route) => route.abort())
  await reserveOne(page)
  await expect(page.getByText('We could not confirm your reservation')).toBeVisible()
  await button(page, 'Start over').click()
  await expect(button(page, 'Add one General Admission ticket')).toBeEnabled()

  await page.unroute('**/api/bookings')
  await button(page, 'Reserve').click()
  await expect(heading(page, 'Tickets reserved')).toBeVisible()
})

test('lost pay answer shows the booking as confirmed', async ({ page }) => {
  await page.route('**/pay', async (route) => {
    await route.fetch()
    await route.abort()
  })
  await reserveOne(page)
  await button(page, /^Pay/).click()
  await expect(heading(page, 'Booking confirmed')).toBeVisible()
})

test('two buyers want the last ticket', async ({ browser, request }) => {
  // Other buyers hold all VIP tickets but one.
  let toHold = (await available(request, 'vip')) - 1
  for (let i = 0; toHold > 0; i++) {
    const quantity = Math.min(10, toHold)
    const response = await request.post('/api/bookings', {
      headers: { 'X-User-Id': `other-${i}`, 'Idempotency-Key': 'hold' },
      data: { items: [{ tier: 'vip', quantity }] },
    })
    expect(response.status()).toBe(201)
    toHold -= quantity
  }
  expect(await available(request, 'vip')).toBe(1)

  const buyers = await Promise.all(
    [1, 2].map(async () => {
      const page = await (await browser.newContext()).newPage()
      await page.goto('/')
      await choose(page, 'VIP', 1)
      return page
    }),
  )
  await Promise.all(buyers.map((page) => button(page, 'Reserve').click()))

  const results = await Promise.all(
    buyers.map(async (page) => {
      const won = heading(page, 'Tickets reserved')
      const lost = page.getByText('Not enough tickets left')
      await expect(won.or(lost)).toBeVisible()
      return (await won.isVisible()) ? 'won' : 'lost'
    }),
  )
  expect(results.sort()).toEqual(['lost', 'won'])
})
