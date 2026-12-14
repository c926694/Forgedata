import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { execFile } from 'node:child_process';
import { openSync } from 'node:fs';
import { promisify } from 'node:util';
import { setTimeout as wait } from 'node:timers/promises';
import { test } from 'node:test';

const command = promisify(execFile);
const grafana = process.env.TEST_GRAFANA_URL ?? 'http://127.0.0.1:24000';
const apiUrl = process.env.TEST_BASE_URL ?? 'http://127.0.0.1:24100';
const workerMetricsUrl = process.env.TEST_WORKER_METRICS_URL ?? 'http://127.0.0.1:24101/metrics';
const grafanaPassword = process.env.GRAFANA_ADMIN_PASSWORD;
const auth = 'Basic ' + Buffer.from('admin:' + grafanaPassword).toString('base64');

const expectedRules = [
  '服务采集不可用',
  '问数失败率升高',
  '问数延迟升高',
  '分析数据更新超时',
  '后台任务等待过久',
];

async function fetchRules() {
  const response = await fetch(grafana + '/api/prometheus/grafana/api/v1/rules', {
    headers: { Authorization: auth },
  });
  assert.equal(response.status, 200);
  const data = await response.json();
  return data.data.groups.flatMap((group) => group.rules);
}

async function alertState(name) {
  const rules = await fetchRules();
  const rule = rules.find((row) => row.name === name);
  assert.ok(rule, `未找到告警规则: ${name}`);
  assert.equal(rule.health, 'ok', `${name} 状态异常: ${JSON.stringify(rule)}`);
  return rule.state;
}

async function expectState(name, expected, duration) {
  const until = Date.now() + duration;
  let state = '';
  do {
    state = await alertState(name);
    if (state === expected) return;
    await wait(8000);
  } while (Date.now() < until);
  assert.equal(state, expected);
}

async function workerPids() {
  try {
    const { stdout } = await command('lsof', ['-t', '-i', ':24101', '-sTCP:LISTEN']);
    return stdout.trim().split('\n').filter(Boolean);
  } catch {
    return [];
  }
}

function startWorker() {
  const logFd = openSync('.local/worker-monitoring.log', 'a');
  const child = spawn('../.local/worker', [], {
    cwd: 'backend',
    detached: true,
    stdio: ['ignore', logFd, logFd],
  });
  child.unref();
}

test('Prometheus 指标暴露、Grafana 告警加载与 Worker 故障触发恢复', { timeout: 300000 }, async () => {
  assert.ok(grafanaPassword, '请设置 GRAFANA_ADMIN_PASSWORD');

  const apiMetrics = await (await fetch(apiUrl + '/metrics')).text();
  assert.ok(apiMetrics.includes('forgedata_runs_total') || apiMetrics.includes('go_goroutines'));
  const workerMetrics = await (await fetch(workerMetricsUrl)).text();
  for (const metric of [
    'forgedata_last_publication_timestamp_seconds',
    'forgedata_queued_jobs',
    'forgedata_oldest_job_wait_seconds',
  ]) {
    assert.ok(workerMetrics.includes(metric), `Worker 缺少指标 ${metric}`);
  }

  const rules = await fetchRules();
  for (const name of expectedRules) {
    const rule = rules.find((item) => item.name === name);
    assert.ok(rule, `Grafana 缺少告警规则 ${name}`);
    assert.equal(rule.health, 'ok', `${name} 规则健康异常`);
  }

  await expectState('服务采集不可用', 'inactive', 45000);

  const pids = await workerPids();
  assert.ok(pids.length > 0, '未找到运行中的 worker 进程');
  for (const pid of pids) {
    process.kill(Number(pid), 'SIGTERM');
  }
  try {
    await expectState('服务采集不可用', 'firing', 150000);
  } finally {
    if ((await workerPids()).length === 0) {
      startWorker();
    }
  }
  await expectState('服务采集不可用', 'inactive', 100000);
});
