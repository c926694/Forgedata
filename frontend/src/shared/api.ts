import { createParser } from 'eventsource-parser';

export type Role = 'admin' | 'analyst' | 'service';
export type Profile = {
  account: { id: string; username: string; display_name: string };
  memberships: { tenant_id: string; name: string; role: Role }[];
};
export type Dataset = { id: string; name: string; source_uri: string; active_batch: string | null; last_published_at: string | null };
export type Metric = { id: string; name: string; description: string; version: number; formula: string; aliases: string[]; dimensions: string[]; enabled?: boolean };
export type DimensionDraft = { field: string; name: string; description: string; aliases: string[]; enabled: boolean };
export type Conversation = { id: string; title: string; active_run: string | null; updated_at: string };
export type Event = { stage: string; at: string; detail: Record<string, unknown> };
type Cell = string | number | null;
export type MetricQueryResult = { kind: 'query'; metric: Pick<Metric, 'id' | 'name' | 'description' | 'version'>; dataset: { id: string; name: string };
    batch: { id: string; dataAt: string | null; publishedAt: string | null };
    plan: { from: string; to: string; dimensions: string[]; filters: { field: string; values: string[] }[] };
    columns: { key: string; label: string }[]; rows: Record<string, Cell>[]; truncated: boolean };
type CombinedQueryResult = { kind: 'combined_query'; metrics: MetricQueryResult['metric'][]; plan?: MetricQueryResult['plan'];
  columns: MetricQueryResult['columns']; rows: MetricQueryResult['rows']; truncated: boolean };
export type MetricComparison = {
  kind: 'metric_comparison';
  metric: { id: string; name: string };
  unit: '%' | null;
  current: ComparisonPeriod;
  baseline: ComparisonPeriod;
  difference: number;
  percentChange: number | null;
  contributions: { dimension: string; partial: boolean; items: { name: string; difference: number }[] }[];
};
type ComparisonPeriod = Pick<MetricQueryResult['plan'], 'from' | 'to' | 'filters'> & { value: number };
type ResultSection =
  | MetricComparison
  | MetricQueryResult
  | CombinedQueryResult
  | { kind: 'query_tables'; tables: (MetricQueryResult | CombinedQueryResult)[] }
  | { kind: 'historical_results'; recalculated?: boolean; items: {
    result: MetricQueryResult | CombinedQueryResult; requested?: { from: string; to: string }; source: { runId: string; index: number; at: string };
  }[] }
  | { kind: 'preference_proposal'; datasetId: string; name: string; value: string }
  | { kind: 'query_group'; results: MetricQueryResult[] }
  | { kind: 'metric'; metric: Metric }
  | { kind: 'metric_list'; metrics: Metric[] }
  | { kind: 'dimension_list'; label: string; field: string; values: string[]; page: number; hasMore: boolean;
    from?: string; to?: string; filters: { field: string; values: string[] }[] };
export type Result = ResultSection | { kind: 'answer_sections'; sections: ResultSection[] };
export type Run = {
  dataset_id?: string;
  id: string; question: string; status: string; intent: string | null; created_at: string; finished_at: string | null;
  result: { message: string; payload?: Result } | null; error: string | null; events?: Event[];
};
export type Batch = { id: string; status: string; row_count: number | null; data_at: string | null; created_at: string; error: string | null; source_name?: string };
export type Preference = { dataset_id: string; name: string; value: string };
export type Member = { id: string; username: string; display_name: string; role: Role; grants: Record<string, string[]> };
export type Evaluation = {
  id: string; name: string; status: string; created_at: string; error: string | null;
  report: { model: string; batchId: string; profiles: {
    name: string; passed: number; total: number; p95Ms: number; tokens?: number; rejected?: number; repaired?: number; databaseQueries: number; cacheHits: number;
    checks: Record<string, { passed: number; total: number }>;
    turns: { name: string; runId: string; elapsedMs: number; checks: Record<string, boolean> }[];
  }[] } | null;
};
export type Audit = {
  id: string; metric_id: string; metric_version: number; decision: string; row_count: number | null;
  elapsed_ms: number; run_id: string; created_at: string; stores: string[] | null; statement: string | null;
};

export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message); }
}

async function checked(response: Response) {
  if (response.ok) return response;
  let message = `请求失败（${response.status}）`;
  if (response.headers.get('content-type')?.includes('application/json')) {
    const body = await response.json();
    if (body.message) message = Array.isArray(body.message) ? body.message.join('、') : body.message;
  }
  throw new ApiError(response.status, message);
}

export function client(tenant?: string) {
  return async function api<T>(path: string, options: { method?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
    const file = options.body instanceof File;
    const response = await checked(await fetch('/api' + path, {
      method: options.method ?? 'GET', signal: options.signal,
      headers: {
        ...(tenant ? { 'X-Tenant-ID': tenant } : {}),
        ...(options.body !== undefined ? { 'Content-Type': file ? 'text/csv' : 'application/json' } : {}),
      },
      body: file ? options.body as File : options.body === undefined ? undefined : JSON.stringify(options.body),
    }));
    return response.status === 204 ? undefined as T : response.json();
  };
}
export type Api = ReturnType<typeof client>;

export async function streamQuestion(
  tenant: string, request: { question: string; conversationId: string; datasetId?: string; source?: string; domain?: string },
  onEvent: (event: Event) => void,
) {
  const response = await checked(await fetch('/api/query', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Tenant-ID': tenant, Accept: 'text/event-stream' },
    body: JSON.stringify(request),
  }));
  if (!response.body) throw new Error('问数流未建立');
  let finished = false;
  const parser = createParser({ onEvent(message) {
    const payload = JSON.parse(message.data);
    if (message.event === 'stage') onEvent(payload as Event);
    if (message.event === 'failed') throw new Error(payload.message);
    if (message.event === 'result') finished = true;
  } });
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  try {
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      parser.feed(chunk.value);
    }
    if (!finished) throw new Error('连接中断，可在会话中查看运行状态');
  } finally {
    await reader.cancel();
    reader.releaseLock();
  }
}
