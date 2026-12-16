const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
const html = require('node:fs').readFileSync('build/design.html', 'utf8');

async function verify(browser, width) {
  const page = await browser.newPage({ viewport: { width, height: 950 }, offline: true });
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  await page.setContent(html);
  const check = text => page.waitForFunction(
    t => document.querySelector('#answer .rg-decision')?.innerText === t, text, { timeout: 10000 }
  );
  await check('Allow');
  await page.evaluate(() => document.fonts.ready);
  assert.equal(await page.locator('.sample > :first-child').count(), 17);
  assert.equal(await page.locator('#sample-Icon svg').count(), 21);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);
  assert.equal(await page.evaluate(() => [...document.querySelectorAll('#art img')]
    .filter(img => img.naturalWidth > 0).length), 3);

  for (const name of ['Reviewer role', 'MFA verified']) {
    const toggle = page.getByRole('switch', { name });
    await toggle.click();
    await check('Deny');
    await toggle.click();
    await check('Allow');
  }
  await page.getByRole('switch', { name: 'Night theme' }).click();
  assert.equal(await page.getAttribute('html', 'data-theme'), 'dark');
  for (const id of ['user:2087', 'user:3901', 'user:1042']) {
    await page.locator('#demo input').first().fill(id);
    await page.locator('#demo button[type=submit]').click();
    await page.waitForFunction(v => document.querySelector('#answer').innerText.includes(v), id);
    await check(id === 'user:1042' ? 'Allow' : 'Deny');
  }
  await page.locator('#demo [role=tab]').first().press('ArrowRight');
  assert.match(await page.locator('#demo [role=tabpanel]').innerText(), /group:staff/);
  assert.deepEqual(errors, []);
  await page.close();
  console.log('Offline gallery passed at ' + width + 'px');
}

(async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || '/usr/bin/google-chrome' });
  try {
    for (const width of [1280, 375]) await verify(browser, width);
  } finally {
    await browser.close();
  }
})();
