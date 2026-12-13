import { chromium, expect } from '@playwright/test';
import { test } from 'node:test';
import assert from 'node:assert/strict';

test('登录后进行多轮问数、查看依据并在 SQL 工作台审核查询', {timeout: 160000}, async () => {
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
    for (const [question,value] of [['日本的销量是多少？','33327'],['换成法国，其他条件不变','275288']]) {
      await label('问数问题').fill(question);
      await button('发送问题').click();
      await expect(page.locator('.answer tbody').last()).toContainText(value,{timeout:45000});
    }
    await button('SQL').last().click();
    await button('在 SQL 工作台打开').last().click();
    await expect(label('源表 SQL')).toHaveValue(/France/i);
    await button('运行查询').click();
    await expect(page.locator('.studio tbody')).toContainText('275288');
    const original = await label('源表 SQL').inputValue();
    await label('向 AI 编程助手提问').fill('统计 retail_lines 所有记录数，使用 count(*)，列名 total');
    await button('AI 编写').click();
    await expect(button('应用修改')).toBeVisible({timeout:45000});
    await expect(label('源表 SQL')).toHaveValue(original);
    await page.getByText('查看 SQL 审核过程',{exact:true}).last().click();
    await expect(page.locator('.execution-flow').last()).toContainText('已加载 sql-generation');
    await expect(page.locator('.execution-flow').last()).toContainText('已加载 sql-review');
    await button('应用修改').click();
    await button('运行查询').click();
    await expect(page.locator('.studio tbody')).toContainText('1062984',{timeout:15000});
    assert.deepEqual(errors,[]);
  } finally {
    await browser.close();
  }
});
