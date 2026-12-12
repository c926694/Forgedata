import init from 'sql.js';
import wasm from 'sql.js/dist/sql-wasm.wasm?url';
const engine = init({ locateFile: () => wasm });
self.onmessage = async ({ data }) => {
  try {
    const SQL = await engine;
    const database = new SQL.Database();
    const columns: string[] = data.columns;
    const identifiers = columns.map((name) => '"' + name.replaceAll('"', '""') + '"');
    database.run('CREATE TABLE results (' + identifiers.join(',') + ')');
    const insert = database.prepare('INSERT INTO results VALUES (' + columns.map(() => '?').join(',') + ')');
    for (const row of data.rows) insert.run(columns.map((name) => row[name]));
    insert.free();
    database.run('PRAGMA query_only=ON');
    const result = database.exec(data.sql).at(-1);
    if (!result) throw new Error('没有返回结果，请使用 SELECT 查询 results 表');
    self.postMessage(result);
    database.close();
  } catch (error) {
    self.postMessage({ error: error instanceof Error ? error.message : '执行失败' });
  }
};
