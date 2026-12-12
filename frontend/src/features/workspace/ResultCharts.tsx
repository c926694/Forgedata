import type { CSSProperties } from 'react';
import type { MetricComparison, MetricQueryResult } from '../../shared/api';
import { dimensionNames } from '../../shared/ui';

const number = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2 });
const signed = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2, signDisplay: 'exceptZero' });

function SignedTrack({ value, min, max, tone }: { value: number; min: number; max: number; tone: string }) {
  const scale = max - min || 1;
  const zero = (0 - min) / scale * 100;
  const start = (Math.min(value, 0) - min) / scale * 100;
  return <div className="chart-track" aria-hidden="true" style={{ '--chart-zero': zero + '%' } as CSSProperties}>
    <span className={`chart-bar chart-bar--${tone}`} style={{ left: start + '%', width: Math.abs(value) / scale * 100 + '%' }} />
  </div>;
}

export function ComparisonChart({ result }: { result: MetricComparison }) {
  const { current, baseline, metric, unit, difference, percentChange } = result;
  const min = Math.min(0, current.value, baseline.value);
  const max = Math.max(0, current.value, baseline.value);
  const samePeriod = current.from === baseline.from && current.to === baseline.to;
  const segments = [{ label: '本期', period: current, tone: 'primary' }, { label: '对照期', period: baseline, tone: 'reference' }];
  return <figure className="result-card result-chart" aria-label={metric.name + '对比图'}>
    <figcaption className="chart-header">
      <h3>{metric.name}对比</h3>
      <p className="chart-delta"><span>差额</span> <strong>{signed.format(difference)}{unit ? ' 个百分点' : ''}</strong>
        {percentChange !== null && <span>（{signed.format(percentChange)}%）</span>}</p>
    </figcaption>
    <div className="chart-body">
      {segments.map(({ label, period, tone }) => {
        const filters = period.filters.map(({ field, values }) => `${dimensionNames[field] ?? field} · ${values.join('、')}`).join(' / ');
        return <div className="chart-row" key={label}>
          <div className="chart-row-label">
            <strong>{samePeriod && filters ? filters : label}</strong>
            <span>{period.from} 至 {period.to}{!samePeriod && filters && ` · ${filters}`}</span>
          </div>
          <span className="chart-number">{number.format(period.value)}{unit}</span>
          <SignedTrack value={period.value} min={min} max={max} tone={tone} />
        </div>;
      })}
      {percentChange === null && <p className="chart-note">对照值为零，变化率无法计算。</p>}
    </div>
    {result.contributions.filter(({ items }) => items.length).map(({ dimension, partial, items }) => {
      const bound = Math.max(...items.map(({ difference: contribution }) => Math.abs(contribution)));
      return <section className="chart-body chart-contributions" key={dimension} aria-label={dimension + '变化贡献'}>
        <h4>{dimension}变化贡献</h4>
        {items.map(({ name, difference: contribution }) => <div className="chart-row" key={name}>
          <strong>{name}</strong><span className="chart-number">{signed.format(contribution)}</span>
          <SignedTrack value={contribution} min={-bound} max={bound} tone={contribution < 0 ? 'negative' : 'primary'} />
        </div>)}
        <p className="chart-note">{partial ? '查询结果已达返回上限，图中仅显示可核对的分组。' : '图中显示绝对差额最大的分组，最多五项。'}</p>
      </section>;
    })}
  </figure>;
}

export function TrendChart({ result }: { result: MetricQueryResult }) {
  const [field] = result.plan.dimensions;
  if (result.plan.dimensions.length !== 1 || (field !== 'day' && field !== 'month')) return null;
  const points = result.rows.flatMap((row) => {
    const label = row[field];
    const raw = row.metric_value;
    if (typeof label !== 'string' || raw === null || raw === undefined || raw === '') return [];
    const date = new Date(field === 'day' ? label + 'T00:00:00Z' : label + '-01T00:00:00Z');
    const value = Number(raw);
    if (!Number.isFinite(date.getTime()) || !Number.isFinite(value)) return [];
    const time = field === 'day' ? date.getTime() / 86400000 : date.getUTCFullYear() * 12 + date.getUTCMonth();
    return [{ label, time, value }];
  }).sort((a, b) => a.time - b.time);
  if (points.length < 2) return null;
  const first = points[0];
  const last = points[points.length - 1];
  const min = Math.min(...points.map(({ value }) => value));
  const max = Math.max(...points.map(({ value }) => value));
  const positioned = points.map(({ time, value }) => ({
    x: 6 + (time - first.time) / (last.time - first.time || 1) * 588,
    y: min === max ? 56 : 9 + (max - value) / (max - min) * 94,
  }));
  // 保留时间缺口，只有相邻统计点之间才连线。
  const line = positioned.map(({ x, y }, index) =>
    `${index > 0 && points[index].time - points[index - 1].time === 1 ? 'L' : 'M'}${x},${y}`).join(' ');
  return <figure className="result-card result-chart" aria-label={result.metric.name + '趋势图'}>
    <figcaption className="chart-header"><h3>{result.metric.name}{field === 'month' ? '月度' : '每日'}趋势</h3>
      <p className="chart-note">{points.length} 个统计点{result.truncated && ' · 查询结果已达返回上限'}</p></figcaption>
    <div className="trend-body">
      <span className="trend-scale chart-number">{number.format(max)}</span>
      <svg className="trend-plot" viewBox="0 0 600 112" preserveAspectRatio="none" aria-hidden="true">
        <path className="trend-grid" d="M6 9H594 M6 56H594 M6 103H594" />
        <path className="trend-line" d={line} />
        {positioned.map(({ x, y }, index) => <circle key={points[index].label} cx={x} cy={y} r="2.5">
          <title>{points[index].label} · {number.format(points[index].value)}</title>
        </circle>)}
      </svg>
      {min !== max && <span className="trend-scale trend-min chart-number">{number.format(min)}</span>}
      <div className="trend-period"><span>{first.label}</span><span>{last.label}</span></div>
    </div>
  </figure>;
}
