import { Check, Circle, LoaderCircle, X } from 'lucide-react';
import type { Event } from '../../shared/api';
import { RecallFlow } from './RecallFlow';

const statusLabels = { success: '已完成', running: '执行中', failed: '失败', pending: '未执行' };
type FlowStatus = keyof typeof statusLabels;

function Node({ label, status }: { label: string; status: FlowStatus }) {
  const Icon = { success: Check, running: LoaderCircle, failed: X, pending: Circle }[status];
  return <div className={`flow-node flow-${status}`} aria-label={`${label}，${statusLabels[status]}`}>
    <Icon size={15} aria-hidden="true" /><span>{label}</span>
  </div>;
}

export function ExecutionFlow({ events, running = false }: { events: Event[]; running?: boolean }) {
  if (!events.length) return null;
  const latest = (stage: string) => events.filter((event) => event.stage === stage).at(-1);
  const status = (stage: string): FlowStatus => {
    const event = latest(stage);
    if (!event) return 'pending';
    const state = event.detail.status;
    if (state === 'running') return running ? 'running' : 'pending';
    return state === 'failed' ? 'failed' : 'success';
  };
  const retrieval = status('retrieval');
  const tool = latest('tool')?.detail.name;
  const cache = latest('cache');
  const writeRejected = Boolean(latest('read_only'));
  if (latest('context') || latest('task.created') || latest('agent.started')) {
    const labels: Record<string, string> = {
      skills_selected: '选择 Skill', skill_loaded: '加载 Skill',
      'route.selected': '选择执行方式', 'agent.completed': '完成操作',
      'task.claimed': '领取任务', 'task.completed': '完成任务', 'task.failed': '任务失败', 'task.cancelled': '任务取消',
      'review.rejected': '退回 SQL', 'review.approved': '审核通过',
      context: '准备数据目录与对话上下文', planning: '理解问题并选择工具', query: '执行只读查询',
      retrieval: '检索维度取值', read_only: '拒绝修改业务数据', answer_check_failed: '核对回复',
      query_metrics: '查询指标', list_dimension_values: '列出维度取值', search_dimension_values: '查找维度取值',
      get_metric_definition: '读取指标口径', ask_user: '等待用户补充', propose_default_condition: '提出默认条件',
      resolve_query_metadata: '检索问数候选', recall_metrics: '指标召回', recall_fields: '字段召回', recall_values: '取值召回',
      recall_candidates: '汇合候选', query_validation: '校验查询计划', cache: '检查查询缓存', postgres: '已取得数据库结果',
      segmentation: '程序分词', analysis: 'LLM 整理查询需求', analysis_result: '确认检索词',
      date_range: '核对数据日期范围', output: '输出结果',
      source_catalog: '读取来源表与业务定义', source_query: '查询业务数据', exploration_result: '核对中间结果',
      metadata_hydration: '补齐表与字段元数据', metadata_context: '本次查询元数据',
      history_lookup: '读取历史查询结果', history_reference: '引用历史查询',
    };
    const steps = events.filter((event, index) => {
      if (!labels[event.stage] && event.stage !== 'tool') return false;
      if (event.stage === 'task.claimed') return !events.slice(index + 1).some(entry =>
        entry.stage.startsWith('task.') && entry.detail.id === event.detail.id);
      const next = events.slice(index + 1).find((entry) => entry.stage === event.stage && entry.detail.group === event.detail.group
        && entry.detail.name === event.detail.name);
      return event.detail.status !== 'running' || !next;
    });
    const recallGroups = new Map<unknown, { events: Event[]; outcome?: Event }>();
    let currentRecall: { events: Event[]; outcome?: Event } | undefined;
    const shown = steps.filter((event) => {
      if (event.stage === 'recall_candidates') {
        const group = typeof event.detail.group === 'string' ? recallGroups.get(event.detail.group) : currentRecall;
        if (group) {
          group.outcome = event;
          if (currentRecall === group) currentRecall = undefined;
          return false;
        }
      }
      if (typeof event.detail.group === 'string') {
        const existing = recallGroups.get(event.detail.group);
        currentRecall = existing ?? { events: [] };
        currentRecall.events.push(event);
        recallGroups.set(event.detail.group, currentRecall);
        return !existing;
      }
      return true;
    });
    return <section className="execution-flow" aria-label="执行流程"><h3>执行流程</h3>
      {shown.map((event, index) => {
        const group = recallGroups.get(event.detail.group);
        const key = event.stage === 'tool' ? String(event.detail.name) : event.stage;
        const artifact = event.detail.artifact as { type: string; content: unknown; version: number } | undefined;
        const state = event.stage === 'review.rejected' || event.stage === 'task.cancelled' ? 'failed'
          : artifact ? 'success' : event.detail.status === 'rejected' ? 'failed' : (event.detail.status ?? 'success') as FlowStatus;
        const label = event.stage === 'skills_selected' && Array.isArray(event.detail.names)
          ? String(event.detail.action) + (event.detail.names.length ? ' · 选择 ' + event.detail.names.join('、') : ' · 无需 Skill')
          : event.stage === 'skill_loaded' ? '已加载 ' + String(event.detail.name)
          : event.stage === 'route.selected' ? '路由 · ' + String(event.detail.route)
          : event.stage.startsWith('task.') || event.stage === 'agent.completed' ? String(event.detail.agent) + ' · ' + String(event.detail.capability)
          : event.stage === 'history_reference' ? event.detail.mode === 'saved' ? '引用旧结果' : '用历史条件重新计算'
          : event.stage === 'cache' ? event.detail.hit === true ? '命中查询缓存' : '未命中查询缓存'
          : labels[key] ?? key;
        return <div className={`flow-step${group ? ' flow-step-wide' : ''}`} key={index}>
          {index > 0 && <div className="flow-arrow" aria-hidden="true" />}
          {group ? <RecallFlow {...group} running={running} /> : <Node label={label} status={state} />}
          {artifact && <details><summary>{artifact.type} · 版本 {artifact.version}</summary>
            <pre>{JSON.stringify(artifact.content, null, 2)}</pre></details>}
          {typeof event.detail.issue === 'string' && <small>{event.detail.issue}</small>}
          {typeof event.detail.errorMessage === 'string' && <small>{event.detail.errorMessage}</small>}
          {(event.stage === 'recall_candidates' || event.stage === 'query_validation') && <details>
            <summary>查看{event.stage === 'recall_candidates' ? '召回结果' : '查询条件'}</summary>
            <pre>{JSON.stringify(event.stage === 'query_validation' ? event.detail.plan : event.detail, null, 2)}</pre>
          </details>}
          {event.stage === 'exploration_result' && <details><summary>{String(event.detail.purpose)}</summary>
            <pre>{String(event.detail.sql)}</pre><pre>{JSON.stringify(event.detail.rows,null,2)}</pre></details>}
          {event.stage === 'segmentation' && <details>
            <summary>查看分词结果</summary>
            <pre>{JSON.stringify({ 原始词: event.detail.tokens, 目录短语: event.detail.matchedPhrases }, null, 2)}</pre>
          </details>}
          {event.stage === 'analysis_result' && <details>
            <summary>查看原词和改写词</summary>
            <pre>{JSON.stringify(event.detail.queries, null, 2)}</pre>
          </details>}
          {event.stage === 'metadata_context' && typeof event.detail.yaml === 'string' && <details className="catalog-trace">
            <summary>查看元数据 YAML</summary>
            <pre>{event.detail.yaml}</pre>
          </details>}
          {event.stage === 'history_reference' && <details className="catalog-trace">
            <summary>查看历史来源</summary>
            <pre>{JSON.stringify(event.detail.sources, null, 2)}</pre>
          </details>}
        </div>;
      })}
    </section>;
  }
  return <section className="execution-flow" aria-label="执行流程">
    <h3>执行流程</h3>
    <Node label={latest('intent') ? '识别意图与检索词' : '接收问题'} status={latest('intent') ? status('intent') : status('accepted')} />
    {writeRejected ? <>
      <div className="flow-arrow" aria-hidden="true" />
      <Node label="拒绝修改业务数据" status="failed" />
    </> : <>
      {tool === 'list_metrics' ? <>
        <div className="flow-arrow" aria-hidden="true" />
        <Node label="读取已发布指标" status={status('query')} />
      </> : <>
      {latest('retrieval') && <>
        <div className="flow-arrow" aria-hidden="true" />
        <Node label="检索元数据" status={retrieval} />
      </>}
      <div className="flow-arrow" aria-hidden="true" />
      <Node label="生成查询计划" status={status('planning')} />
      {tool && <>
        <div className="flow-arrow" aria-hidden="true" />
        <Node label={tool === 'get_metric_definition' ? '读取指标口径' : tool === 'request_clarification' ? '请求用户澄清'
          : tool === 'list_dimension_values' ? '调用维度列表工具' : '调用指标查询工具'} status="success" />
      </>}
      {latest('date_range') && <>
        <div className="flow-arrow" aria-hidden="true" />
        <Node label="补齐统计日期" status="success" />
      </>}
      {(tool === 'query_metrics' || tool === 'list_dimension_values' || latest('query')) && <>
        <div className="flow-arrow" aria-hidden="true" />
        <Node label={cache?.detail.hit === true ? '读取缓存结果' : '执行只读查询'} status={status('query')} />
      </>}
      </>}
    </>}
  </section>;
}
