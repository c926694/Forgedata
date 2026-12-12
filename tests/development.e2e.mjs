import {chromium,expect} from '@playwright/test';
import {test} from 'node:test';
import assert from 'node:assert/strict';

test('任务版本、业务日、AI 排查与批准重跑',{timeout:140000},async()=>{
  const browser=await chromium.launch({channel:process.env.PLAYWRIGHT_CHANNEL});
  try {
    const page=await browser.newPage();
    const errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    const button=name=>page.getByRole('button',{name,exact:true});
    const label=name=>page.getByLabel(name,{exact:true});
    await page.goto('http://127.0.0.1:24110');
    await label('账号').fill(process.env.BOOTSTRAP_USERNAME);
    await label('密码').fill(process.env.BOOTSTRAP_PASSWORD);
    await button('登录').click();
    await button('数据开发与运维').click();
    await label('开发数据集').selectOption(await label('开发数据集').locator('option').filter({hasText:'UCI Online Retail II'}).first().getAttribute('value'));
    const name='交易复核'+Date.now();
    await label('业务日期').fill('2011-11-01');
    await page.getByPlaceholder('任务名称').fill(name);
    await label('任务 SQL').fill('SELECT count(*) AS total FROM retail_lines WHERE occurred_on=business_day');
    await button('解释当前 SQL').click();
    await expect(page.getByText('查看处理过程')).toBeVisible({timeout:45000});
    async function publish(minimum){
      await label('最低行数').fill(minimum);
      await button('保存新版本').click();
      await button('上线版本').click();
      await expect(button('执行或补数据')).toBeVisible();
    }
    await publish('2');
    await button('执行或补数据').click();
    const failure=page.locator('details').filter({hasText:name}).filter({hasText:'最低要求'}).first();
    await failure.waitFor();
    await publish('1');
    await failure.locator(':scope > summary').click();
    await failure.getByText('AI 排查').click();
    await failure.getByText('批准并使用上线版本重跑').click({timeout:45000});
    await expect(page.locator('details').filter({hasText:name}).filter({hasText:'重跑自'}).first()).toContainText('已完成',{timeout:30000});
    assert.deepEqual(errors,[]);
  } finally {
    await browser.close();
  }
});
