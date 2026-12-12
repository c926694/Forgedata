import { useState } from 'react';
import type { Api, Dataset, Result, Run } from '../../shared/api';
import { SourceEditor } from './SourceEditor';
import { dateTime, errorText, Feedback, useData } from '../../shared/ui';
import { ResultView } from './QueryResult';
import { TrendChart } from './ResultCharts';
import { Page } from '../../shared/ManagementPage';

type Step = {
  id: string;
  decision: string;
  metric_id: string;
  metric_version: number;
  batch_id: string;
  row_count: number;
  elapsed_ms: number;
  statement: string;
  evidence?: {
    sql?: string;
    editorSql?: string;
    description: string;
    formula: string;
    plan: unknown;
    parameters: unknown[];
    template: string;
    sample: unknown[];
  };
};
type Evidence = { steps: Step[]; feedback?: { rating: number; reason: string } };
type Table = Extract<Result, { kind: 'query' | 'combined_query' }>;
function tables(result: Result): Table[] {
  switch (result.kind) {
    case 'query':
    case 'combined_query':
      return [result];
    case 'query_tables':
      return result.tables;
    case 'answer_sections':
      return result.sections.flatMap(tables);
    case 'historical_results':
      return result.items.map((item) => item.result);
    case 'query_group':
      return result.results;
    default:
      return [];
  }
}
export function Bars({ table }: { table: Table }) {
  const values = table.columns.filter((column) => !table.plan?.dimensions.includes(column.key));
  const [selected, setSelected] = useState('');
  const metric = values.find((item) => item.key === selected) ?? values[0];
  if (!metric) return null;
  const points = table.rows.map((row) => ({
    label: table.plan?.dimensions.map((field) => row[field]).join(' / ') || metric.label,
    value: row[metric.key],
  }))
    .filter((point) => point.value != null && Number.isFinite(Number(point.value))).sort((left, right) =>
      Number(right.value) - Number(left.value)
    );
  const scale = Math.max(1, ...points.map((item) => Math.abs(Number(item.value))));
  return (
    <section className='result-card bars'>
      <h3>{metric.label} · 可见结果排名</h3>
      {values.length > 1 && (
        <select
          aria-label='排名指标'
          value={metric.key}
          onChange={(event) => setSelected(event.target.value)}
        >
          {values.map((item) => <option key={item.key} value={item.key}>{item.label}</option>)}
        </select>
      )}
      {points.map(({ label, value }, index) => (
        <div className='rank' key={index} title={label + ' · ' + value}>
          <span>{label}</span>
          <meter min={0} max={scale} value={Math.abs(Number(value))} />
          <b>{value}</b>
        </div>
      ))}
      {!points.length && <p>没有可绘制的数值</p>}
    </section>
  );
}
type Script = { name: string; id: string; dataset_id?: string; query_text: string; created_at: string };
function SqlEditor({ api, table, embedded = true }: { api: Api; table: Table; embedded?: boolean }) {
  const scripts = useData<Script[]>(api, '/sql/scripts');
  const [sql, setSql] = useState('SELECT * FROM results LIMIT 100');
  const [title, setTitle] = useState('结果分析');
  const [question, setQuestion] = useState('');
  const [message, setMessage] = useState('');
  const [history, setHistory] = useState<string[]>([]);
  const [output, setOutput] = useState<Table>();
  const columns = table.columns.map((column) => column.key);
  async function perform(action: string) {
    try {
      setMessage('处理中…');
      if (action === '保存版本') {
        await api('/sql/scripts', { method: 'POST', body: { name: title, sql } });
        await scripts.refresh();
        setMessage('已保存');
        return;
      }
      if (action === '格式化') {
        setSql((await import('sql-formatter')).format(sql, { language: 'sqlite' }));
        setMessage('');
        return;
      }
      if (action === 'AI 编写') {
        setSql((await api<{ sql: string }>('/sql/suggest', { method: 'POST', body: { columns, question } })).sql);
        setMessage('请核对后运行');
        return;
      }
      setOutput(undefined);
      const start = performance.now();
      const worker = new Worker(new URL('./result-sql.worker.ts', import.meta.url), { type: 'module' });
      const timer = setTimeout(() => {
        worker.terminate();
        setMessage('查询超时');
      }, 10000);
      worker.onerror = () => {
        clearTimeout(timer);
        worker.terminate();
        setMessage('无法启动查询引擎');
      };
      worker.onmessage = ({ data }) => {
        clearTimeout(timer);
        worker.terminate();
        if (data.error) {
          setMessage(data.error);
          return;
        }
        setHistory((old) => [sql, ...old].slice(0, 20));
        setMessage(data.values.length + ' 行 · ' + Math.round(performance.now() - start) + ' ms');
        setOutput({
          kind: 'combined_query',
          metrics: [],
          columns: data.columns.map((label: string, index: number) => ({ key: String(index), label })),
          rows: data.values.map((row: unknown[]) => ({ ...row })),
          truncated: false,
        });
      };
      worker.postMessage({ columns, rows: table.rows, sql });
    } catch (error) {
      setMessage(errorText(error));
    }
  }
  return (
    <section className='result-card studio'>
      {embedded && <h3>SQL 工作台</h3>}
      <p>SQLite 表 results 仅包含当前可见的 {table.rows.length} 行。字段 {columns.join('、')}</p>
      <input aria-label='脚本名称' value={title} onChange={(event) => setTitle(event.target.value)} />
      <select
        aria-label='脚本版本'
        value=''
        onChange={(event) => {
          const script = scripts.data?.find((item) => item.id === event.target.value);
          if (script) {
            setSql(script.query_text);
            setTitle(script.name);
          }
        }}
      >
        <option value=''>打开已保存版本</option>
        {scripts.data?.filter(item=>!item.dataset_id).map((script) => (
          <option key={script.id} value={script.id}>{script.name} · {dateTime(script.created_at)}</option>
        ))}
      </select>
      <input
        placeholder='描述要对结果执行的统计'
        value={question}
        onChange={(event) => setQuestion(event.target.value)}
      />
      <textarea aria-label='结果 SQL' rows={5} value={sql} onChange={(event) => setSql(event.target.value)} />
      <div className='actions'>
        {['运行 SQL', 'AI 编写', '格式化', '保存版本'].map((action) => (
          <button
            key={action}
            className='secondary small'
            disabled={message === '处理中…' || action === 'AI 编写' && !question}
            onClick={() => void perform(action)}
          >
            {action}
          </button>
        ))}
      </div>
      <p role='status'>{message}</p>
      {output && <ResultView result={output} />}
      <details>
        <summary>本次运行历史</summary>
        {history.map((text, index) => <button key={index} onClick={() => setSql(text)}>{text}</button>)}
      </details>
    </section>
  );
}
export function SqlWorkbench({ api,datasets,initial }: { api: Api;datasets:Dataset[];initial?:{datasetId:string;sql:string} }) {
  const [direct,setDirect] = useState(true);
  const history = useData<Pick<Run, 'id' | 'question' | 'created_at'>[]>(api, '/sql/results', 8000);
  const [selectedRun, setSelectedRun] = useState('');
  const [selectedTable, setSelectedTable] = useState(0);
  const source = history.data?.find(({ id }) => id === selectedRun) ?? history.data?.[0];
  const run = useData<Run>(api, source ? '/runs/' + source.id : null);
  const payload = run.data?.id === source?.id ? run.data?.result?.payload : undefined;
  const items = payload ? tables(payload) : [];
  const table = items[selectedTable] ?? items[0];
  return (
    <Page title='SQL 工作台' description='查询授权范围内的业务数据或分析已有回答。'>
      <div className='page-tabs'><button aria-pressed={direct} onClick={()=>setDirect(true)}>业务数据源</button>
        <button aria-pressed={!direct} onClick={()=>setDirect(false)}>问数结果集</button></div>
      {direct ? <SourceEditor api={api} datasets={datasets} initial={initial}/> : <>
      <Feedback error={history.error ?? run.error} loading={history.loading || !!source && run.loading} />
      {source ? (
        <>
          <div className='actions'>
            <select
              aria-label='问数记录'
              value={source.id}
              onChange={(event) => {
                setSelectedRun(event.target.value);
                setSelectedTable(0);
              }}
            >
              {history.data?.map(({ id, question, created_at }) => (
                <option key={id} value={id}>{question} · {dateTime(created_at)}</option>
              ))}
            </select>
            {items.length > 1 && (
              <select
                aria-label='选择结果'
                value={items.indexOf(table)}
                onChange={(event) => setSelectedTable(Number(event.target.value))}
              >
                {items.map((item, index) => (
                  <option key={index} value={index}>{index + 1} · {item.plan?.from} · {item.columns.at(-1)?.label}</option>
                ))}
              </select>
            )}
          </div>
          {table && <SqlEditor api={api} table={table} key={source.id + ':' + items.indexOf(table)} embedded={false} />}
        </>
      ) : history.data && <p className='empty'>暂无可用的问数结果</p>}
      </>}
    </Page>
  );
}
export function AnswerTools(
  { api, run, view, change, children, openSql }: {
    openSql:(datasetId:string,sql:string)=>void;
    api: Api;
    run: Run;
    view: string;
    change: (view: string) => void;
    children: React.ReactNode;
  },
) {
  const path = '/runs/' + run.id;
  const items = run.result?.payload ? tables(run.result.payload) : [];
  const [requested, setRequested] = useState(false);
  const details = useData<Evidence>(api, requested ? path + '/evidence' : null);
  const [message, setMessage] = useState('');
  const [index, setIndex] = useState(0);
  const table = items[index] ?? items[0];
  const modes = items.length
    ? ['回答', '表格', '条形图', '趋势图', 'SQL', 'SQL 工作台', '加入看板', '评价']
    : ['回答', '评价'];
  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    try {
      if ((event.nativeEvent as SubmitEvent).submitter?.getAttribute('name') === 'proposal') {
        const draft = await api<{ id: string }>('/datasets/' + run.dataset_id + '/catalog-proposals', {
          method: 'POST',
          body: { runId: run.id, reason: form.get('reason') },
        });
        setMessage('已创建建议 ' + draft.id.slice(0, 6) + '，请在数据与指标的我的建议中继续编辑。');
        return;
      }
      const feedback = view === '评价';
      const body = feedback
        ? { rating: Number(form.get('rating')), reason: form.get('reason') }
        : { ...Object.fromEntries(form), shared: form.has('shared') };
      await api(path + (feedback ? '/feedback' : '/cards'), { method: 'POST', body });
      setMessage(feedback ? '评价已保存' : '已加入业务看板');
      await details.refresh();
    } catch (error) {
      setMessage(errorText(error));
    }
  }
  return (
    <>
      <div className='actions view-tabs'>
        {modes.map((mode) => (
          <button
            key={mode}
            aria-pressed={view === mode}
            className='secondary small'
            onClick={() => {
              if (['SQL', '评价', '加入看板'].includes(mode)) setRequested(true);
              setMessage('');
              change(mode);
            }}
          >
            {mode}
          </button>
        ))}
      </div>
      {view === '回答' && children}
      {view === '表格' && items.map((item, key) => <ResultView result={item} key={key} tableOnly />)}
      {view === '条形图' && items.map((item, key) => <Bars key={key} table={item} />)}
      {view === '趋势图' && items.map((item, key) =>
        item.kind === 'query' && item.plan.dimensions.length === 1 &&
          ['month', 'day'].includes(item.plan.dimensions[0]) && item.rows.length >= 2
          ? <TrendChart key={key} result={item} />
          : <p key={key}>请按日或月查询至少两个时间点。</p>
      )}
      {view === 'SQL 工作台' && table && (
        <>
          {items.length > 1 && (
            <select
              aria-label='选择结果'
              value={index}
              onChange={(event) => setIndex(Number(event.target.value))}
            >
              {items.map((item, key) => (
                <option key={key} value={key}>{key + 1} · {item.plan?.from} · {item.columns.at(-1)?.label}</option>
              ))}
            </select>
          )}
          <SqlEditor api={api} key={index} table={table} />
        </>
      )}
      <Feedback error={details.error} />
      {view === 'SQL' && details.data && (
        <section className='studio'>
          <small>运行凭证 {run.id}</small>
          {!details.data.steps.length && <p>本轮没有执行查询，请查看原运行。</p>}
          {details.data.steps.map((step, key) => (
            <details key={step.id} open={key === 0}>
              <summary>
                {key + 1}. {step.metric_id} v{step.metric_version} · {step.row_count} 行 · {step.elapsed_ms} ms ·
                {' '}
                {step.decision === 'cache_hit' ? '缓存命中，展示查询模板' : '数据库执行'}
              </summary>
              <p>批次 {step.batch_id} · {step.evidence?.description}</p>
              <pre>{step.statement??step.evidence?.template}</pre>
              <button className='secondary' onClick={()=>void navigator.clipboard.writeText(step.evidence?.editorSql ?? step.evidence?.sql ?? step.statement ?? step.evidence?.template ?? '')}>复制 SQL</button>
              {run.dataset_id && (step.evidence?.editorSql || step.evidence?.sql) && <button className='secondary'
                onClick={()=>openSql(run.dataset_id!,step.evidence!.editorSql ?? step.evidence!.sql!)}>在 SQL 工作台打开</button>}
              <pre>{JSON.stringify(step.evidence?.parameters)}</pre>
              <pre>{JSON.stringify(step.evidence?.sample,null,2)}</pre>
            </details>
          ))}
        </section>
      )}
      {view === '评价' && details.data && (
        <form className='studio' onSubmit={submit}>
          <select name='rating' defaultValue={details.data.feedback?.rating ?? 1}>
            <option value={1}>有帮助</option>
            <option value={-1}>需要改进</option>
          </select>
          <input name='reason' placeholder='说明原因或建议口径' defaultValue={details.data.feedback?.reason} />
          <button className='secondary'>提交评价</button>
          {run.dataset_id && <button name='proposal' className='secondary'>创建口径修改建议</button>}
        </form>
      )}
      {view === '加入看板' && details.data && (
        <form className='studio' onSubmit={submit}>
          <select required name='step' defaultValue={details.data.steps.find(step=>step.id===(run.result?.payload as {auditId?:string})?.auditId)?.id}>
            {details.data.steps.filter((step) => step.evidence).map((step) => (
              <option key={step.id} value={step.id}>
                {step.metric_id} · {step.evidence?.description} · {step.row_count} 行
              </option>
            ))}
          </select>
          <input name='board' required defaultValue='我的看板' />
          <input name='title' required defaultValue={run.question.slice(0, 120)} />
          <select name='chart'>
            <option value='table'>表格</option>
            <option value='bars'>条形图</option>
            <option value='trend'>趋势图</option>
          </select>
          <label>
            <input type='checkbox' name='shared' />共享给工作区内有权限的成员
          </label>
          <button className='primary'>保存卡片</button>
        </form>
      )}
      {message && <p role='status'>{message}</p>}
    </>
  );
}
