import { useState } from 'react';
import { diffLines } from 'diff';
import type { Api, Dataset, Result } from '../../shared/api';
import { dateTime, errorText, Feedback, Panel, Status, useData } from '../../shared/ui';
import { Page } from '../../shared/ManagementPage';
import type { Source } from '../workspace/SourceEditor';
import { SqlAssistant } from '../workspace/SqlAssistant';
import { ResultView } from '../workspace/QueryResult';

type Job = {
  id: string;
  name: string;
  layer: string;
  sql_text: string;
  inputs: string[];
  outputs?: { name: string; type: string; enums?: string[] }[];
  parent_id: string | null;
  previous_id: string | null;
  schedule_hour: number | null;
  min_rows: number;
  state: string;
  created_at: string;
};
type Attempt = {
  id: string;
  job_id: string;
  business_day: string;
  state: string;
  started_at: string;
  finished_at: string;
  seconds: string;
  result?: Extract<Result, { kind: 'combined_query' }>;
  error?: string;
  proposal?: string;
  reviewer?: string;
  retry_of?: string;
};
type Candidate = {
  id: string;
  name: string;
  source: string;
  unit: string;
  definition: string;
  sql_text: string;
  state: string;
};
type Asset = {
  name: string;
  owner: string;
  bytes: string;
  batch: string;
  partition_key: string | null;
  partitions: { name: string; bytes: string }[];
  fields: { attname: string; description: string; type: string; attnotnull: boolean }[];
};
type Report = {
  jobs: Job[];
  attempts: Attempt[];
  catalog: Source[];
  usage: Record<string, string>;
  candidates: Candidate[];
};

export function Development({ api, datasets, assets }: { api: Api; datasets: Dataset[]; assets: boolean }) {
  const [selected, setSelected] = useState('');
  const dataset = datasets.find((item) => item.id === selected) ?? datasets.find((item) => item.active_batch);
  return (
    <Page
      title={assets ? '元数据与语义层' : '数据开发与运维'}
      description={assets
        ? '查看业务定义、来源字段、任务和近 30 天查询次数。'
        : '管理脚本版本、调度依赖和按业务日期生成的结果。'}
    >
      <select
        aria-label='开发数据集'
        value={dataset?.id ?? ''}
        onChange={(event) => setSelected(event.target.value)}
      >
        {datasets.filter((item) => item.active_batch).map((item) => (
          <option key={item.id} value={item.id}>{item.name}</option>
        ))}
      </select>
      {dataset && <Project key={dataset.id} api={api} datasetId={dataset.id} assets={assets} />}
    </Page>
  );
}
function Project({ api, datasetId, assets }: { api: Api; datasetId: string; assets: boolean }) {
  const report = useData<Report>(api, '/admin/development/' + datasetId, assets ? undefined : 5000);
  const physical = useData<Asset[]>(api, assets ? '/admin/development/' + datasetId + '/assets' : null);
  const [day, setDay] = useState(new Date(Date.now() - 86400000).toISOString().slice(0, 10));
  const [version, setVersion] = useState('');
  const [sql, setSql] = useState(
    'SELECT country, sum(quantity) AS units FROM retail_lines WHERE occurred_on = business_day AND quantity > 0 GROUP BY country',
  );
  const [message, setMessage] = useState('');
  const [search, setSearch] = useState('');
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState<Result>();
  if (!report.data) return <Feedback loading={report.loading} error={report.error} />;
  const { jobs, attempts, catalog, usage } = report.data;
  const current = jobs.find((job) => job.id === version);
  const online = jobs.filter((job) => job.state === 'live');
  const daily = attempts.filter((item) => item.business_day === day);
  const active = daily.filter((item) => item.state === 'succeeded');
  const previous = jobs.find((job) => job.id === current?.previous_id);
  async function submit(action: string, body: object) {
    setBusy(true);
    setMessage('');
    try {
      const response = await api<{ id: string; sql: string }>('/admin/development/' + action, {
        method: 'POST',
        body,
      });
      await report.refresh();
      if (action === 'save') setVersion(response.id);
      setMessage('操作已完成');
    } catch (error) {
      setMessage(errorText(error));
    } finally {
      setBusy(false);
    }
  }
  if (assets) {
    return (
      <>
        <Feedback error={physical.error} loading={physical.loading} />
        {report.data.candidates.length > 0 && (
          <Panel title='指标审核'>
            {report.data.candidates.map((item) => (
              <details className='studio' key={item.id}>
                <summary>{item.name} · {item.unit} · {item.source} · {item.state}</summary>
                <p>{item.definition}</p>
                <pre>{item.sql_text}</pre>
                {item.state === 'pending' && (
                  <>
                    <button
                      className='primary'
                      disabled={busy}
                      onClick={() => void submit('metrics/review', { id: item.id, state: 'published' })}
                    >
                      审核发布
                    </button>
                    <button
                      className='secondary'
                      disabled={busy}
                      onClick={() => void submit('metrics/review', { id: item.id, state: 'returned' })}
                    >
                      退回
                    </button>
                  </>
                )}
                {item.state === 'published' && (
                  <button
                    className='secondary'
                    onClick={() => void submit('metrics/review', { id: item.id, state: 'disabled' })}
                  >
                    停用指标
                  </button>
                )}
              </details>
            ))}
          </Panel>
        )}
        <input
          placeholder='搜索业务域、表、指标、代码或同义词'
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
        {catalog.filter((item) => JSON.stringify(item).toLowerCase().includes(search.toLowerCase())).map((item) => (
          <Panel key={item.name} title={`${item.domain} / ${item.process} · ${item.asset}`}>
            <div className='studio'>
              <p>{item.description}</p>
              {physical.data?.filter((asset) => asset.name === item.name).map((asset) => (
                <div key={asset.name}>
                  <p>来源 {asset.batch} · 所有者 {asset.owner} · {(Number(asset.bytes) / 1048576).toFixed(2)} MB</p>
                  <details>
                    <summary>字段与类型 · {asset.fields.length}</summary>
                    <div className='table-scroll'>
                      <table>
                        <thead>
                          <tr>
                            <th>字段</th>
                            <th>类型</th>
                            <th>说明</th>
                          </tr>
                        </thead>
                        <tbody>
                          {asset.fields.map((field) => (
                            <tr key={field.attname}>
                              <td>{field.attname}</td>
                              <td>{field.type}</td>
                              <td>{field.description}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                    <pre>{`CREATE TABLE ${item.asset} (\n${asset.fields.map(field=>`  ${field.attname} ${field.type}${field.attnotnull?' NOT NULL':''}`).join(',\n')}\n)`}</pre>
                  </details>
                  <details>
                    <summary>物理分区 · {asset.partitions.length}</summary>
                    <p>{asset.partition_key ?? '普通表'}</p>
                    {asset.partitions.map((part) => <p key={part.name}>{part.name} · {part.bytes} 字节</p>)}
                  </details>
                </div>
              ))}
              {online.filter((job) => job.inputs.includes(item.name)).map((job) => {
                const prior = jobs.find((row) => row.name === job.name && row.state === 'archived');
                const fields = job.outputs ?? [];
                const removed = prior?.outputs?.filter((field) =>
                  !fields.some((entry) => entry.name === field.name)
                ) ?? [];
                return (
                  <details key={job.id}>
                    <summary>下游任务 · {job.layer} / {job.name} · {dateTime(job.created_at)}</summary>
                    <p>
                      版本 {job.id} · 后续任务 {online.filter((row) =>
                        row.parent_id === job.id
                      ).map((row) => row.name).join('、') || '无'}
                    </p>
                    {fields.map((field) => {
                      const before = prior?.outputs?.find((entry) => entry.name === field.name);
                      return (
                        <p key={field.name}>
                          {field.name} · {field.type}
                          {field.enums?.join('、')}
                          {prior && !before && '（新增）'}
                          {before && JSON.stringify(before) !== JSON.stringify(field) &&
                            `（上一版 ${before.type} ${before.enums?.join('、') ?? ''}）`}
                        </p>
                      );
                    })}
                    {removed.map((field) => <p key={field.name}>已移除 {field.name}</p>)}
                    <pre>{job.sql_text}</pre>
                  </details>
                );
              })}
              {item.semantics && (
                <details>
                  <summary>术语、枚举与示例问答</summary>
                  <pre>{JSON.stringify(item.semantics,null,2)}</pre>
                </details>
              )}
              {item.metrics.map((metric) => (
                <details key={metric.id}>
                  <summary>{metric.name} · {metric.id} · {metric.unit}近 30 天 {usage[metric.id] ?? 0} 次</summary>
                  <p>{metric.description}</p>
                  <p>{metric.aliases.join('、')}</p>
                </details>
              ))}
              <button
                className='secondary'
                onClick={() =>
                  api<Result>('/sql/execute', {
                    method: 'POST',
                    body: { datasetId, sql: `SELECT * FROM ${item.name} LIMIT 10` },
                  }).then(setPreview).catch((error) => setMessage(errorText(error)))}
              >
                查看样本
              </button>
              {preview && 'source' in preview && preview.source === item.name && <ResultView result={preview} />}
            </div>
          </Panel>
        ))}
        <p role='status'>{message}</p>
      </>
    );
  }
  return (
    <>
      <div className='actions'>
        <label>
          业务日期<input type='date' value={day} onChange={(event) => setDay(event.target.value)} />
        </label>
        <select
          aria-label='开发版本'
          value={version}
          onChange={(event) => {
            const job = jobs.find((item) => item.id === event.target.value);
            setVersion(event.target.value);
            setSql(job?.sql_text ?? '');
          }}
        >
          <option value=''>新建任务</option>
          {jobs.map((job) => (
            <option key={job.id} value={job.id}>
              {job.layer} / {job.name} · {job.state} · {dateTime(job.created_at)}
            </option>
          ))}
        </select>
      </div>
      <div className="assistant-layout">
      <Panel title='任务脚本'>
        <form
          className='studio'
          key={version}
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            void submit('save', {
              datasetId,
              sql,
              name: form.get('name'),
              layer: form.get('layer'),
              parent: form.get('parent') || undefined,
              hour: form.get('hour') === '' ? undefined : Number(form.get('hour')),
              minRows: Number(form.get('minRows')),
            });
          }}
        >
          <div className='actions'>
            <input required name='name' placeholder='任务名称' defaultValue={current?.name} />
            <input required name='layer' aria-label='数据分层' defaultValue={current?.layer ?? 'ADS'} />
            <select name='parent' aria-label='上游任务' defaultValue={current?.parent_id ?? ''}>
              <option value=''>无上游任务</option>
              {online.map((job) => <option key={job.id} value={job.id}>{job.name}</option>)}
            </select>
            <label>
              每日执行小时（上海时间）<input
                type='number'
                name='hour'
                min={0}
                max={23}
                placeholder='手动执行'
                defaultValue={current?.schedule_hour ?? ''}
              />
            </label>
            <label>
              最低行数<input
                type='number'
                name='minRows'
                min={0}
                max={500}
                required
                defaultValue={current?.min_rows ?? 1}
              />
            </label>
          </div>
          <p>使用 business_day 引用业务日期。每日调度计算前一天的数据。</p>
          <textarea rows={7} aria-label='任务 SQL' value={sql} onChange={(event) => setSql(event.target.value)} />
          <div className='actions'>
            <button className='primary' disabled={busy}>保存新版本</button>
            {current?.state === 'draft' && (
              <button
                className='secondary'
                type='button'
                disabled={busy || sql !== current.sql_text}
                onClick={() => void submit('action', { action: 'publish', id: version, day })}
              >
                上线版本
              </button>
            )}
            {current?.state === 'live' && (
              <button
                className='secondary'
                type='button'
                disabled={busy || sql !== current.sql_text}
                onClick={() => void submit('action', { action: 'run', id: version, day })}
              >
                执行或补数据
              </button>
            )}
          </div>
          {current && (
            <details>
              <summary>版本差异</summary>
              <pre>{diffLines(sql===current.sql_text ? previous?.sql_text ?? '' : current.sql_text,sql).map((part,index)=>
          part.added?<ins key={index}>{part.value}</ins>:part.removed?<del key={index}>{part.value}</del>:part.value)}</pre>
            </details>
          )}
        </form>
      </Panel>
      <SqlAssistant key={version + day} api={api} datasetId={datasetId} day={day} sql={sql} busy={busy}
        onApply={next => { setSql(next); setMessage('已应用修改，尚未保存版本。'); }}/>
      </div>
      <p role='status'>{busy ? '处理中…' : message}</p>
      <Panel title={`当日产出 · 成功 ${active.length} / ${daily.length} 次`}>
        <div className='studio'>
          {[...new Set(online.map((job) => job.layer))].map((layer) => {
            const group = online.filter((job) => job.layer === layer);
            return (
              <p key={layer}>
                {layer}完成 {group.filter((job) => active.some((item) => item.job_id === job.id)).length} /{' '}
                {group.length} 个任务
              </p>
            );
          })}
          {online.map((job) => (
            <p key={job.id}>
              {jobs.find((item) => item.id === job.parent_id)?.name ?? job.inputs.join('、')} → {job.name} ·{' '}
              {job.schedule_hour === null ? '手动' : `每日 ${job.schedule_hour} 时`}
            </p>
          ))}
          {daily.slice().sort((a, b) => Number(b.seconds) - Number(a.seconds)).map((item) => {
            const job = jobs.find((job) => job.id === item.job_id)!;
            const latest = online.find((row) => row.name === job.name);
            const history = attempts.filter((row) =>
              row.job_id === job.id && row.state === 'succeeded' && row.id !== item.id
            );
            return (
              <details key={item.id}>
                <summary>
                  {job.name} · <Status value={item.state} /> · {item.seconds ?? '—'} 秒 ·{' '}
                  {dateTime(item.started_at)}
                </summary>
                <p>版本 {job.id} · 实例 {item.id} {item.retry_of && `重跑自 ${item.retry_of}`}</p>
                {history.length > 0 && (
                  <p>
                    历史平均耗时{' '}
                    {(history.reduce((sum, row) => sum + Number(row.seconds), 0) / history.length).toFixed(2)} 秒
                  </p>
                )}
                {item.error && <p role='alert'>{item.error}</p>}
                {item.proposal && <p>{item.proposal}</p>}
                {item.state === 'failed' && !item.reviewer && latest && (
                  <div className='actions'>
                    {(item.proposal ? ['approve', 'return'] : ['diagnose']).map((action) => (
                      <button
                        key={action}
                        disabled={busy}
                        className='secondary'
                        onClick={() => void submit('action', { action, id: latest.id, day, attempt: item.id })}
                      >
                        {action === 'approve'
                          ? '批准并使用上线版本重跑'
                          : action === 'return'
                          ? '退回方案'
                          : 'AI 排查'}
                      </button>
                    ))}
                  </div>
                )}
                {item.result && <ResultView result={item.result} />}
              </details>
            );
          })}
          <details>
            <summary>最近七个业务日的产出时间</summary>
            {[...new Set(attempts.map((item) => item.business_day))].sort().reverse().slice(0, 7).map((date) => (
              <p key={date}>
                {date} · {dateTime(
                  attempts.filter((item) =>
                    item.business_day === date && item.state === 'succeeded'
                  ).map((item) => item.finished_at).sort().at(-1),
                )}
              </p>
            ))}
          </details>
        </div>
      </Panel>
    </>
  );
}
