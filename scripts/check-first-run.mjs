import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const { chromium } = await import(pathToFileURL(process.argv[2]).href);
const browser = await chromium.launch();
try {
  const page = await browser.newPage({
    baseURL: 'http://127.0.0.1:8080',
    timezoneId: 'Asia/Tokyo',
  });
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  const roleSwitch = page.getByRole('combobox', { name: '役割・アカウントを切り替え' });
  async function switchRole(account, route) {
    await roleSwitch.selectOption(account);
    await page.waitForURL(route);
  }

  await page.goto('/');
  await page.getByRole('heading', { level: 1 }).waitFor();
  await page.getByRole('link', { name: '利用者ログイン' }).click();
  await page.waitForURL('**/login');
  const account = (await readFile('output/demo-credentials.txt', 'utf8'))
    .split('\n')
    .find(line => line.startsWith('field1 '));
  assert.ok(account, 'The fresh setup must generate field1 credentials');
  const password = account.split(' ')[1];
  if (process.env.GITHUB_ACTIONS === 'true') console.log('::add-mask::' + password);
  await page.getByLabel('ログイン名', { exact: true }).fill('field1');
  await page.getByLabel('パスワード', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'ログイン', exact: true }).click();
  await page.waitForURL('**/field');
  await page.getByRole('heading', { name: '自分の担当訪問' }).waitFor();

  // The seeded household 2 is assigned to field1 on Tuesdays and Fridays.
  const tokyoDate = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo' }).format();
  const visitDate = new Date(tokyoDate + 'T00:00:00Z');
  do {
    visitDate.setUTCDate(visitDate.getUTCDate() - 1);
  } while (![2, 5].includes(visitDate.getUTCDay()));
  const date = visitDate.toISOString().slice(0, 10);
  await page.getByLabel('担当日', { exact: true }).fill(date);
  const pending = page.locator('#field-pending article').filter({ hasText: '遠藤 正雄' });
  await pending.getByRole('link', { name: /作業情報を確認・結果を報告/ }).click();
  await page.getByRole('button', { name: 'ごみなし', exact: true }).click();
  await page.getByLabel('実施日時', { exact: false }).fill(date + 'T09:00');
  const fieldNote = '初回セットアップ確認用の架空報告';
  await page.getByLabel('状況メモ', { exact: false }).fill(fieldNote);
  await page.getByRole('button', { name: '内容を確認して送信' }).click();
  await page.getByText('保存済みの報告', { exact: true }).waitFor();

  await switchRole('desk1', '**/desk');
  await page.goto('/desk?cases=open');
  await page.getByRole('link', { name: /遠藤 正雄.*案件/ }).click();
  await page.getByRole('button', { name: '引き受けて完了' }).click();
  const resolution = '初回セットアップ確認用の架空の確認結果';
  await page.getByLabel('確認できた結果').fill(resolution);
  await page.getByRole('checkbox', { name: /必要な確認が済み/ }).check();
  await page.getByRole('button', { name: 'この内容で保存する' }).click();
  await page.getByText('確認結果：' + resolution, { exact: true }).waitFor();

  await switchRole('supporter1', '**/supporter');
  await page.goto('/supporter?household=2');
  await page.getByRole('heading', { name: /遠藤 正雄さんの予定と結果/ }).waitFor();
  await page.getByText('ごみなし', { exact: true }).first().waitFor();
  const body = await page.locator('body').innerText();
  assert.ok(!body.includes(fieldNote));
  assert.ok(!body.includes(resolution));
  assert.ok(!body.includes('101号室'));
  assert.deepEqual(errors, []);
  console.log('Chromium: public page, login entry, field report, desk completion and supporter view passed.');
} finally {
  await browser.close();
}
