import { AlertCircle, LoaderCircle } from 'lucide-react';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import type { Api } from './api';

export const statuses: Record<string, string> = {
  queued: '待执行', running: '执行中', succeeded: '已完成', published: '已发布', failed: '失败', cancelled: '已取消', clarification: '待澄清',
};
export const stages: Record<string, string> = {
  accepted: '接收问题', intent: '识别意图', retrieval: '召回元数据', retrieved: '整理检索结果', planning: '生成查询计划',
  skills_selected: '选择 Skill', skill_loaded: '加载 Skill', tool: '调用问数工具', model_usage: '模型用量', memory: '应用会话默认条件', cache: '查询缓存', postgres: '查询数据库', query: '执行指标查询', clarification: '等待补充条件',
};
export const dimensionNames: Record<string, string> = {
  store: '门店', country: '国家或地区', sku: '商品编码', product: '商品', channel: '渠道', day: '日期', month: '月份',
};
export const dateTime = (value?: string | null) => value ? new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' }).format(new Date(value)) : '—';
export const errorText = (error: unknown) => error instanceof Error ? error.message : '请求失败';

export function useData<T>(api: Api, path: string | null, interval?: number) {
  const [data, setData] = useState<T>();
  const [error, setError] = useState<string>();
  const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => {
    if (!path) return;
    try {
      setData(await api<T>(path));
      setError(undefined);
    } catch (error) {
      setError(errorText(error));
    } finally {
      setLoading(false);
    }
  }, [api, path]);

  useEffect(() => {
    if (!path) return;
    let live = true;
    setLoading(true);
    setData(undefined);
    setError(undefined);
    const load = async () => {
      try {
        const response = await api<T>(path);
        if (live) { setData(response); setError(undefined); }
      } catch (error) {
        if (live) setError(errorText(error));
      } finally {
        if (live) setLoading(false);
      }
    };
    void load();
    const timer = interval ? window.setInterval(() => { void load(); }, interval) : undefined;
    return () => { live = false; window.clearInterval(timer); };
  }, [api, path, interval]);
  return { data, error, loading, refresh };
}

export function Feedback({ error, loading }: { error?: string; loading?: boolean }) {
  if (error) return <p className="error" role="alert"><AlertCircle size={16} />{error}</p>;
  return loading ? <p className="muted loading" role="status"><LoaderCircle size={16} />正在加载</p> : null;
}

export function Status({ value }: { value: string }) {
  return <span className={`status status-${value}`}><i />{statuses[value] ?? value}</span>;
}

export function Panel({ title, children, action }: { title: string; children: ReactNode; action?: ReactNode }) {
  return <section className="panel"><div className="panel-heading"><h2>{title}</h2>{action}</div>{children}</section>;
}
