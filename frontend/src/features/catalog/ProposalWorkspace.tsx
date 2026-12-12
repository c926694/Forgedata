import { useEffect, useId, useRef, useState } from 'react';
import { createParser } from 'eventsource-parser';
import type { Api } from '../../shared/api';
import { dateTime, errorText, Feedback, Panel, useData } from '../../shared/ui';

type Diff = {
  key: string;
  section: string;
  target: string;
  property: string;
  before: unknown;
  current: unknown;
  after: unknown;
  conflict: boolean;
};
type Detail = {
  id: string;
  version: number;
  status: string;
  revision?: number;
  ready: boolean;
  originalYaml: string;
  savedYaml?: string;
  savedRevision?: number;
  decisions?: Record<string,string>;
  yaml: string;
  diff: Diff[];
  messages: { role: string; content: string }[];
};
type Item = { id: string; target: string | null; author: string; status: string; updated_at: string };
const statusNames: Record<string, string> = {
  draft: '起草中',
  pending: '待审核',
  accepted: '已审核',
  returned: '已退回',
};
const labels: Record<string, string> = {
  aliases: '别名',
  description: '说明',
  enabled: '启用状态',
  create: '新增指标',
  name: '显示名称',
  dimensions: '可用维度',
  formula: '统计公式',
  sync_values: '取值索引',
  metric: '指标',
  column: '字段',
  dimension: '维度',
  table: '业务表',
};
const stages: Record<string, string> = {
  search_catalog: '正在查找目录对象',
  read_catalog_item: '正在读取定义和依赖',
  propose_changes: '正在生成修改预览',
  ask_member: '需要补充业务说明',
};
const display = (v: unknown) => v === null ? '尚无内容' : typeof v === 'string' ? v : JSON.stringify(v, null, 2);

export function ProposalWorkspace({ api, tenant, dataset, admin, dirty, onSaved }: {
  api: Api;
  tenant: string;
  dataset: string;
  admin: boolean;
  dirty: boolean;
  onSaved: () => void;
}) {
  const [tab, setTab] = useState<'mine' | 'review'>('mine');
  const [id, setId] = useState('');
  const [open, setOpen] = useState(false);
  const [error, setError] = useState('');
  const [creating, setCreating] = useState(false);
  const path = (tab === 'review' ? '/admin' : '') + '/datasets/' + dataset + '/catalog-proposals';
  const list = useData<Item[]>(api, open ? path : null, 5000);
  async function create() {
    setCreating(true);
    setError('');
    try {
      const item = await api<{ id: string }>(path, { method: 'POST' });
      setId(item.id);
      await list.refresh();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setCreating(false);
    }
  }
  return (
    <Panel
      title='元数据编辑助手'
      action={
        <button
          className='secondary small'
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? '收起助手' : '建议修改'}
        </button>
      }
    >
      {open && (
        <>
          <div className='actions'>
            {(['mine', ...(admin ? ['review' as const] : [])] as const).map((mode) => (
              <button
                key={mode}
                className='secondary small'
                aria-pressed={mode === tab}
                disabled={creating}
                onClick={() => {
                  setTab(mode);
                  setId('');
                }}
              >
                {mode === 'mine' ? '我的建议' : '待审核'}
              </button>
            ))}
            {tab === 'mine' && (
              <button className='primary small' disabled={creating} onClick={() => void create()}>新建建议</button>
            )}
          </div>
          <Feedback error={error || list.error} loading={list.loading} />
          <label className='proposal-select'>
            选择建议<select value={id} onChange={(e) => setId(e.target.value)}>
              <option value=''>请选择</option>
              {list.data?.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.target ?? '新建议'} · {item.author} · {statusNames[item.status]} ·{' '}
                  {dateTime(item.updated_at)} · {item.id.slice(0, 6)}
                </option>
              ))}
            </select>
          </label>
          {id && (
            <ProposalDetail
              key={path + id}
              api={api}
              tenant={tenant}
              path={path + '/' + id}
              review={tab === 'review'}
              dirty={dirty}
              onSaved={onSaved}
              onUpdate={list.refresh}
            />
          )}
        </>
      )}
    </Panel>
  );
}

function ProposalDetail(
  { api, tenant, path, review, dirty, onSaved, onUpdate }: {
    api: Api;
    tenant: string;
    path: string;
    review: boolean;
    dirty: boolean;
    onSaved: () => void;
    onUpdate: () => Promise<void>;
  },
) {
  const detail = useData<Detail>(api, path);
  const row = detail.data;
  const requestId = useId();
  const [text, setText] = useState('');
  const [reason, setReason] = useState('');
  const [choices, setChoices] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [cancellable, setCancellable] = useState(false);
  const [progress, setProgress] = useState('');
  const [error, setError] = useState('');
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  async function perform(work: () => Promise<void>) {
    setBusy(true);
    setError('');
    try {
      await work();
    } catch (e) {
      if (controller.current?.signal.aborted) setProgress('已取消生成。请重新生成有效预览后提交。');
      else {
        setProgress('');
        setError(errorText(e));
      }
    } finally {
      controller.current = null;
      setCancellable(false);
      setChoices({});
      await detail.refresh();
      setBusy(false);
      await onUpdate();
    }
  }
  async function generate() {
    if (!row) return;
    const control = new AbortController();
    controller.current = control;
    setProgress('正在读取目录');
    const response = await fetch('/api' + path + '/turn', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Tenant-ID': tenant },
      body: JSON.stringify({ text, version: row.version }),
      signal: control.signal,
    });
    if (!response.ok) throw new Error((await response.json()).message);
    if (!response.body) throw new Error('未收到生成结果');
    let done = false;
    const parser = createParser({
      onEvent(event) {
        const data = JSON.parse(event.data);
        if (event.event === 'accepted') setCancellable(true);
        if (event.event === 'failed') throw new Error(data.message);
        if (event.event === 'stage' && data.stage === 'tool') setProgress(stages[data.detail.name]);
        if (event.event === 'stage' && data.stage === 'validation') setProgress('正在校验目录');
        if (event.event === 'done') done = true;
      },
    });
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    for (let packet = await reader.read(); !packet.done; packet = await reader.read()) parser.feed(packet.value);
    if (!done) throw new Error('生成连接中断，请查看已保存的预览');
    setText('');
    setProgress('');
  }
  if (!row) return <Feedback loading={detail.loading} error={detail.error} />;
  const editable = !review && ['draft', 'returned'].includes(row.status);
  return (
    <div className='proposal-detail'>
      <div className='proposal-conversation'>
        <h3>
          修改要求 <small>{statusNames[row.status]}</small>
        </h3>
        {row.messages.map((msg, index) => (
          <div className='proposal-message' key={index}>
            <strong>{{ user: '成员', assistant: '目录助手', review: '审核记录' }[msg.role]}</strong>
            <p>{msg.content}</p>
          </div>
        ))}
        {editable && (
          <>
            <div className='proposal-request'>
              <label htmlFor={requestId}>修改要求</label>
              <textarea
                id={requestId}
                rows={3}
                value={text}
                maxLength={3000}
                disabled={busy}
                onChange={(e) => setText(e.target.value)}
                placeholder='例如，给销量添加别名「销售件数」'
              />
            </div>
            <div className='actions'>
              <button className='primary' disabled={busy || !text.trim()} onClick={() => void perform(generate)}>
                生成预览
              </button>
              {busy && cancellable && (
                <button
                  className='secondary'
                  onClick={() => controller.current?.abort()}
                >
                  取消生成
                </button>
              )}
            </div>
          </>
        )}
        <p role='status'>{progress}</p>
        <Feedback error={error || detail.error} />
      </div>
      <div className='proposal-preview'>
        <h3>修改预览</h3>
        {!row.diff.length && <p className='muted'>暂无有效修改</p>}
        {row.diff.map((item) => (
          <article className='proposal-change' key={item.key}>
            <h4>{labels[item.section]} {item.target} · {labels[item.property] ?? item.property}</h4>
            <p>修改前</p>
            <pre>{display(review?item.current:item.before)}</pre>
            <p>建议值</p>
            <pre>{display(item.after)}</pre>
            {row.decisions && <strong>{row.decisions[item.key]==='keep'?'已保留草稿值':'已采用建议'}</strong>}
            {review && row.status === 'pending' && item.conflict && (
              <label>
                属性已发生变化，来源版本为 {display(item.before)}
                <select
                  value={choices[item.key] ?? ''}
                  onChange={(e) => setChoices({ ...choices, [item.key]: e.target.value })}
                >
                  <option value=''>选择处理方式</option>
                  <option value='keep'>保留当前值</option>
                  <option value='apply'>使用建议值</option>
                </select>
              </label>
            )}
          </article>
        ))}
        {row.diff.length > 0 && (
          <details>
            <summary>查看修改前后的 YAML</summary>
            <h4>来源版本</h4>
            <pre>{row.originalYaml}</pre>
            <h4>建议版本</h4>
            <pre>{row.yaml}</pre>
          </details>
        )}
        {row.savedYaml && <details><summary>审核后草稿 · 修订 {row.savedRevision}</summary><pre>{row.savedYaml}</pre></details>}
        {editable && (
          <button
            className='secondary'
            disabled={busy || !row.ready || !!text.trim()}
            onClick={() =>
              void perform(async () => {
                await api(path + '/submit', { method: 'POST', body: { version: row.version } });
              })}
          >
            提交审核
          </button>
        )}
        {review && row.status === 'pending' && (
          <>
            <label>
              退回原因<input value={reason} onChange={(e) => setReason(e.target.value)} />
            </label>
            {dirty && <p role='status'>请先处理目录编辑器中的未保存修改。</p>}
            <div className='actions'>
              <button
                className='primary'
                disabled={busy || dirty || row.diff.some((d) => d.conflict && !choices[d.key])}
                onClick={() =>
                  void perform(async () => {
                    await api(path + '/review', {
                      method: 'POST',
                      body: { decision: 'accept', version: row.version, revision: row.revision, choices },
                    });
                    onSaved();
                  })}
              >
                保存到目录草稿
              </button>
              <button
                className='secondary'
                disabled={busy || !reason.trim()}
                onClick={() =>
                  void perform(async () => {
                    await api(path + '/review', {
                      method: 'POST',
                      body: { decision: 'return', version: row.version, reason },
                    });
                  })}
              >
                退回并说明
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
