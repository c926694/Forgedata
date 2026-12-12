import { useEffect, useMemo, useState } from 'react';
import { ApiError, type Api } from '../../shared/api';
import { errorText, Feedback, Panel, useData } from '../../shared/ui';
import { CatalogForms } from './CatalogForms';
import { readCatalog, type Catalog, type CatalogDraft } from './catalog-yaml';

type SavedDraft = Omit<CatalogDraft, 'published'>;
type Mode = 'form' | 'yaml';
type Change = { label: string; kind: '新增' | '修改' | '移除' };

function catalogEntries(catalog?: Catalog) {
  const entries = new Map<string, { label: string; value: unknown }>();
  if (!catalog) return entries;
  for (const { columns, ...table } of catalog.tables) {
    const label = table.schema + '.' + table.name;
    entries.set('table:' + label, { label, value: table });
    for (const column of columns) entries.set('column:' + label + '.' + column.name, { label: '字段 ' + column.name, value: column });
  }
  for (const field of catalog.dimensions) entries.set('dimension:' + field.field, { label: '维度 ' + field.name, value: field });
  for (const metric of catalog.metrics) entries.set('metric:' + metric.id, { label: '指标 ' + metric.name, value: metric });
  return entries;
}

function changesBetween(before: Catalog | undefined, after: Catalog): Change[] {
  const previous = catalogEntries(before);
  const next = catalogEntries(after);
  const changes: Change[] = [];
  for (const [id, entry] of next) {
    const old = previous.get(id);
    if (!old) changes.push({ label: entry.label, kind: '新增' });
    else if (JSON.stringify(old.value) !== JSON.stringify(entry.value)) changes.push({ label: entry.label, kind: '修改' });
  }
  for (const [id, entry] of previous) {
    if (!next.has(id)) changes.push({ label: entry.label, kind: '移除' });
  }
  return changes;
}

export function CatalogWorkspace({ api, datasetId, canPublish, publishing, onDirty, onQueued }: {
  api: Api; datasetId: string; canPublish: boolean; publishing: boolean; onDirty:(dirty:boolean)=>void; onQueued: () => Promise<void>;
}) {
  const path = '/admin/datasets/' + datasetId;
  const source = useData<CatalogDraft>(api, path + '/catalog-draft', 4000);
  if (!source.data) return <Feedback error={source.error} loading={source.loading} />;
  return <CatalogEditors onDirty={onDirty} api={api} path={path} source={source.data} canPublish={canPublish} publishing={publishing} onQueued={onQueued} />;
}

function CatalogEditors({ api, path, source, canPublish, publishing, onDirty, onQueued }: {
  api: Api; path: string; source: CatalogDraft; canPublish: boolean; publishing: boolean; onDirty:(dirty:boolean)=>void; onQueued: () => Promise<void>;
}) {
  const [saved, setSaved] = useState<SavedDraft>(source);
  const [yaml, setYaml] = useState(source.yaml);
  const [mode, setMode] = useState<Mode>('form');
  const [busy, setBusy] = useState(false);
  const [review, setReview] = useState(false);
  const [message, setMessage] = useState<string>();
  const [error, setError] = useState<string>();
  const [conflict, setConflict] = useState(false);
  const parsed = useMemo(() => readCatalog(yaml), [yaml]);
  const dirty = yaml !== saved.yaml;
  useEffect(()=>onDirty(dirty),[dirty,onDirty]);
  const published = source.published;
  const changes = review ? changesBetween(published?.catalog, saved.catalog) : [];

  function setText(text: string) {
    setYaml(text);
    setReview(false);
    setError(undefined);
    setMessage(undefined);
  }

  function edit(path: (string | number)[], values: Record<string, unknown>, previous?: Record<string, unknown>) {
    if (!parsed.node) return;
    if (previous) {
      for (const [key, value] of Object.entries(values)) {
        if (JSON.stringify(previous[key]) !== JSON.stringify(value)) parsed.node.setIn([...path, key], value);
      }
    } else parsed.node.addIn(path, values);
    setText(parsed.node.toString({ lineWidth: 0 }));
  }

  async function run(operation: () => Promise<void>) {
    setBusy(true);
    setError(undefined);
    setMessage(undefined);
    try {
      await operation();
    } catch (error) {
      setError(errorText(error));
      if (error instanceof ApiError && error.status === 409) setConflict(true);
    } finally {
      setBusy(false);
    }
  }

  async function save() {
    await run(async () => {
      const next = await api<SavedDraft>(path + '/catalog-draft', { method: 'PUT', body: { yaml, revision: saved.revision } });
      setSaved(next);
      setYaml(next.yaml);
      setConflict(false);
      setMessage(`已保存草稿修订 ${next.revision}`);
    });
  }

  async function publish() {
    await run(async () => {
      await api(path + '/publish', { method: 'POST', body: { revision: saved.revision } });
      setReview(false);
      setMessage('目录发布任务已提交');
      await onQueued();
    });
  }

  async function reload() {
    await run(async () => {
      const next = await api<CatalogDraft>(path + '/catalog-draft');
      setSaved(next);
      setText(next.yaml);
      setConflict(false);
      setMessage('已加载服务器草稿');
    });
  }

  function downloadPublished() {
    if (!published) return;
    const href = URL.createObjectURL(new Blob([published.yaml], { type: 'text/yaml;charset=utf-8' }));
    const anchor = document.createElement('a');
    anchor.href = href;
    anchor.download = 'forgedata-catalog.yaml';
    anchor.click();
    URL.revokeObjectURL(href);
  }

  return <>
    <Panel title="目录草稿" action={<div className="catalog-tabs" aria-label="目录编辑方式">
      <button className={mode === 'form' ? 'secondary small active' : 'secondary small'} type="button" aria-pressed={mode === 'form'} onClick={() => setMode('form')}>表单编辑</button>
      <button className={mode === 'yaml' ? 'secondary small active' : 'secondary small'} type="button" aria-pressed={mode === 'yaml'} onClick={() => setMode('yaml')}>YAML 编辑</button>
    </div>}>
      <div className="catalog-actions">
        <button className="primary" type="button" disabled={busy || !dirty || Boolean(parsed.error)} onClick={() => { void save(); }}>保存草稿</button>
        <button className="secondary" type="button" disabled={!canPublish || publishing || busy || dirty} onClick={() => setReview(!review)}>发布目录</button>
        <span className="muted">{dirty ? '有未保存的修改' : saved.revision ? `草稿修订 ${saved.revision}` : '从现有目录生成'}</span>
      </div>
      <Feedback error={error ?? parsed.error} />
      {message && <p className="notice" role="status">{message}</p>}
      {conflict && <div className="catalog-conflict">
        <p>服务器草稿已更新。当前编辑内容仍在页面中，可核对服务器版本。</p>
        <details><summary>查看服务器草稿</summary><pre>{source.yaml}</pre></details>
        <button className="secondary small" type="button" disabled={busy} onClick={() => { void reload(); }}>用服务器草稿替换当前内容</button>
      </div>}
      {mode === 'yaml' && <div className="catalog-editor">
        <div className="catalog-editor-head">
          <label htmlFor="catalog-yaml">目录 YAML</label>
          <label className="secondary small file-button">导入 YAML
            <input type="file" accept=".yaml,.yml,text/yaml,application/yaml" aria-label="导入目录 YAML" disabled={busy}
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = '';
                if (!file || (dirty && !window.confirm('用文件替换尚未保存的目录内容？'))) return;
                void run(async () => {
                  const content = await file.text();
                  if (content.length > 160000) throw new Error('目录 YAML 超过 160000 个字符');
                  setText(content);
                });
              }} />
          </label>
        </div>
        <textarea id="catalog-yaml" value={yaml} onChange={(event) => setText(event.target.value)} spellCheck={false} rows={18} />
      </div>}
      {review && <section className="catalog-review" aria-label="发布变更">
        <h3>发布变更</h3>
        {changes.length ? <ul>{changes.map(({ label, kind }) => <li key={kind + label}>{kind} {label}</li>)}</ul>
          : <p>目录内容相同，本次发布会重新构建索引。</p>}
        <div className="actions">
          <button className="primary" type="button" disabled={busy || dirty || publishing} onClick={() => { void publish(); }}>确认发布</button>
          <button className="secondary" type="button" onClick={() => setReview(false)}>取消</button>
        </div>
      </section>}
      {published && <details className="catalog-published">
        <summary>已发布 YAML</summary>
        <button type="button" className="secondary small" onClick={downloadPublished}>导出 YAML</button>
        <pre>{published.yaml}</pre>
      </details>}
    </Panel>
    {mode === 'form' && parsed.catalog && <CatalogForms catalog={parsed.catalog} edit={edit} />}
  </>;
}
