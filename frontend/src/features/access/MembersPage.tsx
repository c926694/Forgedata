import { ClipboardCopy, Plus, Trash2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import type { Api, Dataset, Member } from '../../shared/api';
import { errorText, Feedback, Panel, useData } from '../../shared/ui';
import { Page, read } from '../../shared/ManagementPage';

const roleNames = { admin: '管理员', analyst: '运营成员', service: '服务成员' };
function GrantEditor({ datasets, grants }: { datasets: Dataset[]; grants?: Record<string, string[]> }) {
  return <fieldset className="grant-editor span-full"><legend>数据授权</legend>
    {datasets.length ? datasets.map((dataset) => <div key={dataset.id}>
      <label><input type="checkbox" name="access" value={dataset.id} defaultChecked={Boolean(grants?.[dataset.id])} />{dataset.name}</label>
      <input aria-label={dataset.name + '授权门店'} name={'store-' + dataset.id} defaultValue={grants?.[dataset.id]?.join('、')}
        placeholder="授权门店以顿号分隔，留空可查看整个数据集" />
    </div>) : <p className="muted">登记数据集后可授予数据权限</p>}
  </fieldset>;
}
export function Access({ api, datasets }: { api: Api; datasets: Dataset[] }) {
  const query = useData<Member[]>(api, '/admin/members');
  const [edit, setEdit] = useState<Member | 'new' | null>(null);
  const [error, setError] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [credential, setCredential] = useState<{ token: string; tenantId: string }>();
  const [copy, setCopy] = useState(false);
  const member = edit && edit !== 'new' ? edit : undefined;
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const grants = Object.fromEntries(form.getAll('access').map(String).map((id) => [id, read(form, 'store-' + id).split('、').map((part) => part.trim()).filter(Boolean)]));
    const role = read(form, 'role');
    const body = member ? { role, grants } : {
      role, grants, username: read(form, 'username'), displayName: read(form, 'displayName'), password: read(form, 'password') || undefined,
    };
    setSaving(true); setError(undefined);
    try {
      await api('/admin/members' + (member ? '/' + member.id : ''), { method: member ? 'PATCH' : 'POST', body });
      setEdit(null); await query.refresh();
    } catch (error) { setError(errorText(error)); }
    finally { setSaving(false); }
  }
  return <Page title="成员与权限" description="管理租户成员、数据集授权和 MCP 凭据。">
    <Feedback error={error} />
    <Panel title="成员" action={<button className="secondary small" onClick={() => setEdit('new')}><Plus size={15} />添加成员</button>}>
      <Feedback error={query.error} loading={query.loading} />
      {edit && <form key={member?.id ?? 'new'} className="form-grid" onSubmit={(event) => { void save(event); }}>
        {!member && <>
          <label>账号<input name="username" type="text" required /></label><label>姓名<input name="displayName" required /></label>
          <label>初始密码<input name="password" type="password" autoComplete="new-password" placeholder="仅新账户需要" /></label>
        </>}
        <label>角色<select name="role" defaultValue={member?.role ?? 'analyst'}>{Object.entries(roleNames).map(([key, name]) => <option key={key} value={key}>{name}</option>)}</select></label>
        <GrantEditor datasets={datasets} grants={member?.grants} />
        <div className="actions span-full"><button className="primary" disabled={saving}>保存权限</button><button className="secondary" type="button" onClick={() => setEdit(null)}>取消</button></div>
      </form>}
      <div className="item-list">{query.data?.map((item) => <div className="item" key={item.id}>
        <div><strong>{item.display_name}</strong><small>{item.username}</small></div><span className="chip">{roleNames[item.role]}</span>
        <button className="secondary small" onClick={() => setEdit(item)}>编辑权限</button>
        {item.role === 'service' && <button className="secondary small" onClick={() => {
          setCopy(false); setError(undefined);
          void api<{ token: string; tenantId: string }>('/admin/members/' + item.id + '/token', { method: 'POST' }).then(setCredential).catch((error) => setError(errorText(error)));
        }}>签发凭据</button>}
        <button className="icon danger" aria-label={'移除 ' + item.display_name} onClick={() => {
          if (window.confirm('确认移除该成员在当前工作区的权限？')) void api('/admin/members/' + item.id, { method: 'DELETE' })
            .then(query.refresh).catch((error) => setError(errorText(error)));
        }}><Trash2 size={15} /></button>
      </div>)}</div>
    </Panel>
    {credential && <Panel title="MCP 凭据" action={<button className="secondary small" onClick={() => setCredential(undefined)}>关闭</button>}>
      <div className="credential"><p>凭据有效期一天。客户端请求需要 Authorization 和 X-Tenant-ID。</p>
        <pre>{JSON.stringify({ url: location.origin + '/api/mcp', headers: { Authorization: 'Bearer ' + credential.token, 'X-Tenant-ID': credential.tenantId } }, null, 2)}</pre>
        <button className="secondary small" onClick={() => { void navigator.clipboard.writeText(credential.token).then(() => setCopy(true)).catch((error) => setError(errorText(error))); }}>
          <ClipboardCopy size={15} />{copy ? '已复制' : '复制令牌'}</button>
      </div>
    </Panel>}
  </Page>;
}
