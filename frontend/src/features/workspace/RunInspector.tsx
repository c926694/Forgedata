import { BarChart3, PanelRightClose } from 'lucide-react';
import type { Api, Event, Run } from '../../shared/api';
import { Feedback, Status, useData } from '../../shared/ui';
import { ExecutionFlow } from './ExecutionFlow';

export function Inspector({ api, runId, events, close }: { api: Api; runId: string | null; events?: Event[]; close: () => void }) {
  const query = useData<Run>(api, runId ? '/runs/' + runId : null, events ? 2000 : undefined);
  const entries = query.data?.events ?? events ?? [];
  const evidence = useData<{steps:{id:string;statement?:string;elapsed_ms:number;row_count:number;evidence?:{description:string;template:string;sample:unknown[]}}[]}>(api,
    runId && query.data?.status==='succeeded' ? '/runs/'+runId+'/evidence' : null);
  return <aside className="inspector" aria-label="运行详情">
    <header className="inspector-header"><h2>运行详情</h2>
      <button className="icon" onClick={close} aria-label="关闭运行详情" title="关闭运行详情"><PanelRightClose size={17} /></button>
    </header>
    <div className="inspector-body">
      <Feedback error={query.error} loading={runId !== null && !events && query.loading} />
      {runId ? <>
        <div className="trace-meta"><span className="muted">运行 ID</span><code>{runId}</code></div>
        {query.data && <Status value={query.data.status} />}
        {!!evidence.data?.steps.length && <section className='studio'><h3>回答依据 · {evidence.data.steps.length} 步</h3>
          {evidence.data.steps.map((step,index)=><details key={step.id}>
            <summary>{index+1}. {step.evidence?.description} · {step.row_count} 行 · {step.elapsed_ms} ms</summary>
            <pre>{step.statement ?? step.evidence?.template}</pre><pre>{JSON.stringify(step.evidence?.sample,null,2)}</pre>
          </details>)}</section>}
        {entries.length > 0 ? <ExecutionFlow events={entries} running={query.data?.status === 'running' || !query.data && Boolean(events)} />
          : <p className="muted">暂无阶段记录</p>}
      </> : <div className="empty-inspector"><BarChart3 size={22} /><p>选择一条问数记录查看执行过程</p></div>}
    </div>
  </aside>;
}
