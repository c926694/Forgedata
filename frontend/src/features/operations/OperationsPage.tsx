import { ArrowUpRight, ShieldCheck } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import type { Api, Audit, Dataset, Evaluation, Run } from '../../shared/api';
import { dateTime, errorText, Feedback, Panel, Status, useData } from '../../shared/ui';
import { Page, read } from '../../shared/ManagementPage';

export function Operations({ api, admin, datasets, inspect }: { api: Api; admin: boolean; datasets: Dataset[]; inspect: (id: string) => void }) {
  const [tab, setTab] = useState<'runs' | 'audit' | 'eval'>('runs');
  const runs = useData<Run[]>(api, tab === 'runs' ? '/runs' : null, 5000);
  const audit = useData<Audit[]>(api, tab === 'audit' ? '/admin/audit' : null, 8000);
  const evaluation = useData<Evaluation[]>(api, tab === 'eval' ? '/admin/evaluations' : null, 4000);
  const [saving, setSaving] = useState(false);
  const [reportId, setReportId] = useState('');
  const [error, setError] = useState<string>();
  const report = evaluation.data?.find((entry) => entry.id === reportId);
  const published = datasets.filter((dataset) => dataset.active_batch);
  const grafanaUrl = import.meta.env.VITE_GRAFANA_URL || 'http://localhost:24000';
  async function evaluate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const element = event.currentTarget;
    const form = new FormData(element);
    setError(undefined); setSaving(true);
    try {
      const result = await api<{ id: string }>('/admin/evaluations', { method: 'POST', body: {
        name: read(form, 'name'), datasetId: read(form, 'dataset'), cases: JSON.parse(read(form, 'cases')),
      } });
      await evaluation.refresh(); setReportId(result.id);
      element.reset();
    } catch (error) { setError(error instanceof SyntaxError ? '评测用例需要是有效的 JSON 数组' : errorText(error)); }
    finally { setSaving(false); }
  }
  return <Page title="运行与评测" description="查看执行记录、查询审计及固定数据批次的回归报告。">
    <div className="page-tabs" aria-label="运行页面">
      <button aria-pressed={tab === 'runs'} onClick={() => setTab('runs')}>运行记录</button>
      {admin && <><button aria-pressed={tab === 'audit'} onClick={() => setTab('audit')}>查询审计</button>
        <button aria-pressed={tab === 'eval'} onClick={() => setTab('eval')}>回归评测</button>
        <a href={grafanaUrl} target="_blank" rel="noreferrer">Grafana <ArrowUpRight size={14} /></a></>}
    </div>
    {tab === 'runs' && <Panel title="最近运行">
      <Feedback error={runs.error} loading={runs.loading} />
      {!runs.loading && !runs.data?.length && <p className="empty">暂无运行记录</p>}
      <div className="item-list">{runs.data?.map((run) => <button className="item item-button" key={run.id} onClick={() => inspect(run.id)}>
        <div><strong>{run.question}</strong><small>{dateTime(run.created_at)} · {run.id.slice(0, 8)}</small></div><Status value={run.status} />
      </button>)}</div>
    </Panel>}
    {admin && tab === 'audit' && <Panel title="查询审计">
      <Feedback error={audit.error} loading={audit.loading} />
      <div className="table-scroll"><table><thead><tr><th>指标</th><th>决定</th><th>行数</th><th>耗时</th><th>时间</th><th>执行详情</th></tr></thead>
        <tbody>{audit.data?.map((row) => <tr key={row.id}>
          <td><button className="text-button mono" onClick={() => inspect(row.run_id)}>{row.metric_id} {row.metric_version ? `v${row.metric_version}` : ''}</button></td>
          <td><span className="chip mono">{row.decision}</span></td><td>{row.row_count ?? '—'}</td><td>{row.elapsed_ms} ms</td><td>{dateTime(row.created_at)}</td>
          <td>{row.statement ? <details><summary>查询语句</summary>
            <p className="muted">授权门店 {row.stores?.join('、') ?? '当前数据集全部门店'}</p><pre>{row.statement}</pre>
          </details> : '—'}</td>
        </tr>)}</tbody>
      </table></div>
      {!audit.loading && !audit.data?.length && <p className="empty">暂无审计记录</p>}
    </Panel>}
    {admin && tab === 'eval' && <>
      <Panel title="提交评测"><Feedback error={error} />
        <form className="form-grid" onSubmit={(event) => { void evaluate(event); }}>
          <label>评测名称<input name="name" required maxLength={160} /></label>
          <label>数据集<select name="dataset" required>{!published.length && <option value="">没有已发布数据</option>}{published.map((dataset) => <option key={dataset.id} value={dataset.id}>{dataset.name}</option>)}</select></label>
          <label className="span-full">用例 JSON<textarea className="mono" rows={5} name="cases" required placeholder={'[{"name":"口径解释","turns":[{"question":"解释指标口径","expected":{"status":"succeeded","intent":"explain_metric"}}]}]'} /></label>
          <button className="primary" disabled={saving || !published.length}>执行评测</button>
        </form>
      </Panel>
      <Panel title="评测任务">
        <Feedback error={evaluation.error} loading={evaluation.loading} />
        {!evaluation.loading && !evaluation.data?.length && <p className="empty">暂无评测任务</p>}
        <div className="item-list">{evaluation.data?.map((entry) => <button className="item item-button" key={entry.id} onClick={() => setReportId(entry.id)}>
          <div><strong>{entry.name}</strong><small>{dateTime(entry.created_at)}{entry.error && ` · ${entry.error}`}</small></div><Status value={entry.status} />
        </button>)}</div>
      </Panel>
      {report?.report && <Panel title={report.name} action={<span className="chip">{report.report.model}</span>}>
        <div className="report-grid">{report.report.profiles.map((profile) => <div className="report-card" key={profile.name}>
          <strong>{({ baseline: '基准', memory_disabled: '关闭记忆', cache_warmup: '缓存填充', cache_enabled: '启用缓存' })[profile.name] ?? profile.name}</strong>
          <div className="report-number">{profile.passed} / {profile.total}</div>
          <p className="muted">P95 {profile.p95Ms} ms · 数据库查询 {profile.databaseQueries} · 缓存命中 {profile.cacheHits}</p>
          {profile.tokens !== undefined && <p className="muted">Token {profile.tokens} · 审核退回 {profile.rejected} 次 · 修正后结果匹配 {profile.repaired} 轮</p>}
          <details><summary>检查结果</summary>{Object.entries(profile.checks).map(([key, check]) =>
            <div className="item compact" key={key}><span>{key}</span><span>{check.passed} / {check.total}</span></div>)}
            {profile.turns.filter((turn) => Object.values(turn.checks).some((ok) => !ok)).map((turn) =>
              <button key={turn.runId} className="text-button" onClick={() => inspect(turn.runId)}><ShieldCheck size={14} />{turn.name} · 查看失败运行</button>)}
          </details>
        </div>)}</div>
      </Panel>}
    </>}
  </Page>;
}
