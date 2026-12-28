import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

const heading = (page: Page, name: string) => page.getByRole('heading', { name })
const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name })

const ticketButtons = (page: Page, tier: string) =>
  page.getByRole('list', { name: `Available ${tier} tickets` }).getByRole('button')

async function choose(page: Page, tier: string, quantity: number) {
  const tickets = ticketButtons(page, tier)
  for (let i = 0; i < quantity; i++) await tickets.nth(i).click()
}

// Each test uses its own ticket. The list can be a second old, so the first ticket in it
// may be one that the previous test has just reserved.
async function reserve(page: Page, label: string) {
  await page.goto('/')
  await button(page, label).click()
  await button(page, 'Reserve').click()
}

async function available(request: APIRequestContext, tier: string): Promise<number> {
  await new Promise((resolve) => setTimeout(resolve, 1100)) // the API caches the list for a second
  const { tiers } = await (await request.get('/api/tickets')).json()
  return tiers.find((t: { id: string }) => t.id === tier).available
}

test('book and pay', async ({ page }) => {
  await page.goto('/')
  await choose(page, 'VIP', 3)
  await expect(page.getByText('3 × VIP · Total $300.00')).toBeVisible()
  await button(page, 'Reserve').click()

  await expect(heading(page, 'Tickets reserved')).toBeVisible()
  await expect(page.getByRole('timer')).toHaveText(/^1:0[0-2]$/)
  await button(page, 'Pay $300.00').click()

  await expect(heading(page, 'Booking confirmed')).toBeVisible()
  await expect(page.getByRole('list', { name: 'Your tickets' }).getByRole('listitem')).toHaveCount(3)
  await button(page, 'Book more').click()
  await expect(page.getByText('Total $0.00')).toBeVisible()
})

test('click tickets to choose them', async ({ page }) => {
  await page.goto('/')
  await button(page, 'GA-120').click()
  await button(page, 'GA-121').click()
  await button(page, 'GA-122').click()
  await button(page, 'GA-121').click() // changed their mind
  await expect(button(page, 'GA-120')).toHaveAttribute('aria-pressed', 'true')
  await expect(button(page, 'GA-121')).toHaveAttribute('aria-pressed', 'false')
  await button(page, 'Reserve').click()

  await expect(heading(page, 'Tickets reserved')).toBeVisible()
  const tickets = page.getByRole('list', { name: 'Your tickets' }).getByRole('listitem')
  await expect(tickets).toHaveText(['GA-120', 'GA-122'])
  await button(page, 'Cancel').click()
})

test('book several tiers at once', async ({ page }) => {
  await page.goto('/')
  for (const label of ['VIP-010', 'GA-150', 'VIP-011']) await button(page, label).click()
  await expect(page.getByText('2 × VIP, 1 × General Admission · Total $210.00')).toBeVisible()
  await button(page, 'Reserve').click()
  await button(page, 'Pay $210.00').click()

  await expect(heading(page, 'Booking confirmed')).toBeVisible()
  const tickets = page.getByRole('list', { name: 'Your tickets' }).getByRole('listitem')
  await expect(tickets).toHaveText(['VIP-010', 'VIP-011', 'GA-150'])
})

async function takeGA(request: APIRequestContext, label: string) {
  const { tiers } = await (await request.get('/api/tickets')).json()
  const ga = tiers.find((t: { id: string }) => t.id === 'ga')
  const ticket = ga.tickets.find((t: { label: string }) => t.label === label)
  const response = await request.post('/api/bookings', {
    headers: { 'X-User-Id': 'faster', 'Idempotency-Key': label },
    data: { items: [{ tier: 'ga', quantity: 1, ticketIds: [ticket.id] }] },
  })
  expect(response.status()).toBe(201)
}

test('chosen ticket is taken by someone else', async ({ page, request }) => {
  await page.goto('/')
  await button(page, 'GA-130').click()
  await takeGA(request, 'GA-130')

  await button(page, 'Reserve').click()
  await expect(page.getByText('Just taken by someone else: GA-130')).toBeVisible()
  await expect(button(page, 'GA-130')).toHaveCount(0)
  await expect(page.getByText('Total $0.00')).toBeVisible()
})

test('a taken ticket refuses the whole order but keeps the other tier selected', async ({ page, request }) => {
  const before = await available(request, 'vip')
  await page.goto('/')
  await button(page, 'VIP-012').click()
  await button(page, 'GA-160').click()
  await takeGA(request, 'GA-160')
  await button(page, 'Reserve').click()
  await expect(page.getByText('Just taken by someone else: GA-160')).toBeVisible()
  await expect(button(page, 'GA-160')).toHaveCount(0)
  await expect(button(page, 'VIP-012')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText('1 × VIP · Total $100.00')).toBeVisible()
  expect(await available(request, 'vip')).toBe(before)
})

test('declined payment releases the tickets', async ({ page, request }) => {
  const before = await available(request, 'ga')
  await reserve(page, 'GA-101')
  await button(page, 'Simulate declined payment').click()
  await expect(heading(page, 'Payment failed')).toBeVisible()
  expect(await available(request, 'ga')).toBe(before)
  await button(page, 'Choose again').click()
  await expect(ticketButtons(page, 'General Admission').first()).toBeEnabled()
})

test('bought tickets are listed, also after a reload', async ({ page }) => {
  const yours = page.getByRole('region', { name: 'Your tickets' })
  await reserve(page, 'FR-020')
  await button(page, 'Simulate declined payment').click()
  await expect(heading(page, 'Payment failed')).toBeVisible()
  await expect(yours).toHaveCount(0)
  await button(page, 'Choose again').click()

  for (const label of ['FR-021', 'GA-140']) {
    await button(page, label).click()
    await button(page, 'Reserve').click()
    await button(page, /^Pay/).click()
    await expect(heading(page, 'Booking confirmed')).toBeVisible()
    await page.reload() // must not list the booking twice
    await button(page, 'Book more').click()
  }
  await expect(yours.getByRole('listitem')).toHaveText(['FR-021', 'GA-140'])
  await page.reload()
  await expect(yours.getByRole('listitem')).toHaveText(['FR-021', 'GA-140'])
})

test('cancel releases the tickets', async ({ page, request }) => {
  const before = await available(request, 'ga')
  await reserve(page, 'GA-102')
  await button(page, 'Cancel').click()
  await expect(heading(page, 'Booking cancelled')).toBeVisible()
  expect(await available(request, 'ga')).toBe(before)
})

test('reload keeps the reservation and its countdown', async ({ page }) => {
  await reserve(page, 'GA-103')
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

  await reserve(page, 'GA-104')
  await expect(ticketButtons(page, 'General Admission').first()).toBeDisabled()
  await button(page, 'Try again').click()
  await expect(heading(page, 'Tickets reserved')).toBeVisible()
  expect(keys).toHaveLength(2)
  expect(keys[0]).toBe(keys[1])
  expect(await available(request, 'ga')).toBe(before - 1)
})

test('API unreachable while reserving, then start over', async ({ page }) => {
  await page.route('**/api/bookings', (route) => route.abort())
  await reserve(page, 'GA-105')
  await expect(page.getByText('We could not confirm your reservation')).toBeVisible()
  await button(page, 'Start over').click()
  await expect(ticketButtons(page, 'General Admission').first()).toBeEnabled()

  await page.unroute('**/api/bookings')
  await button(page, 'Reserve').click()
  await expect(heading(page, 'Tickets reserved')).toBeVisible()
})

test('lost pay answer shows the booking as confirmed', async ({ page }) => {
  await page.route('**/pay', async (route) => {
    await route.fetch()
    await route.abort()
  })
  await reserve(page, 'GA-106')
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
      const lost = page.getByText('Just taken by someone else')
      await expect(won.or(lost)).toBeVisible()
      return (await won.isVisible()) ? 'won' : 'lost'
    }),
  )
  expect(results.sort()).toEqual(['lost', 'won'])
})
