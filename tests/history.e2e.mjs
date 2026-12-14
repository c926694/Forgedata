import { createParser } from 'eventsource-parser';
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { test } from 'node:test';

const base = process.env.TEST_BASE_URL ?? 'http://127.0.0.1:24100';

async function request(path, token, method = 'GET', body) {
  const response = await fetch(base + '/api' + path, {
    method,
    headers: { 'Content-Type': 'application/json', Origin: base, ...token },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  assert.ok(response.ok, `${path}: ${response.status} ${!response.ok ? await response.text() : ''}`);
  return response;
}

async function login(credentials) {
  const response = await request('/login', {}, 'POST', credentials);
  const user = await response.json();
  return {
    Cookie: response.headers.get('set-cookie').split(';')[0],
    'X-Tenant-ID': user.memberships[0].tenant_id,
  };
}

const json = async (...args) => (await request(...args)).json();
const newConversation = async (token) => (await json('/conversations', token, 'POST', {})).id;

function parseResultEvent(sseText) {
  let result;
  createParser({ onEvent(event) {
    if (event.event === 'result') result = JSON.parse(event.data);
  } }).feed(sseText);
  return result;
}

test('历史结果回看、逐项重算、跨会话边界、部分列回看、默认条件提议与授权隔离', { timeout: 240000 }, async () => {
  const admin = await login({ username: process.env.BOOTSTRAP_USERNAME, password: process.env.BOOTSTRAP_PASSWORD });
  const datasets = await json('/datasets', admin);
  const dataset = datasets.find(({ name, active_batch }) => active_batch && name.startsWith('UCI Online Retail'));
  assert.ok(dataset, '需要已发布的 UCI Online Retail 数据集');

  const credentials = { username: 'history-go-' + randomUUID().slice(0, 8), password: randomUUID() };
  const { id: accountId } = await json('/admin/members', admin, 'POST', {
    ...credentials, displayName: '历史查询验收', role: 'analyst', grants: { [dataset.id]: [] },
  });

  try {
    const user = await login(credentials);
    const conversationId = await newConversation(user);

    async function ask(question, conversation = conversationId) {
      const response = await request('/query', user, 'POST', {
        question, datasetId: dataset.id, conversationId: conversation,
      });
      const result = parseResultEvent(await response.text());
      assert.ok(result, question);
      return result;
    }

    const metrics = await ask('列出当前数据集可以查询的全部指标。');
    assert.equal(metrics.payload?.kind, 'metric_list', metrics.message);
    assert.ok(metrics.payload.metrics.some(m => m.id === 'units'));
    const comparison = await ask('比较全部历史销量，法国为本期，日本为对照，计算销量差额和变化率。');
    assert.equal(comparison.payload?.kind, 'metric_comparison', comparison.message);
    assert.equal(comparison.payload.current.value, 275288);
    assert.equal(comparison.payload.baseline.value, 33327);
    assert.equal(comparison.payload.difference, 241961);
    const nov = await ask('仅查询法国2011年11月销量，返回一列合计。');
    const dec = await ask('仅查询法国2011年12月销量，返回一列合计。');
    assert.equal(nov.status, 'succeeded', nov.message);
    assert.equal(dec.status, 'succeeded', dec.message);
    const expected = new Map([nov, dec].map((run) => [run.id, run.payload.rows]));

    async function assertHistory(run) {
      assert.equal(run.status, 'succeeded', run.message);
      assert.equal(run.payload?.kind, 'historical_results', run.message);
      assert.equal(run.payload.recalculated, false);
      assert.equal(run.payload.items.length, 2);
      assert.deepEqual(new Set(run.payload.items.map(({ source }) => source.runId)), new Set(expected.keys()));
      for (const { source, result } of run.payload.items) {
        assert.deepEqual(result.rows, expected.get(source.runId));
      }
      const detail = await json('/runs/' + run.id, user);
      assert.equal(detail.events.find(({ stage }) => stage === 'analysis_result')?.detail.action, 'show_history');
      assert.ok(!detail.events.some(({ stage }) => stage === 'exploration_result'));
    }

    await assertHistory(await ask('回看前面查过的法国2011年11月和12月销量，把这两项并排列出来，不要重算。'));

    const replay = await ask('把这两项都换成日本，分别重新计算。');
    assert.equal(replay.status, 'succeeded', replay.message);
    assert.equal(replay.payload?.kind, 'historical_results');
    assert.equal(replay.payload.recalculated, true);
    assert.equal(replay.payload.items.length, 2);
    const replayDetail = await json('/runs/' + replay.id, user);
    assert.equal(replayDetail.events.find(({ stage }) => stage === 'analysis_result')?.detail.action, 'rerun_history');

    // 插入 7 条普通对话，使原查询超出最近 6 条消息窗口。
    for (let i = 0; i < 7; i++) {
      assert.equal((await ask('你好')).status, 'succeeded');
    }
    await assertHistory(await ask('回看前面查过的法国2011年11月和12月销量，把这两项并排列出来，不要重算。'));

    const different = await newConversation(user);
    const blocked = await ask('回看刚才查过的法国2011年11月和12月销量，把这两项并排列出来。', different);
    assert.equal(blocked.status, 'clarification', blocked.message);
    await assertHistory(await ask('请从另一个会话找出之前查过的法国2011年11月和12月销量，两项并排列出，不要重算。', different));

    const multi = await ask('仅查询法国2011年11月的销量和订单量，返回两列。');
    assert.equal(multi.status, 'succeeded', multi.message);
    assert.equal(multi.payload?.kind, 'combined_query');
    const partial = await ask('只展示刚才那次查询里的订单量这一列，不要重算。');
    assert.equal(partial.status, 'succeeded', partial.message);
    assert.equal(partial.payload?.kind, 'historical_results');
    assert.equal(partial.payload.items.length, 1);
    assert.equal(partial.payload.items[0].source.runId, multi.id);
    assert.equal(partial.payload.items[0].result.columns.length, 1);

    const proposal = await ask('以后默认帮我只查法国。');
    assert.equal(proposal.status, 'succeeded', proposal.message);
    assert.equal(proposal.payload?.kind, 'preference_proposal');
    assert.equal(proposal.payload.datasetId, dataset.id);
    assert.equal(proposal.payload.name, 'country');
    assert.equal(proposal.payload.value, 'France');
    assert.deepEqual(await json('/preferences', user), []);
    await request('/preferences', user, 'PUT', {
      datasetId: proposal.payload.datasetId, name: proposal.payload.name, value: proposal.payload.value,
    });
    const savedPrefs = await json('/preferences', user);
    assert.equal(savedPrefs.length, 1);
    await request(`/preferences/${dataset.id}/country`, user, 'DELETE');

    await request('/admin/members/' + accountId, admin, 'PATCH', {
      role: 'analyst', grants: { [dataset.id]: ['France'] },
    });
    const revoked = await ask('回看前面查过的法国2011年11月和12月销量，把这两项并排列出来。');
    assert.equal(revoked.status, 'clarification', revoked.message);
    assert.equal(revoked.payload, undefined);
    const countries = await ask('列出我有权查看的全部国家取值，第一页。');
    assert.equal(countries.payload?.kind, 'dimension_list', countries.message);
    assert.deepEqual(countries.payload.values, ['France']);
    const oldRun = await fetch(base + '/api/runs/' + dec.id, { headers: user });
    assert.equal(oldRun.status, 404);
    const ownResults = await json('/sql/results', user);
    assert.ok(!ownResults.some(({ id }) => id === nov.id || id === dec.id));
  } finally {
    await request('/admin/members/' + accountId, admin, 'DELETE');
  }
});
