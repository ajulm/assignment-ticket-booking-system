import { expect, test } from '@playwright/test'

// Runs beside booking.spec.ts, so it uses a tier that those tests do not count.
test('reservation expires', async ({ page }) => {
  test.setTimeout(90_000)
  await page.goto('/')
  await page.getByRole('button', { name: 'Add one Front Row ticket' }).click()
  await page.getByRole('button', { name: 'Reserve' }).click()
  await expect(page.getByRole('heading', { name: 'Tickets reserved' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Reservation expired' })).toBeVisible({ timeout: 70_000 })
})
