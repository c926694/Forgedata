import { Check, Circle, LoaderCircle, X } from 'lucide-react';
import type { Event } from '../../shared/api';
import { dimensionNames } from '../../shared/ui';

export const recallSources = [
  { stage: 'recall_metrics', label: '指标召回', source: 'Milvus', evidence: 'metricIds' },
  { stage: 'recall_fields', label: '字段召回', source: 'Milvus', evidence: 'fields' },
  { stage: 'recall_values', label: '取值召回', source: 'Elasticsearch', evidence: 'values' },
] as const;

const branchStatus = {
  success: { label: '已完成', icon: Check },
  running: { label: '检索中', icon: LoaderCircle },
  failed: { label: '检索失败', icon: X },
  pending: { label: '未执行', icon: Circle },
  interrupted: { label: '未完成', icon: Circle },
};

function candidateLabel(candidate: unknown) {
  if (typeof candidate === 'string') return dimensionNames[candidate] ?? candidate;
  if (candidate && typeof candidate === 'object' && 'field' in candidate && 'value' in candidate) {
    const field = String(candidate.field);
    return `${dimensionNames[field] ?? field}＝${candidate.value}`;
  }
  return String(candidate);
}

export function RecallFlow({ events, outcome, running }: { events: Event[]; outcome?: Event; running: boolean }) {
  const branches = recallSources.map((source) => {
    const event = events.find((entry) => entry.stage === source.stage);
    const state = event?.detail.status;
    const status: keyof typeof branchStatus = state === 'running' && !running ? 'interrupted'
      : state === 'success' || state === 'running' || state === 'failed' ? state : 'pending';
    const entries = outcome?.detail[source.evidence];
    const candidates = Array.isArray(entries) ? entries.map(candidateLabel) : [];
    const failure = event?.detail.errorMessage;
    return { ...source, status, candidates, elapsed: event?.detail.elapsedMs, failure };
  });
  return <div className="recall-flow" role="group" aria-label="三路召回">
    <div className="recall-flow-title">三路召回</div>
    <div className={`flow-branches${outcome ? ' flow-branches-joined' : ''}`}>
      {branches.map(({ stage, label, source, status, candidates, elapsed }) => {
        const { label: stateLabel, icon: Icon } = branchStatus[status];
        return <div className={`recall-path flow-${status}`} key={stage}>
          <strong>{label}</strong>
          <span className="recall-source">{source}</span>
          <span className="recall-state"><Icon size={12} aria-hidden="true" />{stateLabel}</span>
          {(status === 'success' || status === 'failed') && typeof elapsed === 'number' &&
            <span className="recall-count">{elapsed} 毫秒</span>}
          {status === 'success' && outcome && <span className="recall-count">{candidates.length} 个候选</span>}
        </div>;
      })}
    </div>
    {outcome && <>
      <div className="flow-arrow" aria-hidden="true" />
      <div className="flow-node flow-success"><Check size={15} aria-hidden="true" />汇合候选</div>
    </>}
    {(outcome || branches.some(({ failure }) => typeof failure === 'string')) && <details className="recall-evidence">
      <summary>查看召回结果</summary>
      {outcome?.detail.terms ? <pre>{JSON.stringify(outcome.detail.terms, null, 2)}</pre> : null}
      <dl>{branches.filter(({ status }) => status === 'success' || status === 'failed').map(({ stage, label, candidates, failure }) =>
        <div key={stage}><dt>{label}</dt>
          <dd>{typeof failure === 'string' ? failure : candidates.length ? candidates.join('、') : '无匹配候选'}</dd></div>)}</dl>
    </details>}
  </div>;
}
