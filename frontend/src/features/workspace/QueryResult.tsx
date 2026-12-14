import { ArrowDownToLine } from 'lucide-react';
import { useState } from 'react';
import type { Result } from '../../shared/api';
import { ComparisonChart, TrendChart } from './ResultCharts';
import { dateTime, dimensionNames } from '../../shared/ui';

function exportTable(result: Extract<Result, { kind: 'query' | 'combined_query' }>) {
  const quote = (value: unknown) => {
    const text = String(value ?? '');
    const safe = /^[=+\-@\t\r]/.test(text) && !/^-?\d+(\.\d+)?$/.test(text) ? "'" + text : text;
    return '"' + safe.replaceAll('"', '""') + '"';
  };
  const csv = [result.columns.map((column) => quote(column.label)).join(','),
    ...result.rows.map((row) => result.columns.map((column) => quote(row[column.key])).join(','))].join('\r\n');
  const url = URL.createObjectURL(new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = 'forgedata-result.csv';
  link.click();
  URL.revokeObjectURL(url);
}

export function ResultView({ result, confirm, inspect, tableOnly }: {
  tableOnly?: boolean;
  result: Result;
  confirm?: (proposal: Extract<Result, { kind: 'preference_proposal' }>) => Promise<void>;
  inspect?: (runId: string) => void;
}) {
  const [confirmation, setConfirmation] = useState<'saving' | 'saved' | 'failed'>();
  if (result.kind === 'answer_sections') return <>
    {result.sections.filter((item) => item.kind === 'metric_comparison').map((item, index) =>
      <ComparisonChart key={index} result={item} />)}
    {result.sections.filter((item) => item.kind !== 'metric_comparison').map((item, index) =>
      <ResultView key={index} result={item} confirm={confirm} inspect={inspect} />)}
  </>;
  if (result.kind === 'metric_comparison') return <ComparisonChart result={result} />;
  if (result.kind === 'historical_results') return <section className="answer" aria-label={result.recalculated ? '重新计算的结果' : '历史查询结果'}>
    {result.items.map(({ result: item, source, requested }) => <div key={`${source.runId}:${source.index}`}>
      <div className="result-foot">
        <span>{result.recalculated ? '沿用历史条件重新计算' : '引用历史结果'}</span>
        <span>原运行时间 {dateTime(source.at)}</span>
        {item.kind==='query' && item.batch.id && <span>数据批次 {item.batch.id.slice(0, 8)}</span>}
        {item.kind==='query' && requested && (requested.from !== item.plan.from || requested.to !== item.plan.to) &&
          <span>请求范围 {requested.from} 至 {requested.to}</span>}
        {inspect && <button type="button" className="text-button" onClick={() => inspect(source.runId)}>查看原运行</button>}
      </div>
      <ResultView result={item} />
    </div>)}
  </section>;
  if (result.kind === 'preference_proposal') return <section className="result-card">
    <h3>确认默认条件</h3><p>{dimensionNames[result.name]} · {result.value}</p>
    <button type="button" className="secondary" disabled={!confirm || confirmation === 'saving' || confirmation === 'saved'}
      onClick={async () => {
        setConfirmation('saving');
        try { await confirm?.(result); setConfirmation('saved'); }
        catch { setConfirmation('failed'); }
      }}>{confirmation === 'saved' ? '已保存' : confirmation === 'saving' ? '正在保存' : '确认保存'}</button>
    {confirmation === 'failed' && <p role="alert">保存失败，请重试。</p>}
  </section>;
  if (result.kind === 'query_tables') return <>{result.tables.map((item, index) =>
    <ResultView key={index} result={item} />)}</>;
  if (result.kind === 'combined_query') return <section className="result-card" aria-label="指标查询结果">
    <header className="result-heading">
      <div><h3>指标查询结果</h3>{result.plan?.from && <p className="muted mono">{result.plan.from} – {result.plan.to}</p>}</div>
      <button className="icon" type="button" onClick={() => exportTable(result)} aria-label="下载可见结果 CSV"><ArrowDownToLine size={16} /></button>
    </header>
    {Boolean(result.plan?.filters.length) && <div className="chips">{result.plan?.filters.map((filter) =>
      <span className="chip" key={filter.field}>{dimensionNames[filter.field]} · {filter.values.join('、')}</span>)}</div>}
    <div className="table-scroll"><table><thead><tr>{result.columns.map((column) =>
      <th key={column.key} scope="col">{column.label}</th>)}</tr></thead>
      <tbody>{result.rows.map((row, index) => <tr key={index}>{result.columns.map((column) =>
        <td key={column.key}>{row[column.key] ?? '—'}</td>)}</tr>)}</tbody>
    </table>{!result.rows.length && <p className="table-empty">当前范围没有符合条件的数据</p>}</div>
    {result.truncated && <footer className="result-foot">部分指标已达到返回上限</footer>}
    <details><summary>统计口径</summary>{result.metrics.map((metric, index) =>
      <p key={`${metric.id}-${index}`}>{metric.name} · {metric.description}</p>)}</details>
  </section>;
  if (result.kind === 'query_group') return <>{result.results.map((item, index) =>
    <ResultView key={`${item.metric.id}-${index}`} result={item} />)}</>;
  if (result.kind === 'metric') return <div className="result-card"><h3>{result.metric.name}</h3>
    <p className="muted">指标版本 {result.metric.version}</p><p>{result.metric.description}</p></div>;
  if (result.kind === 'metric_list') return <section className="result-card" aria-label="可查询指标">
    <header className="result-heading"><h3>可查询指标</h3></header>
    <div className="table-scroll"><table><thead><tr><th scope="col">指标</th><th scope="col">统计口径</th></tr></thead>
      <tbody>{result.metrics.map((metric) => <tr key={metric.id}><td>{metric.name}</td><td>{metric.description}</td></tr>)}</tbody>
    </table></div>
  </section>;
  if (result.kind === 'dimension_list') return <section className="result-card" aria-label={result.label + '列表'}>
    <header className="result-heading"><h3>{result.label}列表</h3></header>
    <div className="chips">{(result.from || result.to) && <span className="chip">{result.from ?? '最早日期'} 至 {result.to ?? '最新日期'}</span>}
      {result.filters.map((filter) => <span className="chip" key={filter.field}>{dimensionNames[filter.field]} · {filter.values.join('、')}</span>)}
    </div>
    <div className="table-scroll"><table><thead><tr><th scope="col">{result.label}</th></tr></thead>
      <tbody>{result.values.map((value) => <tr key={value}><td>{value}</td></tr>)}</tbody>
    </table>{!result.values.length && <p className="table-empty">当前范围没有符合条件的取值</p>}</div>
    <footer className="result-foot"><span>第 {result.page} 页 · {result.values.length} 项</span>
      {result.hasMore && <span>可继续查询「{result.label}列表第 {result.page + 1} 页」</span>}
    </footer>
  </section>;
  return <>{!tableOnly && <TrendChart result={result} />}<section className="result-card" aria-label="查询结果">
    <header className="result-heading">
      <div><h3>{result.metric.name}</h3><p className="muted mono">{result.plan.from} – {result.plan.to}</p></div>
      <button className="icon" type="button" onClick={() => exportTable(result)} title="下载可见结果 CSV" aria-label="下载可见结果 CSV"><ArrowDownToLine size={16} /></button>
    </header>
    {result.plan.filters.length > 0 && <div className="chips">{result.plan.filters.map((filter) =>
      <span className="chip" key={filter.field}>{dimensionNames[filter.field]} · {filter.values.join('、')}</span>)}</div>}
    <div className="table-scroll">
      <table><thead><tr>{result.columns.map((column) => <th key={column.key} scope="col">{column.label}</th>)}</tr></thead>
        <tbody>{result.rows.map((row, index) => <tr key={index}>{result.columns.map((column) =>
          <td key={column.key} className={column.key.endsWith('value') ? 'mono' : ''}>{row[column.key] ?? '—'}</td>)}</tr>)}</tbody>
      </table>
      {result.rows.length === 0 && <p className="table-empty">当前范围没有符合条件的数据</p>}
    </div>
    <footer className="result-foot"><span>{result.rows.length} 行{result.truncated && ' · 已达到返回上限'}</span>
      <span>数据日期 {result.batch.dataAt?.slice(0, 10) ?? '—'}</span>
      {result.batch.publishedAt && <span>发布于 {dateTime(result.batch.publishedAt)}</span>}
    </footer>
    <details><summary>统计口径</summary><p>{result.metric.description}</p><span className="muted">{result.dataset.name} · 指标版本 {result.metric.version}</span></details>
  </section></>;
}
