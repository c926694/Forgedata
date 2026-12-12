import {Semantics} from './Semantics';
import { useState, type FormEvent } from 'react';
import type { DimensionDraft } from '../../shared/api';
import { read } from '../../shared/ManagementPage';
import { Panel } from '../../shared/ui';
import type { Catalog, CatalogColumn, CatalogMetric } from './catalog-yaml';
import { DimensionsPanel } from './DimensionsPanel';

const formulas = {
  gross_sales: '销售金额', net_sales: '净销售额', refund_amount: '退款金额',
  refund_rate: '金额退款率', orders: '订单数', units: '销量', average_order: '客单价',
};
const indexedColumns = new Set(['country', 'store', 'sku', 'product', 'channel']);
const aliases = (form: FormData) => read(form, 'aliases').split('、').map((word) => word.trim()).filter(Boolean);

export function CatalogForms({ catalog, edit }: {
  catalog: Catalog;
  edit: (path: (string | number)[], values: Record<string, unknown>, previous?: Record<string, unknown>) => void;
}) {
  const [tableOpen, setTableOpen] = useState(false);
  const [columnName, setColumnName] = useState<string>();
  const [metricId, setMetricId] = useState<string | true>();
  const [section, setSection] = useState<'fields' | 'dimensions' | 'metrics'>('fields');
  const table = catalog.tables[0];
  const metric = catalog.metrics.find(({ id }) => id === metricId);

  function editMetric(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const item: CatalogMetric = {
      id: metric?.id ?? read(form, 'id'), name: read(form, 'name'), formula: read(form, 'formula'),
      description: read(form, 'description'), aliases: aliases(form), dimensions: form.getAll('dimensions').map(String),
      enabled: form.has('enabled'),
      ...(read(form,'unit')?{unit:read(form,'unit')}:{}),
    };
    const index = catalog.metrics.findIndex(({ id }) => id === item.id);
    edit(index < 0 ? ['metrics'] : ['metrics', index], item, index < 0 ? undefined : catalog.metrics[index]);
    setMetricId(undefined);
  }

  function editDimension(item: DimensionDraft) {
    const index = catalog.dimensions.findIndex(({ field }) => field === item.field);
    edit(['dimensions', index], item, catalog.dimensions[index]);
    return Promise.resolve(true);
  }

  return <>
    <Panel title="业务语义">
      <details className="studio"><summary>业务域、术语、枚举与示例问答</summary>
        <Semantics key={JSON.stringify(table.semantics)} initial={table.semantics} save={semantics=>edit(['tables',0],{semantics},table)}/>
      </details>
    </Panel>
    <nav className="page-tabs catalog-sections" aria-label="元数据分类">
      <button type="button" aria-pressed={section === 'fields'} onClick={() => setSection('fields')}>表与字段</button>
      <button type="button" aria-pressed={section === 'dimensions'} onClick={() => setSection('dimensions')}>维度</button>
      <button type="button" aria-pressed={section === 'metrics'} onClick={() => setSection('metrics')}>指标</button>
    </nav>
    {section === 'fields' && <Panel title="业务表与字段" action={<button className="secondary small" type="button" onClick={() => setTableOpen(!tableOpen)}>编辑表说明</button>}>
      <dl className="facts"><div><dt>业务表</dt><dd>{table.schema}.{table.name}</dd></div><div><dt>说明</dt><dd>{table.description}</dd></div></dl>
      {tableOpen && <form className="form-grid" onSubmit={(event) => {
        event.preventDefault();
        edit(['tables', 0], { description: read(new FormData(event.currentTarget), 'description') }, table);
        setTableOpen(false);
      }}>
        <label className="span-full">表说明<textarea name="description" required defaultValue={table.description} /></label>
        <div className="actions span-full"><button className="primary">保存表说明</button>
          <button className="secondary" type="button" onClick={() => setTableOpen(false)}>取消</button></div>
      </form>}
      <div className="item-list">{table.columns.map((column, index) => <div key={column.name}>
        <div className="item"><div><strong>{column.name}</strong><small>{column.type} · {column.description}</small></div>
          <span className="chip">{column.enabled ? column.sync_values ? '索引取值' : '启用' : '停用'}</span>
          <button className="secondary small" type="button" onClick={() => setColumnName(column.name)} aria-label={`编辑字段 ${column.name}`}>编辑字段</button>
        </div>
        {columnName === column.name && <ColumnForm column={column} cancel={() => setColumnName(undefined)} save={(values) => {
          edit(['tables', 0, 'columns', index], values, column);
          setColumnName(undefined);
        }} />}
      </div>)}</div>
    </Panel>}

    {section === 'dimensions' && <DimensionsPanel dimensions={catalog.dimensions} admin saving={false} save={editDimension} />}

    {section === 'metrics' && <Panel title="指标目录" action={<button className="secondary small" type="button" onClick={() => setMetricId(true)}>新增指标</button>}>
      {metricId && <form className="form-grid" key={metric?.id ?? 'new-metric-form'} onSubmit={editMetric}>
        <label>指标 ID<input name="id" defaultValue={metric?.id} readOnly={Boolean(metric)} required pattern="[a-z][a-z0-9_]*" /></label>
        <label>指标名称<input name="name" defaultValue={metric?.name} required /></label>
        <label>指标单位<input name="unit" maxLength={24} defaultValue={metric?.unit} /></label>
        <label>计算方式<select name="formula" defaultValue={metric?.formula ?? 'gross_sales'}>
          {Object.entries(formulas).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
        </select></label>
        <label>别名<input name="aliases" defaultValue={metric?.aliases.join('、')} placeholder="以顿号分隔" /></label>
        <label className="span-full">指标口径<textarea name="description" defaultValue={metric?.description} required rows={3} /></label>
        <fieldset className="span-full check-grid"><legend>允许的分析维度</legend>
          {catalog.dimensions.map(({ field, name, enabled }) => <label key={field}>
            <input name="dimensions" type="checkbox" value={field} defaultChecked={metric ? metric.dimensions.includes(field) : enabled} />{name}
          </label>)}
        </fieldset>
        <fieldset className="span-full check-grid"><legend>发布状态</legend>
          <label><input type="checkbox" name="enabled" defaultChecked={metric?.enabled !== false} />启用</label>
        </fieldset>
        <div className="actions span-full"><button className="primary">保存指标</button>
          <button className="secondary" type="button" onClick={() => setMetricId(undefined)}>取消</button></div>
      </form>}
      {!catalog.metrics.length && <p className="empty">暂无指标</p>}
      <div className="item-list">{catalog.metrics.map((item) => <div className="item" key={item.id}>
        <div><strong>{item.name}</strong><small>{item.description}</small></div>
        <span className="chip">{item.enabled ? '启用' : '停用'}</span>
        <button className="secondary small" type="button" onClick={() => setMetricId(item.id)} aria-label={`编辑指标 ${item.name}`}>编辑指标</button>
      </div>)}</div>
    </Panel>}
  </>;
}

function ColumnForm({ column, save, cancel }: {
  column: CatalogColumn; save: (values: Partial<CatalogColumn>) => void; cancel: () => void;
}) {
  return <form className="form-grid" onSubmit={(event) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    save({ description: read(form, 'description'), aliases: aliases(form), enabled: form.has('enabled'), sync_values: form.has('sync_values') });
  }}>
    <label>字段<input value={column.name} readOnly /></label>
    <label>字段别名<input name="aliases" defaultValue={column.aliases.join('、')} placeholder="以顿号分隔" /></label>
    <label className="span-full">字段说明<textarea name="description" required defaultValue={column.description} /></label>
    <fieldset className="span-full check-grid"><legend>字段状态</legend>
      <label><input type="checkbox" name="enabled" defaultChecked={column.enabled} />启用</label>
      {indexedColumns.has(column.name) && <label><input type="checkbox" name="sync_values" defaultChecked={column.sync_values} />索引实际取值</label>}
    </fieldset>
    <div className="actions span-full"><button className="primary">保存字段</button>
      <button className="secondary" type="button" onClick={cancel}>取消</button></div>
  </form>;
}
