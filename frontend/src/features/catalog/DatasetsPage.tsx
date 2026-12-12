import { Database, FileUp, Plus } from 'lucide-react';
import { useCallback, useRef, useState } from 'react';
import type { Api, Batch, Dataset, DimensionDraft, Metric } from '../../shared/api';
import { dateTime, errorText, Feedback, Panel, Status, useData } from '../../shared/ui';
import { Page, read } from '../../shared/ManagementPage';
import { CatalogWorkspace } from './CatalogWorkspace';
import { DimensionsPanel } from './DimensionsPanel';

import { ProposalWorkspace } from './ProposalWorkspace';

export function Datasets({ api, datasets, admin, reload, tenant }: { tenant:string; api: Api; datasets: Dataset[]; admin: boolean; reload: () => Promise<void> }) {
  const [dirty, setDirty] = useState(false);
  const dirtyRef = useRef(false);
  const [editorKey, setEditorKey] = useState(0);
  const trackDirty = useCallback((value: boolean) => {
    dirtyRef.current = value;
    setDirty(value);
  }, []);
  const [selected, setSelected] = useState('');
  const [create, setCreate] = useState(false);
  const [error, setError] = useState<string>();
  const [message, setMessage] = useState<string>();
  const [saving, setSaving] = useState(false);
  const dataset = datasets.find((item) => item.id === selected) ?? datasets[0];
  const detail = useData<{ dataset: Dataset; batches: Batch[]; canImport: boolean }>(
    api, admin && dataset ? '/admin/datasets/' + dataset.id : null, 4000,
  );
  const published = useData<{ snapshot: { metrics: Metric[]; dimensions: DimensionDraft[] } }>(
    api, !admin && dataset?.active_batch ? '/catalog/' + dataset.id : null,
  );
  const row = detail.data?.dataset ?? dataset;
  const fileActive = Boolean(detail.data?.batches.some((batch) => ['queued', 'running'].includes(batch.status)));

  async function submit(work: () => Promise<void>) {
    setSaving(true); setError(undefined); setMessage(undefined);
    try { await work(); }
    catch (error) { setError(errorText(error)); }
    finally { setSaving(false); }
  }

  return <Page title="数据与指标" description="管理数据集、业务元数据和已发布目录。">
    <Feedback error={error ?? detail.error ?? published.error} />
    {message && <p className="notice" role="status">{message}</p>}
    <div className="catalog-layout">
    <aside className="catalog-navigation" aria-label="数据集目录">
    <Panel title="数据集" action={admin && <button className="secondary small" onClick={() => setCreate(!create)}><Plus size={15} />新建数据集</button>}>
      {create && <form className="inline-form" onSubmit={(event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        void submit(async () => {
          const item = await api<{ id: string }>('/admin/datasets', { method: 'POST', body: { name: read(form, 'name'), source: read(form, 'source') } });
          setSelected(item.id); setCreate(false); await reload();
        });
      }}>
        <label>数据集名称<input name="name" required maxLength={120} placeholder="订单与退款" /></label>
        <label>数据来源<input name="source" required maxLength={500} placeholder="来源名称或地址" /></label>
        <button className="primary" disabled={saving}>创建</button>
      </form>}
      {datasets.length ? <div className="dataset-grid">{datasets.map((item) =>
        <button className={`dataset-card ${item.id === dataset?.id ? 'selected' : ''}`} key={item.id}
          aria-pressed={item.id === dataset?.id} onClick={() => { setSelected(item.id); setError(undefined); setMessage(undefined); }}>
          <Database size={18} /><span><strong>{item.name}</strong><small>{item.active_batch ? dateTime(item.last_published_at) : '尚未发布'}</small></span>
        </button>)}</div> : <p className="empty">暂无可访问的数据集</p>}
    </Panel>
    </aside>
    <div className="catalog-main">
    {row && <Panel title={row.name} action={<Status value={row.active_batch ? 'published' : '未发布'} />}>
      <dl className="facts"><div><dt>数据来源</dt><dd>{row.source_uri}</dd></div>
        <div><dt>最近发布</dt><dd>{dateTime(row.last_published_at)}</dd></div></dl>
      {admin && <div className="actions">
        {detail.data?.canImport && <label className={`secondary file-button ${fileActive || saving ? 'disabled' : ''}`}>
          <FileUp size={15} />导入验收 CSV
          <input type="file" accept=".csv,text/csv" aria-label="导入 CSV" disabled={fileActive || saving} onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = '';
            if (file) void submit(async () => {
              await api('/admin/datasets/' + row.id + '/import', { method: 'POST', body: file });
              setMessage('导入任务已提交'); await detail.refresh();
            });
          }} />
        </label>}
        <button className="secondary" disabled={fileActive || saving || !row.active_batch} onClick={() => {
          void submit(async () => {
            await api('/admin/datasets/' + row.id + '/refresh-values', { method: 'POST' });
            setMessage('取值刷新任务已提交'); await detail.refresh();
          });
        }}>刷新取值索引</button>
      </div>}
      {admin && detail.data?.canImport && <details className="import-guide"><summary>CSV 字段说明</summary>
        <p>每行一条交易明细。日期使用 YYYY-MM-DD，退款数量使用负数，单价使用非负数字。</p>
        <code>order_id,store,country,sku,product,channel,occurred_on,quantity,unit_price</code>
      </details>}
    </Panel>}
    {dataset && (dataset.active_batch || detail.data?.dataset.id === dataset.id && detail.data.dataset.active_batch) &&
      <ProposalWorkspace key={dataset.id} api={api} tenant={tenant} dataset={dataset.id} admin={admin} dirty={dirty}
        onSaved={() => { if (!dirtyRef.current) setEditorKey((key) => key + 1); }} />}
    {admin && dataset && <CatalogWorkspace key={dataset.id+editorKey} onDirty={trackDirty} api={api} datasetId={dataset.id}
      canPublish={Boolean(row?.active_batch)} publishing={fileActive || saving} onQueued={detail.refresh} />}
    {!admin && published.data && <>
      <Panel title="指标目录">
        <div className="item-list">{published.data.snapshot.metrics.map((metric) => <div className="item" key={metric.id}>
          <div><strong>{metric.name}</strong><small>{metric.description}</small></div><span className="chip">v{metric.version}</span>
        </div>)}</div>
      </Panel>
      <DimensionsPanel dimensions={published.data.snapshot.dimensions} admin={false} saving={false} save={() => Promise.resolve(false)} />
    </>}
    {admin && dataset && <Panel title="同步记录">
      {detail.data?.batches.length ? <div className="item-list">{detail.data.batches.map((batch) => <div className="item" key={batch.id}>
        <div><strong>{batch.source_name ?? batch.id.slice(0, 8)}</strong><small>{dateTime(batch.created_at)}{batch.row_count !== null && ` · ${batch.row_count.toLocaleString()} 行`}{batch.error && ` · ${batch.error}`}</small></div>
        <Status value={batch.status} />
      </div>)}</div> : <p className="empty">暂无数据同步记录</p>}
    </Panel>}
    </div>
    </div>
  </Page>;
}
