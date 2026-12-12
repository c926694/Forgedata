import { useState } from 'react';
import type { DimensionDraft } from '../../shared/api';
import { read } from '../../shared/ManagementPage';
import { Panel } from '../../shared/ui';

export function DimensionsPanel({ dimensions, admin, saving, save }: {
  dimensions: DimensionDraft[];
  admin: boolean;
  saving: boolean;
  save: (input: DimensionDraft) => Promise<boolean>;
}) {
  const [edit, setEdit] = useState<DimensionDraft>();
  return <Panel title="维度目录">
    {edit && <form className="form-grid" key={edit.field} onSubmit={async (event) => {
      event.preventDefault();
      const form = new FormData(event.currentTarget);
      const saved = await save({
        field: edit.field, name: read(form, 'name'), description: read(form, 'description'), enabled: form.has('enabled'),
        aliases: read(form, 'aliases').split('、').map((word) => word.trim()).filter(Boolean),
      });
      if (saved) setEdit(undefined);
    }}>
      <label>字段<input value={edit.field} readOnly /></label>
      <label>维度名称<input name="name" defaultValue={edit.name} required maxLength={80} /></label>
      <label>别名<input name="aliases" defaultValue={edit.aliases.join('、')} placeholder="以顿号分隔" /></label>
      <label className="span-full">维度说明<textarea name="description" defaultValue={edit.description} required maxLength={1000} rows={3} /></label>
      <fieldset className="span-full check-grid"><legend>发布状态</legend>
        <label><input type="checkbox" name="enabled" defaultChecked={edit.enabled} />启用</label>
      </fieldset>
      <div className="actions span-full"><button className="primary" disabled={saving}>保存维度</button>
        <button className="secondary" type="button" onClick={() => setEdit(undefined)}>取消</button></div>
    </form>}
    <div className="item-list">{dimensions.map((entry) => <div className="item" key={entry.field}>
      <div><strong>{entry.name}</strong><small>{entry.field} · {entry.description}</small></div>
      <span className="chip">{entry.enabled ? '启用' : '停用'}</span>
      {admin && <button className="secondary small" onClick={() => setEdit(entry)}>编辑维度</button>}
    </div>)}</div>
  </Panel>;
}
