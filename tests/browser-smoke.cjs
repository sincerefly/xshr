// Usage: install playwright separately, set XSHR_REPORT_URL and XSHR_APP_URL.
// The two synthetic shares must use the fixtures in tests/fixtures.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
(async () => {
  const browser = await chromium.launch({ headless: true,
    ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {}) });
  try {
    const report = await browser.newPage();
    if ((await report.goto(process.env.XSHR_REPORT_URL)).status() !== 200) throw Error('report');
    await report.locator('input').fill('alpha');
    if (await report.locator('tbody tr:visible').count() !== 1) throw Error('filter');
    await report.locator('summary').click();
    if (!(await report.locator('details').getAttribute('open') !== null)) throw Error('details');
    await report.locator('.chart canvas').waitFor({ timeout: 5000 });
    const anonymous = await browser.newPage();
    if ((await anonymous.goto(report.url())).status() !== 404) throw Error('anonymous access');
    const app = await browser.newPage();
    await app.goto(process.env.XSHR_APP_URL);
    await app.locator('#btn').click();
    if (await app.locator('#btn').textContent() !== '1') throw Error('JS');
    if (await app.locator('#img').evaluate(e => e.naturalWidth) !== 1) throw Error('PNG');
    if (await app.locator('#btn').evaluate(e => getComputedStyle(e).color) !== 'rgb(1, 2, 3)') throw Error('CSS');
    console.log('browser smoke passed');
  } finally { await browser.close(); }
})().catch(e => { console.error(e.message); process.exit(1); });
