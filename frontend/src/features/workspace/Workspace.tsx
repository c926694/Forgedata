import { ArrowUp, BarChart3, ChevronRight, Database, MessageSquare, Square, X } from 'lucide-react';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { streamQuestion, type Api, type Dataset, type Event, type Metric, type Run } from '../../shared/api';
import { errorText, Feedback, Status, useData } from '../../shared/ui';
import { ResultView } from './QueryResult';
import { AnswerTools } from './AnswerTools';
import type {Source} from './SourceEditor';

type Props = {
  openSql:(datasetId:string,sql:string)=>void;
  api: Api; tenant: string; datasets: Dataset[]; conversation: string | null;
  create: () => Promise<string>; refreshSessions: () => Promise<void>;
  inspect: (id: string, events?: Event[], open?: boolean) => void;
};

export function Workspace({ api, tenant, datasets, conversation, create, refreshSessions, inspect, openSql }: Props) {
  const published = datasets.filter((dataset) => dataset.active_batch);
  const [selectedDataset, setSelectedDataset] = useState('');
  const activeDataset = published.find((dataset) => dataset.id === selectedDataset) ?? published[0];
  const [input, setInput] = useState('');
  const [domain,setDomain] = useState('');
  const [source,setSource] = useState('');
  const [metric,setMetric] = useState('');
  const sources = useData<Source[]>(api,activeDataset ? '/sources/'+activeDataset.id : null);
  const [views,setViews]=useState<Record<string,string>>({});
  const [error, setError] = useState<string>();
  const [live, setLive] = useState<{ conversation: string; question: string; events: Event[] }>();
  const liveRun = live?.events[0]?.detail.runId;
  const history = useData<Run[]>(api, conversation ? '/runs?conversationId=' + conversation : null, live ? undefined : 4000);
  const catalog = useData<{ dataset: Dataset; snapshot: { metrics: Metric[]; data_at: string } }>(
    api, activeDataset ? '/catalog/' + activeDataset.id : null,
  );
  const bottom = useRef<HTMLDivElement>(null);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const records = (history.data ?? []).filter((run) => run.id !== liveRun).slice().reverse();
  const latestRun = records.at(-1)?.id;
  useEffect(() => {
    if (latestRun && !liveRun) inspect(latestRun, undefined, false);
  }, [latestRun, liveRun, inspect]);

  useEffect(() => {
    bottom.current?.scrollIntoView?.({ block: 'end', behavior: 'instant' });
  }, [live?.events.length, records.length, conversation]);

  async function send(event?: FormEvent) {
    event?.preventDefault();
    const question = input.trim();
    if (!question || live || !activeDataset) return;
    const format=question.match(/^(?:请|帮我)?(?:把刚才的结果)?(?:换成|改为|切换到|用)(柱状图|条形图|折线图|趋势图|表格|图表)(?:展示|显示|看一下)?[。！]?$/);
    const last=records.at(-1);
    if(format && last?.result?.payload && last.dataset_id===activeDataset.id && ['query','query_tables','query_group','historical_results','answer_sections','combined_query'].includes(last.result.payload.kind)){
      const view=format[1]==='表格'?'表格':/折线|趋势/.test(format[1])?'趋势图':'条形图';
      setViews(old=>({...old,[last.id]:view}));
      setInput('');
      return;
    }
    setError(undefined);
    try {
      const id = conversation ?? await create();
      setLive({ conversation: id, question, events: [] });
      setInput('');
      await streamQuestion(tenant, { question:metric ? `${question}（指定指标：${metric}）` : question, conversationId: id, datasetId: activeDataset.id,
        source:source || undefined, domain:domain || undefined }, (entry) => {
        if (entry.stage === 'accepted' && typeof entry.detail.runId === 'string') inspect(entry.detail.runId, [entry], false);
        setLive((current) => current && { ...current, events: [...current.events, entry] });
      });
    } catch (error) {
      setError(errorText(error));
    } finally {
      setLive(undefined);
      await refreshSessions();
      if (conversation) await history.refresh();
    }
  }

  async function stop() {
    if (typeof liveRun !== 'string') return;
    try { await api('/runs/' + liveRun + '/cancel', { method: 'POST' }); }
    catch (error) { setError(errorText(error)); }
  }

  const starters = catalog.data?.snapshot.metrics.slice(0, 3) ?? [];
  const latestDate = catalog.data?.snapshot.data_at?.slice(0, 10);
  return <div className="workspace">
    <div className={'workspace-scroll' + ((!records.length && !live) ? ' welcome-scroll' : '')}>
      <div className="conversation-column">
        {!records.length && !live && <div className="welcome">
          <div className="welcome-icon"><BarChart3 size={23} /></div>
          <h1>开始问数</h1>
          <p>{activeDataset ? '用自然语言查询指标、比较周期或了解统计口径。' : '当前工作区暂无可查询的数据集。'}</p>
          {starters.length > 0 && <div className="suggestions">{starters.map((metric, index) => {
            const question = index === 0 && latestDate ? `查询 ${latestDate.slice(0, 7)} 的${metric.name}，按国家分组` : `解释${metric.name}的统计口径`;
            return <button key={metric.id} onClick={() => { setInput(question); textarea.current?.focus(); }}>
              <MessageSquare size={15} /><span>{question}</span><ChevronRight size={14} />
            </button>;
          })}</div>}
        </div>}
        <Feedback error={history.error ?? catalog.error} loading={Boolean(conversation) && history.loading && !live} />
        {records.map((run) => <article className="turn" key={run.id}>
          <div className="question">{run.question}</div>
          <div className="answer"><div className="answer-top"><span className="mini-brand"><BarChart3 size={15} /></span><strong>Forgedata</strong>
            <button className="secondary small" type="button" onClick={() => inspect(run.id)}>运行详情</button></div>
            {run.status === 'succeeded' && run.result?.message && <p className="answer-copy">{run.result.message}</p>}
            {run.status==='succeeded' && <AnswerTools api={api} openSql={openSql} run={run} view={views[run.id]??'回答'} change={view=>setViews(old=>({...old,[run.id]:view}))}>
            {run.result?.payload && <ResultView result={run.result.payload} inspect={(runId) => inspect(runId)} confirm={async ({ datasetId, name, value }) => {
              await api('/preferences', { method: 'PUT', body: { datasetId, name, value } });
            }} />}
            </AnswerTools>}
            {run.events?.some((entry) => entry.stage === 'memory') &&
              <button className="secondary small" type="button" onClick={() => { setInput('沿用上次查询，本次不使用默认条件'); textarea.current?.focus(); }}>本次不使用默认条件</button>}
            {run.status !== 'succeeded' &&
              <div className="turn-status"><Status value={run.status} /><p>{run.result?.message ?? run.error ?? '查询仍在执行'}</p></div>}
          </div>
        </article>)}
        {live && live.conversation === conversation && <article className="turn">
          <div className="question">{live.question}</div>
          <div className="answer"><div className="answer-top"><span className="mini-brand"><BarChart3 size={15} /></span><strong>Forgedata</strong>
            {typeof liveRun === 'string' && <button className="secondary small" onClick={() => inspect(liveRun, live.events)}>运行详情</button>}</div>
            <p className="muted" role="status">正在处理问题…</p>
          </div>
        </article>}
        <div ref={bottom} />
      </div>
    </div>
    <div className="composer-area"><div className="conversation-column">
      <Feedback error={error} />
      <form className="composer" onSubmit={(event) => { void send(event); }}>
        <div className='source-select'>
          <select aria-label='业务域' value={domain} onChange={event=>{setDomain(event.target.value);setSource('');setMetric('');}}>
            <option value=''>全部业务域</option>{[...new Set(sources.data?.map(item=>item.domain))].map(value=><option key={value}>{value}</option>)}</select>
          <select aria-label='指定表' value={source} onChange={event=>{setSource(event.target.value);setMetric('');}}>
            <option value=''>自动选表</option>{sources.data?.filter(item=>!domain || domain===item.domain).map(item=><option key={item.name}>{item.name}</option>)}</select>
          <select aria-label='指定指标' value={metric} onChange={event=>setMetric(event.target.value)}>
            <option value=''>自动选指标</option>{sources.data?.filter(item=>(!source || source===item.name) && (!domain || domain===item.domain)).flatMap(item=>item.metrics).map(item=><option key={item.id}>{item.name}</option>)}</select>
        </div>
        <textarea ref={textarea} value={input} onChange={(event) => setInput(event.target.value)} maxLength={2000}
          aria-label="问数问题" placeholder={activeDataset ? '输入你想查询的指标或问题…' : '发布数据集后即可问数'}
          disabled={!activeDataset || Boolean(live)}
          onKeyDown={(event) => { if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) { event.preventDefault(); void send(); } }} />
        <div className="composer-controls">
          <label className="dataset-select"><Database size={15} /><select aria-label="问数数据集"
            value={activeDataset?.id ?? ''} onChange={(event) => {setSelectedDataset(event.target.value);setSource('');setDomain('');setMetric('');}} disabled={Boolean(live) || !published.length}>
            {!published.length && <option value="">没有已发布数据</option>}
            {published.map((dataset) => <option key={dataset.id} value={dataset.id}>{dataset.name}</option>)}
          </select></label>
          {input && !live && <button className="icon small" type="button" onClick={() => setInput('')} aria-label="清除输入"><X size={15} /></button>}
          {live ? <button className="primary icon send" type="button" disabled={!liveRun} onClick={() => { void stop(); }} aria-label="取消问数"><Square size={15} /></button>
            : <button className="primary icon send" disabled={!input.trim() || !activeDataset} aria-label="发送问题"><ArrowUp size={19} /></button>}
        </div>
      </form>
    </div></div>
  </div>;
}
