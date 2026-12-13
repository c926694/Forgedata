import { useEffect, useState } from 'react';
import { Page } from '../../shared/ManagementPage';
import { errorText, Feedback, Panel, useData } from '../../shared/ui';
import type { Api, MetricQueryResult, Result } from '../../shared/api';
import { Bars } from './AnswerTools';
import { ResultView } from './QueryResult';
import { TrendChart } from './ResultCharts';

type Card = {
  id: string;
  title: string;
  board: string;
  owned: boolean;
  shared: boolean;
  version: number;
  chart: string;
  position: string;
};
export function Dashboards({ api }: { api: Api }) {
  const cards = useData<Card[]>(api, '/cards');
  const [selected, setSelected] = useState('');
  const [filters, setFilters] = useState({});
  const [layoutError,setLayoutError] = useState('');
  const boards = [...new Set(cards.data?.map((card) => card.board))];
  const active = boards.includes(selected) ? selected : boards[0];
  const owned = cards.data?.filter(card=>card.board===active && card.owned) ?? [];
  async function updateBoard(action:string) {
    if (action==='delete' && !window.confirm(`删除「${active}」中你创建的 ${owned.length} 张卡片？`)) return;
    setLayoutError('');
    try {
      await api('/boards/update',{method:'POST',body:{board:active,action}});
      await cards.refresh();
    } catch (error) {setLayoutError(errorText(error));}
  }
  async function move(id:string,target:Card) {
    const item = cards.data?.find(card=>card.id===id);
    if (!item || target.id===id) return;
    try {
      await api('/cards/reorder',{method:'POST',body:{id,target:target.id}});
      await cards.refresh();
    } catch(error) {setLayoutError(errorText(error));}
  }
  return (
    <Page title='业务看板' description='在问数回答中选择加入看板。刷新时按当前权限和最新发布口径重新查询。'>
      <Feedback loading={cards.loading} error={cards.error || layoutError} />
      <form
        className='actions'
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          setFilters({
            from: form.get('from') || undefined,
            to: form.get('to') || undefined,
            filter: form.get('value') ? { field: form.get('field'), values: [form.get('value')] } : undefined,
          });
        }}
      >
        <select aria-label='选择看板' value={active ?? ''} onChange={(event) => {
          setSelected(event.target.value);
          event.target.form?.reset();
          setFilters({});
        }}>
          {boards.map((board) => <option key={board}>{board}</option>)}
        </select>
        <input type='date' name='from' aria-label='开始日期' />
        <input type='date' name='to' aria-label='结束日期' />
        <select name='field' aria-label='筛选字段'>
          <option value='country'>国家</option>
          <option value='store'>门店</option>
          <option value='channel'>渠道</option>
          <option value='product'>商品</option>
          <option value='sku'>商品编号</option>
        </select>
        <input name='value' placeholder='筛选值' />
        <button className='primary'>刷新看板</button>
      </form>
      {owned.length>0 && <div className='actions'>
        {owned.every(item=>item.shared) ? <button className='secondary' onClick={()=>void updateBoard('private')}>取消共享</button>
          : <button className='secondary' onClick={()=>void updateBoard('share')}>共享我的卡片</button>}
        <button className='secondary' onClick={()=>void updateBoard('delete')}>删除我的卡片</button>
      </div>}
      {!boards.length && <p className='empty'>暂无可查看的看板</p>}
      <div className='board-grid'>
        {cards.data?.filter((card) => card.board === active).map((card) => (
          <div key={card.id} draggable={card.owned} onDragStart={event=>event.dataTransfer.setData('text/plain',card.id)}
            onDragOver={event=>event.preventDefault()} onDrop={event=>{event.preventDefault();void move(event.dataTransfer.getData('text/plain'),card);}}>
          <Tile
            key={card.id + card.position + card.chart + card.shared}
            card={card}
            api={api}
            filters={filters}
            reload={cards.refresh}
          /></div>
        ))}
      </div>
    </Page>
  );
}
function Tile(
  { api, card, filters, reload }: { api: Api; card: Card; filters: object; reload: () => Promise<void> },
) {
  type TileResult = MetricQueryResult | Extract<Result,{kind:'combined_query'|'query_tables'}>;
  const [result, setResult] = useState<TileResult>();
  const [error, setError] = useState('');
  const path = '/cards/' + card.id;
  useEffect(() => {
    const controller = new AbortController();
    setResult(undefined);
    setError('');
    api<TileResult>(path + '/query', { method: 'POST', body: filters, signal: controller.signal }).then(
      setResult,
    ).catch((error) => {
      if (!controller.signal.aborted) setError(errorText(error));
    });
    return () => controller.abort();
  }, [api, path, filters]);
  async function edit(method: string, patch: Partial<Card> = {}) {
    try {
      await api(path, {
        method,
        body: method === 'PUT'
          ? { ...card, ...patch, position: Number(patch.position ?? card.position) }
          : undefined,
      });
      await reload();
    } catch (error) {
      setError(errorText(error));
    }
  }
  return (
    <Panel
      title={card.title}
      action={card.owned && (
        <details>
          <summary>编辑布局</summary>
          <form
            className='studio'
            onSubmit={(event) => {
              event.preventDefault();
              const form = new FormData(event.currentTarget);
              void edit('PUT', { ...Object.fromEntries(form), shared: form.has('shared') });
            }}
          >
            <input name='title' defaultValue={card.title} />
            <input name='board' defaultValue={card.board} />
            <label>
              排序<input name='position' type='number' defaultValue={card.position} />
            </label>
            <select name='chart' defaultValue={card.chart}>
              <option value='table'>表格</option>
              <option value='bars'>条形图</option>
              <option value='trend'>趋势图</option>
            </select>
            <label>
              <input name='shared' type='checkbox' defaultChecked={card.shared} />工作区共享
            </label>
            <button className='secondary'>保存布局</button>
            <button
              type='button'
              className='secondary'
              onClick={() => void edit('DELETE')}
            >
              移除卡片
            </button>
          </form>
        </details>
      )}
    >
      <Feedback loading={!result} error={error} />
      {result?.kind==='combined_query' && (card.chart==='bars' ? <Bars table={result}/> : <ResultView result={result}/>)}
      {result?.kind==='query_tables' && <ResultView result={result}/>}
      {result?.kind==='query' && (
        <>
          <p>
            {result.metric.name} · v{result.metric.version}{' '}
            {result.metric.version !== card.version && '口径已更新'} · {result.plan.from} 至 {result.plan.to}
          </p>
          {card.chart === 'bars'
            ? <Bars table={result} />
            : card.chart === 'trend' && result.plan.dimensions.length === 1 &&
                ['month', 'day'].includes(result.plan.dimensions[0]) && result.rows.length > 1
            ? <TrendChart result={result} />
            : <ResultView result={{ ...result, kind: 'query' }} tableOnly />}
        </>
      )}
    </Panel>
  );
}
