import { Trash2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import type { Api, Dataset, Preference } from '../../shared/api';
import { dimensionNames, errorText, Feedback, Panel, useData } from '../../shared/ui';
import { Page, read } from '../../shared/ManagementPage';

export function Memory({ api, datasets }: { api: Api; datasets: Dataset[] }) {
  const query = useData<Preference[]>(api, '/preferences');
  const [error, setError] = useState<string>();
  const [saving, setSaving] = useState(false);
  const active = datasets.filter((dataset) => dataset.active_batch);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const element = event.currentTarget;
    setSaving(true); setError(undefined);
    try {
      await api('/preferences', { method: 'PUT', body: { datasetId: read(form, 'dataset'), name: read(form, 'name'), value: read(form, 'value') } });
      element.reset(); await query.refresh();
    } catch (error) { setError(errorText(error)); }
    finally { setSaving(false); }
  }
  return <Page title="查询默认条件" description="管理跨会话使用的默认条件。当前问题中的明确条件优先。">
    <Panel title="保存默认条件">
      <Feedback error={error} />
      <form className="inline-form" onSubmit={(event) => { void save(event); }}>
        <label>数据集<select name="dataset" required>{!active.length && <option value="">没有已发布数据</option>}{active.map((dataset) => <option key={dataset.id} value={dataset.id}>{dataset.name}</option>)}</select></label>
        <label>维度<select name="name"><option value="store">门店</option><option value="country">国家或地区</option><option value="channel">渠道</option></select></label>
        <label>默认值<input name="value" required maxLength={180} placeholder="填写目录中的值" /></label>
        <button className="primary" disabled={saving || !active.length}>保存条件</button>
      </form>
    </Panel>
    <Panel title="已保存条件">
      <Feedback error={query.error} loading={query.loading} />
      <div className="item-list">{query.data?.map((memory) => <div className="item" key={memory.dataset_id + memory.name}>
        <div><strong>{dimensionNames[memory.name]} · {memory.value}</strong><small>{datasets.find((dataset) => dataset.id === memory.dataset_id)?.name}</small></div>
        <button className="icon danger" aria-label={'删除条件 ' + memory.value} onClick={() => {
          void api('/preferences/' + memory.dataset_id + '/' + memory.name, { method: 'DELETE' }).then(query.refresh).catch((error) => setError(errorText(error)));
        }}><Trash2 size={16} /></button>
      </div>)}</div>
      {!query.loading && !query.data?.length && <p className="empty">暂无跨会话默认条件</p>}
    </Panel>
  </Page>;
}
