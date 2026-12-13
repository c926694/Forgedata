import { useState } from 'react';
import type { Api, Dataset } from '../../shared/api';
import { Page } from '../../shared/ManagementPage';
import { dateTime, errorText, Feedback, Panel, Status, useData } from '../../shared/ui';

type Asset = {
  asset: string;
  fields: Record<string, string>;
  assignment?: { owner:string; domain: string; process: string };
  drift: { field: string; before?: string; after?: string; metrics: string[] }[];
};
type Task = {
  id: string;
  created_at: string;
  seconds: string;
  row_count: number;
  source_name: string;
  source_batch_id?: string;
  status: string;
  error?: string;
  catalog_revision: number;
};
type Report = {
  inventory: Asset[];
  tasks: Task[];
  requests: {
    id: string;
    reason: string;
    status: 'pending' | 'returned' | 'queued';
    batch_id: string;
    replacement?: string;
    outcome?: { status: string; error?: string };
  }[];
  feedback: { total: string; positive: string };
  runs: { successes: string; total: string };
  checks?: { name: string; passed: number; total: number }[];
};
export function Governance({ api, datasets }: { api: Api; datasets: Dataset[] }) {
  const [selection, select] = useState('');
  const dataset = datasets.find((item) => item.id === selection) ?? datasets[0];
  const members=useData<{id:string;display_name:string}[]>(api,'/admin/members');
  const report = useData<Report>(api, dataset ? '/admin/governance/' + dataset.id : null, 8000);
  const [error, setError] = useState('');
  const [date, setDate] = useState('');
  const data = report.data;
  const [notice, setNotice] = useState('');
  async function suggest(asset: Asset) {
    try {
      const draft = await api<{ id: string }>('/datasets/' + dataset.id + '/catalog-proposals', {
        method: 'POST',
        body: { reason: '请核对字段变化及受影响的指标，更新相关业务说明：' + JSON.stringify(asset.drift) },
      });
      setNotice('已创建建议 ' + draft.id.slice(0, 6) + '，请在数据与指标中核对。');
    } catch (error) {
      setError(errorText(error));
    }
  }
  const tasks = data?.tasks.filter((task) => !date || task.created_at.startsWith(date)) ?? [];
  async function action(path: string, body: unknown) {
    setError('');
    try {
      await api('/admin/governance/' + path, { method: 'POST', body });
      await report.refresh();
    } catch (error) {
      setError(errorText(error));
    }
  }
  return (
    <Page title='治理与运维' description='业务表按工作区维护归属。任务及问数统计按数据集查看。'>
      <select aria-label='运维数据集' value={dataset?.id ?? ''} onChange={(event) => select(event.target.value)}>
        {datasets.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select>
      <Feedback error={error || report.error} loading={!!dataset && report.loading} />
      {data && (
        <>
          <Panel title='质量与反馈'>
            <div className='studio'>
              <p>
                问数执行成功 {data.runs.successes} / {data.runs.total} 次　工作区好评 {data.feedback.positive} /
                {' '}
                {data.feedback.total} 次
              </p>
              <p>
                最近一次评测{' '}
                {data.checks?.map((check) => check.name + ' ' + check.passed + '/' + check.total).join(' · ') ??
                  '暂无记录'}
              </p>
            </div>
          </Panel>
          <Panel title={'业务表 · 未归属 ' + data.inventory.filter((item) => !item.assignment).length}>
            {data.inventory.map((item) => (
              <details className='studio' key={item.asset}>
                <summary>
                  {item.asset} ·{' '}
                  {item.assignment ? item.assignment.domain + ' / ' + item.assignment.process : '未归属'} ·{' '}
                  {item.drift.length} 项差异
                </summary>
                <form
                  className='actions'
                  onSubmit={(event) => {
                    event.preventDefault();
                    void action('assign', {
                      asset: item.asset,datasetId:dataset.id,
                      ...Object.fromEntries(new FormData(event.currentTarget)),
                    });
                  }}
                >
                  <select aria-label="负责人" required name="owner" defaultValue={item.assignment?.owner}>
                    {members.data?.map(m=><option key={m.id} value={m.id}>{m.display_name}</option>)}
                  </select>
                  <input required name='domain' placeholder='业务域' defaultValue={item.assignment?.domain} />
                  <input required name='process' placeholder='业务过程' defaultValue={item.assignment?.process} />
                  <button className='secondary'>保存归属与字段基准</button>
                </form>
                {item.drift.length > 0 && item.asset === 'retail_lines' && (
                  <button
                    className='secondary'
                    onClick={() => void suggest(item)}
                  >
                    创建目录建议
                  </button>
                )}
                {notice && <p role='status'>{notice}</p>}
                {item.drift.map((change) => (
                  <p key={change.field}>
                    {change.field} · {change.before ?? '新增'} → {change.after ?? '已移除'} · 受影响指标{' '}
                    {change.metrics.join('、') || '无'}
                  </p>
                ))}
                <pre>{JSON.stringify(item.fields,null,2)}</pre>
              </details>
            ))}
          </Panel>
          <Panel title='重跑审批'>
            {data.requests.map((item) => (
              <div className='studio' key={item.id}>
                <p>
                  {item.batch_id} · {item.reason} · {({
                    pending: '待审核', returned: '已退回', queued: '已批准',
                  })[item.status]}
                </p>
                {item.replacement && (
                  <p>重跑批次 {item.replacement} {item.outcome && <Status value={item.outcome.status} />}</p>
                )}
                {item.outcome?.error && <p role='alert'>{item.outcome.error}</p>}
                {item.status === 'pending' && (
                  <div className='actions'>
                    <button
                      className='primary'
                      onClick={() => void action('review', { id: item.id, approve: true })}
                    >
                      批准并重跑
                    </button>
                    <button
                      className='secondary'
                      onClick={() => void action('review', { id: item.id, approve: false })}
                    >
                      退回
                    </button>
                  </div>
                )}
              </div>
            ))}
          </Panel>
          <Panel
            title='最近 100 次任务'
            action={
              <input
                type='date'
                aria-label='任务日期 UTC'
                value={date}
                onChange={(event) => setDate(event.target.value)}
              />
            }
          >
            <p className='studio'>
              发布 {tasks.filter((task) => task.status === 'published').length} 次 · 失败{' '}
              {tasks.filter((task) => task.status === 'failed').length} 次 · 最长{' '}
              {Math.max(0, ...tasks.map((task) => Number(task.seconds)))} 秒
            </p>
            {tasks.map((task) => (
              <details key={task.id} className='studio'>
                <summary>
                  {dateTime(task.created_at)} · {task.status} · {task.source_name} · {task.seconds ?? '—'} 秒
                </summary>
                <p>
                  批次 {task.id} · 数据来源 {task.source_batch_id ?? task.id} · 草稿修订 {task.catalog_revision} ·
                  {' '}
                  {task.row_count ?? '—'} 行
                </p>
                {task.error && <p role='alert'>{task.error}</p>}
                {task.status === 'failed' && (
                  <form
                    className='actions'
                    onSubmit={(event) => {
                      event.preventDefault();
                      void action('request', {
                        batch: task.id,
                        reason: new FormData(event.currentTarget).get('reason'),
                      });
                    }}
                  >
                    <input required name='reason' placeholder='问题与修复措施' />
                    <button className='secondary'>申请重跑</button>
                  </form>
                )}
              </details>
            ))}
          </Panel>
        </>
      )}
    </Page>
  );
}

type Campaign = {
  campaign: string;
  units: string;
  matched: string;
  orders: string;
  matched_orders: string;
  revenue: string;
  first: string;
  last: string;
};
type Product = { sku: string; product: string; units: string; matched: string; remaining: string; orders: string };
type Audience = {
  received: boolean;
  starts_on: string;
  ends_on: string;
  households: number;
  purchasing_households: number;
  orders: number;
  units: string;
  units_per_household: string | null;
};
export function Campaigns({ api }: { api: Api }) {
  const list = useData<Campaign[]>(api, '/campaigns');
  const [selected, setSelected] = useState('');
  const current = list.data?.find((item) => item.campaign === selected) ?? list.data?.[0];
  const detail = useData<Product[]>(api, current ? '/campaigns/' + current.campaign : null);
  const audiences = useData<Audience[]>(api, current ? '/campaigns/' + current.campaign + '/audiences' : null);
  const [analysis, setAnalysis] = useState('');
  const [busy, setBusy] = useState(false);
  async function analyze(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setAnalysis('正在核对活动与商品数据…');
    try {
      const result = await api<{ campaign: string; reason: string; answer: string }>('/campaigns/analyze', {
        method: 'POST',
        body: { previous:analysis,current: current?.campaign, question: new FormData(event.currentTarget).get('question') },
      });
      setSelected(result.campaign);
      setAnalysis(result.reason + '\n' + result.answer);
    } catch (error) {
      setAnalysis(errorText(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Page
      title='营销分析'
      description='Complete Journey 公开样本 · 2017 年。按活动有效期和可用券商品统计，同一商品可能参加多场活动。'
    >
      <Feedback error={list.error || detail.error} loading={list.loading} />
      {list.data?.length === 0 && <p>尚未导入公开活动数据</p>}
      {current && (
        <>
          <Panel
            title='活动核销分析'
            action={
              <select
                aria-label='营销活动'
                disabled={busy}
                value={current.campaign}
                onChange={(event) => {
                  setAnalysis('');
                  setSelected(event.target.value);
                }}
              >
                {list.data?.map((item) => (
                  <option key={item.campaign} value={item.campaign}>
                    活动 {item.campaign} · {item.matched} 件
                  </option>
                ))}
              </select>
            }
          >
            <div className='studio'>
              <p>交易日期 {current.first.slice(0, 10)} 至 {current.last.slice(0, 10)}</p>
              <h2>
                {current.matched} 件 · 占销量 {Number(current.units)
                  ? (100 * Number(current.matched) / Number(current.units)).toFixed(2) + '%'
                  : '无法计算'}
              </h2>
              <p>
                可用券商品共 {current.units} 件，涉及 {current.orders} 个购物篮，其中 {current.matched_orders}{' '}
                个购物篮匹配到核销。销售额 {current.revenue}。
              </p>
              <p>
                核销记录没有购物篮编号。仅当同一家庭当天有唯一一条符合券码商品范围的折扣明细，且只匹配一个活动时计入。未匹配部分可能包含多义记录。这里展示关联销量，因果增量需要对照数据。
              </p>
            </div>
          </Panel>
          <form className='studio' onSubmit={analyze}>
            <input name='question' required placeholder='哪场活动匹配核销的件数最多？主要来自哪些商品？' />
            <button disabled={busy} className='primary'>分析活动</button>
            <p role='status' style={{ whiteSpace: 'pre-wrap' }}>{analysis}</p>
          </form>
          <form className="actions" onSubmit={async event=>{
            event.preventDefault();
            const board=new FormData(event.currentTarget).get('board');
            try{await api('/campaigns/'+current.campaign+'/cards',{method:'POST',body:{board}});setAnalysis('已加入业务看板')}
            catch(err){setAnalysis(errorText(err))}
          }}>
            <input name="board" aria-label="看板名称" required defaultValue="我的看板"/>
            <button className="secondary">保存核销商品到看板</button>
          </form>
          <Panel title='活动受众与销量'>
            <Feedback error={audiences.error} loading={audiences.loading} />
            {audiences.data?.length ? (
              <div className='studio'>
                <p>
                  活动有效期 {audiences.data[0].starts_on.slice(0, 10)} 至 {audiences.data[0].ends_on.slice(0, 10)}。
                  组内家庭数以全年有交易的家庭为准，户均销量包含活动期间未购买可用券商品的家庭。两组差异是观察结果。
                </p>
                <div className='table-scroll'>
                  <table>
                    <thead>
                      <tr>
                        {['家庭分组', '家庭数', '购买家庭数', '购物篮数', '可用券商品件数', '户均件数'].map((title) => (
                          <th key={title} scope='col'>{title}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {audiences.data.map((item) => (
                        <tr key={String(item.received)}>
                          <th scope='row'>{item.received ? '收到活动' : '未收到活动'}</th>
                          <td>{item.households}</td>
                          <td>{item.purchasing_households}</td>
                          <td>{item.orders}</td>
                          <td>{item.units}</td>
                          <td>{item.units_per_household ?? '—'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            ) : audiences.data && <p className='empty'>尚未导入活动受众数据</p>}
          </Panel>
          <Panel title='核销关联商品排名'>
            <div className='table-scroll'>
              <table>
                <thead>
                  <tr>
                    {['SKU', '类别', '总件数', '匹配件数', '其余件数', '匹配购物篮'].map((title) => (
                      <th key={title}>{title}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {!detail.loading && detail.data?.map((item) => (
                    <tr key={item.sku}>
                      <td>{item.sku}</td>
                      <td>{item.product}</td>
                      <td>{item.units}</td>
                      <td>{item.matched}</td>
                      <td>{item.remaining ?? 0}</td>
                      <td>{item.orders}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Panel>
        </>
      )}
    </Page>
  );
}
