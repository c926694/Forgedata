import { Activity, BookOpen, ChevronDown, Database, LogOut, Menu, MessageSquare, PanelLeftClose, PanelLeftOpen, PanelRightOpen, Plus, Shield } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { client, type Conversation, type Dataset, type Event, type Profile } from '../shared/api';
import { errorText, Feedback, useData } from '../shared/ui';
import { Datasets } from '../features/catalog/DatasetsPage';
import { Memory } from '../features/memory/PreferencesPage';
import {Requests} from '../features/access/Requests';
import { Access } from '../features/access/MembersPage';
import { Operations } from '../features/operations/OperationsPage';
import { Inspector } from '../features/workspace/RunInspector';
import { Workspace } from '../features/workspace/Workspace';
import {Campaigns,Governance} from '../features/operations/Governance';
import { Development } from '../features/operations/Development';
import { Workflow, BookMarked } from 'lucide-react';
import { Dashboards } from '../features/workspace/Dashboards';
import { SqlWorkbench } from '../features/workspace/AnswerTools';
import { LayoutDashboard, SquareTerminal } from 'lucide-react';
import { Mark, ThemeButton, type Theme } from './Appearance';

const navigation = [
  { id: 'ask', label: '问数工作台', icon: MessageSquare },
  { id: 'boards', label: '业务看板', icon: LayoutDashboard },
  { id: 'sql', label: 'SQL 工作台', icon: SquareTerminal },
  { id:'campaigns',label:'营销分析',icon:Activity },
  { id:'governance',label:'治理与运维',icon:Database,admin:true },
  { id:'assets',label:'元数据与语义层',icon:BookMarked,admin:true },
  { id:'development',label:'数据开发与运维',icon:Workflow,admin:true },
  { id: 'data', label: '数据与指标', icon: Database },
  { id: 'memory', label: '查询默认条件', icon: BookOpen },
  { id: 'operations', label: '运行与评测', icon: Activity },
  {id:'requests',label:'访问申请',icon:Shield},
  { id: 'access', label: '成员与权限', icon: Shield, admin: true },
] as const;
type Page = typeof navigation[number]['id'];

export function Console({ profile, onLogout, error, theme, toggleTheme }: {
  profile: Profile; onLogout: () => Promise<void>; error?: string; theme: Theme | null; toggleTheme: () => void;
}) {
  const [tenant, setTenant] = useState(() => {
    const stored = localStorage.getItem('forgedata-tenant');
    return profile.memberships.find((entry) => entry.tenant_id === stored)?.tenant_id ?? profile.memberships[0].tenant_id;
  });
  const [page, setPage] = useState<Page>('ask');
  const [script,setScript] = useState<{datasetId:string;sql:string}>();
  const [conversation, setConversation] = useState<string | null>(null);
  const [collapsed, setCollapsed] = useState(false);
  const [mobile, setMobile] = useState(false);
  const [inspectOpen, setInspectOpen] = useState(false);
  const [inspected, setInspected] = useState<{ id: string; events?: Event[] }>();
  const [actionError, setActionError] = useState<string>();
  const api = useMemo(() => client(tenant), [tenant]);
  const datasetsQuery = useData<Dataset[]>(api, '/datasets', 5000);
  const conversations = useData<Conversation[]>(api, '/conversations', 8000);
  const membership = profile.memberships.find((entry) => entry.tenant_id === tenant)!;
  const admin = membership.role === 'admin';
  const datasets = datasetsQuery.data ?? [];
  const item = navigation.find((element) => element.id === page)!;
  const session = conversations.data?.find((session) => session.id === conversation);

  function selectPage(page: Page) {
    setScript(undefined);
    setPage(page);
    setMobile(false);
    setActionError(undefined);
  }
  const inspect = useCallback((id: string, events?: Event[], open = true) => {
    setInspected({ id, events });
    if (open) setInspectOpen(true);
  }, []);
  async function newConversation() {
    const result = await api<{ id: string }>('/conversations', { method: 'POST' });
    setConversation(result.id); setInspected(undefined); selectPage('ask');
    await conversations.refresh();
    return result.id;
  }

  return <div className={`shell${collapsed ? ' nav-collapsed' : ''}${mobile ? ' mobile-open' : ''}${inspectOpen && page === 'ask' || inspectOpen && inspected ? ' has-inspector' : ''}`}>
    <a className="skip" href="#main-content">跳到主要内容</a>
    {mobile && <button className="mobile-backdrop" onClick={() => setMobile(false)} aria-label="关闭导航" />}
    <aside className="sidebar" aria-label="工作区导航">
      <div className="sidebar-brand">
        <span className="brand"><Mark /><strong>Forgedata</strong></span>
        <button className="icon desktop-toggle" onClick={() => setCollapsed(!collapsed)} aria-label={collapsed ? '展开侧栏' : '收起侧栏'} title={collapsed ? '展开侧栏' : '收起侧栏'}>
          {collapsed ? <PanelLeftOpen size={16} /> : <PanelLeftClose size={16} />}
        </button>
      </div>
      <div className="sidebar-main">
        <label className="workspace-select"><span className="workspace-avatar">{membership.name.slice(0, 1)}</span>
          <select aria-label="当前工作区" value={tenant} onChange={(event) => {
            setTenant(event.target.value); localStorage.setItem('forgedata-tenant', event.target.value); setConversation(null); setInspected(undefined); selectPage('ask');
          }}>{profile.memberships.map((entry) => <option key={entry.tenant_id} value={entry.tenant_id}>{entry.name}</option>)}</select><ChevronDown size={14} /></label>
        <nav aria-label="功能导航">{navigation.filter((entry) => !('admin' in entry) || admin).map((entry) =>
          <button key={entry.id} className={`nav-item ${page === entry.id ? 'active' : ''}`} aria-current={page === entry.id ? 'page' : undefined}
            title={entry.label} onClick={() => { selectPage(entry.id); if (entry.id !== 'ask') setInspected(undefined); }}>
            <entry.icon size={16} /><span>{entry.label}</span>
          </button>)}</nav>
        <div className="recent">
          <div className="recent-header"><span>最近会话</span><button className="icon small" title="新建会话" aria-label="新建会话"
            onClick={() => { void newConversation().catch((error) => setActionError(errorText(error))); }}><Plus size={16} /></button></div>
          {conversations.data?.length ? conversations.data.map((entry) => <button key={entry.id} className={`session ${page === 'ask' && conversation === entry.id ? 'active' : ''}`}
            onClick={() => { setConversation(entry.id); setInspected(undefined); selectPage('ask'); }} title={entry.title}>
            <MessageSquare size={13} /><span>{entry.title}</span></button>) : <p className="muted recent-empty">{conversations.loading ? '加载会话…' : '还没有会话'}</p>}
        </div>
      </div>
      <div className="sidebar-footer"><div className="avatar" title={profile.account.display_name}>{profile.account.display_name.slice(0, 1)}</div>
        <div className="account"><strong>{profile.account.display_name}</strong><small>{admin ? '管理员' : '运营成员'}</small></div>
        <button className="icon" title="退出登录" aria-label="退出登录" onClick={() => { void onLogout(); }}><LogOut size={16} /></button>
      </div>
    </aside>

    <div className="work">
      <header className="work-header">
        <button className="icon mobile-menu" aria-label="打开导航" onClick={() => setMobile(true)}><Menu size={19} /></button>
        <div className="breadcrumb"><item.icon size={16} /><span>{item.label}</span>{page === 'ask' && session && <><i>/</i><strong>{session.title}</strong></>}</div>
        <div className="header-buttons">
          {page === 'ask' && <button className="secondary small new-button" onClick={() => {
            void newConversation().catch((error) => setActionError(errorText(error)));
          }}><Plus size={15} /><span>新建会话</span></button>}
          <ThemeButton theme={theme} toggle={toggleTheme} />
          {(page === 'ask' || inspected) && <button className="icon" onClick={() => setInspectOpen(!inspectOpen)}
            aria-label={inspectOpen ? '收起运行详情' : '展开运行详情'} aria-expanded={inspectOpen} title="运行详情"><PanelRightOpen size={17} /></button>}
        </div>
      </header>
      {(error || actionError || datasetsQuery.error) && <div className="shell-feedback"><Feedback error={error ?? actionError ?? datasetsQuery.error} /></div>}
      <main id="main-content" className="content" key={tenant}>
        {page === 'ask' && <Workspace api={api} tenant={tenant} datasets={datasets} conversation={conversation}
          create={newConversation} refreshSessions={conversations.refresh} inspect={inspect}
          openSql={(datasetId,sql)=>{selectPage('sql');setScript({datasetId,sql});setInspected(undefined);}} />}
        {page === 'data' && <Datasets tenant={tenant} api={api} datasets={datasets} admin={admin} reload={datasetsQuery.refresh} />}
        {page === 'boards' && <Dashboards api={api}/>}
        {page === 'sql' && <SqlWorkbench api={api} datasets={datasets} initial={script} />}
        {page==='campaigns'&&<Campaigns api={api}/>}
        {page==='governance'&&admin&&<Governance api={api} datasets={datasets}/>}
        {admin && (page==='development'||page==='assets') && <Development key={page} api={api} datasets={datasets} assets={page==='assets'}/>}
        {page === 'memory' && <Memory api={api} datasets={datasets} />}
        {page === 'operations' && <Operations api={api} admin={admin} datasets={datasets} inspect={inspect} />}
        {page==='requests' && <Requests api={api} admin={admin}/>}
        {page === 'access' && admin && <Access api={api} datasets={datasets} />}
      </main>
    </div>
    {inspectOpen && (page === 'ask' || inspected) && <Inspector api={api} runId={inspected?.id ?? null} events={inspected?.events} close={() => setInspectOpen(false)} />}
  </div>;
}
