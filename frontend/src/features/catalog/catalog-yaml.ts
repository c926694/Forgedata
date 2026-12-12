import { isNode, LineCounter, parseDocument } from 'yaml';
import { z } from 'zod';

const description = z.string();
const aliases = z.array(z.string());
const column = z.object({
  name: z.string(), type: z.string(), role: z.string(), description, aliases, sync_values: z.boolean(), enabled: z.boolean(),
});
const dimension = z.object({ field: z.string(), name: z.string(), description, aliases, enabled: z.boolean() });
const metric = z.object({
  id: z.string(), name: z.string(), description, aliases, formula: z.string(), dimensions: z.array(z.string()),
  enabled: z.boolean().default(true), unit:z.string().optional(),
});
const shape = z.object({
  tables: z.tuple([z.object({ schema: z.string(), name: z.string(), description, columns: z.array(column),semantics:z.record(z.string(),z.unknown()).optional() })]),
  dimensions: z.array(dimension),
  metrics: z.array(metric),
});
export type Catalog = z.infer<typeof shape>;
export type CatalogMetric = z.infer<typeof metric>;
export type CatalogColumn = z.infer<typeof column>;
export type CatalogDraft = {
  yaml: string;
  revision: number;
  catalog: Catalog;
  published: { yaml: string; revision: number | null; batchId: string; catalog: Catalog } | null;
};

export function readCatalog(yaml: string) {
  const lineCounter = new LineCounter();
  const node = parseDocument(yaml, { lineCounter, uniqueKeys: true });
  if (node.errors.length) {
    const issue = node.errors[0];
    const { line, col } = lineCounter.linePos(issue.pos[0]);
    return { error: `第 ${line} 行第 ${col} 列 · $ · ${issue.message}` };
  }
  try {
    const parsed = shape.safeParse(node.toJS({ maxAliasCount: 0 }));
    if (!parsed.success) {
      const issue = parsed.error.issues[0];
      const path = issue.path.map((part) => typeof part === 'number' ? part : String(part));
      let length = path.length;
      let item = node.getIn(path, true);
      while ((!isNode(item) || !item.range) && length > 0) item = node.getIn(path.slice(0, --length), true);
      const { line, col } = lineCounter.linePos(isNode(item) ? item.range?.[0] ?? 0 : 0);
      return { error: `第 ${line} 行第 ${col} 列 · ${path.join('.') || '$'} · ${issue.message}` };
    }
    return { node, catalog: parsed.data };
  } catch {
    return { error: '无法解析 YAML，请检查文档中的引用和结构' };
  }
}
