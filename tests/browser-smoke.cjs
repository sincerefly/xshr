// Usage: install playwright separately, set XSHR_REPORT_URL and XSHR_APP_URL.
// The two synthetic shares must use the fixtures in tests/fixtures.
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
(async () => {
  const browser = await chromium.launch({ headless: true,
    ...(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {}) });
  try {
    const options = { ignoreHTTPSErrors: process.env.XSHR_TEST_TLS === '1' };
    const context = await browser.newContext(options);
    const report = await context.newPage();
    if ((await report.goto(process.env.XSHR_REPORT_URL)).status() !== 200) throw Error('report');
    await report.locator('input').fill('alpha');
    if (await report.locator('tbody tr:visible').count() !== 1) throw Error('filter');
    await report.locator('summary').click();
    if (!(await report.locator('details').getAttribute('open') !== null)) throw Error('details');
    await report.locator('.chart canvas').waitFor({ timeout: 5000 });
    const anonymous = await browser.newPage(options);
    if ((await anonymous.goto(report.url())).status() !== 404) throw Error('anonymous access');
    const app = await report.context().newPage();
    await app.goto(process.env.XSHR_APP_URL);
    await app.locator('#btn').click();
    if (await app.locator('#btn').textContent() !== '1') throw Error('JS');
    if (await app.locator('#img').evaluate(e => e.naturalWidth) !== 1) throw Error('PNG');
    if (await app.locator('#btn').evaluate(e => getComputedStyle(e).color) !== 'rgb(1, 2, 3)') throw Error('CSS');
    const isolated = await app.evaluate(async (target) => {
      try { await fetch(target, {credentials: 'include'}); return false; } catch { return true; }
    }, report.url());
    if (!isolated || await app.evaluate(() => window.origin) !== 'null') throw Error('cross-share isolation');
    const other = await browser.newPage(options);
    await other.goto(process.env.XSHR_APP_URL);
    if ((await other.goto(report.url())).status() !== 404) throw Error('cross-share access');
    if (process.env.XSHR_SCREENSHOT) await report.screenshot({path:process.env.XSHR_SCREENSHOT, fullPage:true});
    console.log('browser smoke passed');
  } finally { await browser.close(); }
})().catch(e => { console.error("browser smoke failed:", e.message.replace(/https?:\/\/[^\s"']+/g,"[url]")); process.exit(1); });
