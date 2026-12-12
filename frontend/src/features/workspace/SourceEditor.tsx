import { useState } from 'react';
import type { Api, Dataset, Result } from '../../shared/api';
import { dateTime, errorText, Feedback, Panel, useData } from '../../shared/ui';
import { ResultView } from './QueryResult';
import { SqlAssistant } from './SqlAssistant';
import { Bars } from './AnswerTools';

export type Source = {
  name: string;
  asset: string;
  domain: string;
  process: string;
  description: string;
  columns: Record<string, string>;
  metrics: { id: string; name: string; description: string; unit?: string; aliases: string[] }[];
  semantics?: { terms: unknown[]; examples: unknown[]; enums: unknown[] };
};
type Output = Extract<Result, { kind: 'combined_query' }> & { elapsed: number; source: string };
export function SourceEditor(
  { api, datasets, initial }: { api: Api; datasets: Dataset[]; initial?: { datasetId: string; sql: string } },
) {
  const [selected, setSelected] = useState(initial?.datasetId ?? '');
  const dataset = datasets.find((item) => item.id === selected) ?? datasets.find((item) => item.active_batch);
  const catalog = useData<Source[]>(api, dataset ? '/sources/' + dataset.id : null);
  const scripts = useData<
    { id: string; dataset_id: string; name: string; query_text: string; created_at: string }[]
  >(api, '/sql/scripts');
  const history = useData<{ sql: string; elapsed_ms: number; row_count: number; created_at: string }[]>(
    api,
    dataset ? '/sql/history/' + dataset.id : null,
  );
  const [sql, setSql] = useState(initial?.sql ?? 'SELECT * FROM retail_lines LIMIT 100');
  const [title, setTitle] = useState('业务查询');
  const [board, setBoard] = useState('我的看板');
  const [question, setQuestion] = useState('');
  const [unit, setUnit] = useState('');
  const [result, setResult] = useState<{ data: Output; sql: string; datasetId: string }>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [chart, setChart] = useState(false);
  async function perform(action: string) {
    if (!dataset) return;
    setBusy(true);
    setMessage('');
    const body = { datasetId: dataset.id, sql };
    try {
      switch (action) {
        case '运行查询': {
          setResult(undefined);
          const data = await api<Output>('/sql/execute', { method: 'POST', body });
          setResult({ ...body, data });
          await history.refresh();
          break;
        }
        case '格式化':
          setSql((await import('sql-formatter')).format(sql, { language: 'postgresql' }));
          break;
        case '保存查询':
          await api('/sql/scripts', { method: 'POST', body: { ...body, name: title } });
          await scripts.refresh();
          setMessage('已保存查询');
          break;
        case '提交候选指标':
          await api('/admin/development/metrics/submit', {
            method: 'POST',
            body: { ...body, name: title, unit, definition: question },
          });
          setMessage('已提交，等待管理员审核');
          break;
        case '加入看板':
          await api('/sql/cards', {
            method: 'POST',
            body: { ...body, board, title, shared: false, chart: chart ? 'bars' : 'table' },
          });
          setMessage('已加入业务看板');
      }
    } catch (error) {
      setMessage(errorText(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="assistant-layout">
    <div className='source-layout'>
      <aside className='studio'>
        <select
          aria-label='数据源'
          value={dataset?.id ?? ''}
          onChange={(event) => {
            setSelected(event.target.value);
            setResult(undefined);
          }}
        >
          {datasets.filter((item) => item.active_batch).map((item) => (
            <option key={item.id} value={item.id}>{item.name}</option>
          ))}
        </select>
        <Feedback error={catalog.error || history.error || scripts.error} />
        {catalog.data?.map((item) => (
          <details key={item.name}>
            <summary>{item.domain} · {item.name}</summary>
            <p>{item.description}</p>
            <pre>{Object.entries(item.columns).map(([field,type])=>field+' '+type).join('\n')}</pre>
            <button className='secondary' onClick={() => setSql(`SELECT * FROM ${item.name} LIMIT 100`)}>
              预览查询
            </button>
          </details>
        ))}
        <details open>
          <summary>我的查询</summary>
          {scripts.data?.filter((item) => item.dataset_id === dataset?.id).map((item) => (
            <button
              className='item'
              key={item.id}
              onClick={() => {
                setSql(item.query_text);
                setTitle(item.name);
              }}
            >
              {item.name} · {dateTime(item.created_at)}
            </button>
          ))}
        </details>
        <details>
          <summary>最近运行</summary>
          {history.data?.map((item) => (
            <button
              className='item'
              key={item.created_at}
              onClick={() => setSql(item.sql)}
            >
              {dateTime(item.created_at)} · {item.row_count} 行 · {item.elapsed_ms} ms
            </button>
          ))}
        </details>
      </aside>
      <Panel title='PostgreSQL'>
        <div className='studio'>
          <input aria-label='查询名称' value={title} onChange={(event) => setTitle(event.target.value)} />
          <textarea
            className='mono'
            rows={10}
            aria-label='源表 SQL'
            readOnly={busy}
            value={sql}
            onChange={(event) => setSql(event.target.value)}
          />

          <div className='actions'>
            {['运行查询', '格式化', '保存查询'].map((action) => (
              <button
                key={action}
                className={action === '运行查询' ? 'primary' : 'secondary'}
                disabled={busy || !dataset}
                onClick={() => void perform(action)}
              >
                {action}
              </button>
            ))}
          </div>
          <p role='status'>{busy ? '正在处理…' : message}</p>
          <details>
            <summary>提交为候选指标</summary>
            <p>查询名称将作为指标名称，业务描述将作为统计口径。</p>
            <input placeholder='指标业务描述' value={question} onChange={event => setQuestion(event.target.value)} />
            <input placeholder='指标单位' value={unit} onChange={(event) => setUnit(event.target.value)} />
            <button
              className='secondary'
              disabled={!unit || !question || !title || busy}
              onClick={() => void perform('提交候选指标')}
            >
              提交候选指标
            </button>
          </details>
          {result && result.datasetId === dataset?.id && (
            <>
              <p>
                {result.data.source} · {result.data.elapsed} ms · {result.data.rows.length} 行{' '}
                {result.data.truncated && '（前 500 行）'}
              </p>
              <div className='actions'>
                <button className='secondary' onClick={() => setChart(!chart)}>
                  {chart ? '查看表格' : '查看图表'}
                </button>
                <input aria-label='看板名称' value={board} onChange={(event) => setBoard(event.target.value)} />
                <button
                  className='secondary'
                  disabled={busy || result.sql !== sql}
                  onClick={() => void perform('加入看板')}
                >
                  加入看板
                </button>
              </div>
              {chart ? <Bars table={result.data} /> : <ResultView result={result.data} />}
              <details>
                <summary>执行日志</summary>
                <pre>{result.sql}</pre>
              </details>
            </>
          )}
        </div>
      </Panel>
    </div>
    {dataset && <SqlAssistant key={dataset.id} api={api} datasetId={dataset.id} busy={busy} sql={sql}
      onApply={next => { setSql(next); setResult(undefined); setMessage('已应用修改，请运行查询查看结果。'); }}/>}
    </div>
  );
}
