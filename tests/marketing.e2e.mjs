import { chromium, expect } from '@playwright/test';
import { test } from 'node:test';
import assert from 'node:assert/strict';

test('活动排名、跨月商品增长、SQL 复核与看板刷新', {timeout: 160000}, async () => {
  const browser = await chromium.launch({channel: process.env.PLAYWRIGHT_CHANNEL});
  try {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    page.on('response', response => {
      if (response.status() >= 400 && !response.url().endsWith('/profile')) errors.push(response.url());
    });
    const button = name => page.getByRole('button',{name, exact:true});
    const label = name => page.getByLabel(name,{exact:true});
    await page.goto('http://127.0.0.1:24110');
    await label('账号').fill(process.env.BOOTSTRAP_USERNAME);
    await label('密码').fill(process.env.BOOTSTRAP_PASSWORD);
    await button('登录').click();
    const options = label('问数数据集').locator('option').filter({hasText:'UCI Online Retail II'});
    await label('问数数据集').selectOption(await options.first().getAttribute('value'));
    await label('业务域').selectOption('营销');
    await label('问数问题').fill('2017 年 12 月，按核销关联销售额列出营销活动排名和购物篮数。');
    await button('发送问题').click();
    await expect(page.locator('.answer tbody').last()).toContainText('392.33', { timeout: 90000 });
    await label('问数问题').fill(
      '同月与 11 月相比，哪些商品销量增长快且营销贡献高？给出增长件数、匹配增量及占比。',
    );
    await button('发送问题').click();
    await expect(page.locator('.answer tbody').last()).toContainText('5569230', { timeout: 90000 });
    await button('SQL').last().click();
    const last = page.locator('.answer .studio details').last();
    if (await last.getAttribute('open') === null) await last.locator('summary').click();
    await last.getByText('在 SQL 工作台打开').click();
    await expect(label('源表 SQL')).toHaveValue(/journey_lines/i);
    await button('运行查询').click();
    await expect(page.locator('.studio tbody')).toContainText('5569230', { timeout: 15000 });
    const name = '活动复核' + Date.now();
    await label('看板名称').fill(name);
    await button('加入看板').click();
    await expect(page.getByText('已加入业务看板')).toBeVisible();
    await button('业务看板').click();
    await label('选择看板').selectOption(name);
    await expect(page.locator('.board-grid')).toContainText('5569230');
    await page.getByText('编辑布局', { exact: true }).click();
    await button('移除卡片').click();
    await expect(label('选择看板').locator('option').filter({ hasText: name })).toHaveCount(0);
    await button('元数据与语义层').click();
    await expect(page.getByRole('heading', { name: /forgedata.journey_lines/ })).toBeVisible();
    assert.deepEqual(errors,[]);
  } finally {
    await browser.close();
  }
});
