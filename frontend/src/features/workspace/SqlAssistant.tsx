import { useEffect, useRef, useState } from 'react';
import { diffLines } from 'diff';
import { ArrowUp, Bot, MessageSquarePlus, SquareCode } from 'lucide-react';
import type { Api, Run } from '../../shared/api';
import { errorText } from '../../shared/ui';
import { ExecutionFlow } from './ExecutionFlow';

type Props = {
  api: Api; datasetId: string; sql: string; day?: string; busy: boolean;
  onApply: (sql: string) => void;
};
type Turn = { question: string; message: string; sql?: string; base: string; events?: Run['events'] };

export function SqlAssistant({ api, datasetId, sql, day, busy, onApply }: Props) {
  const [turns, setTurns] = useState<Turn[]>([]);
  const [input, setInput] = useState('');
  const [pending, setPending] = useState('');
  const [error, setError] = useState('');
  const log = useRef<HTMLDivElement>(null);
  const latest = turns.at(-1);
  useEffect(() => {
    const node = log.current;
    if (node) node.scrollTop = node.scrollHeight;
  }, [turns, pending, error]);

  async function send(question: string, mode: 'write' | 'review' | 'explain' = 'write') {
    setPending(question);
    setError('');
    try {
      const history = turns.slice(-6).map(({ question, message, sql }) => ({ question, message, sql }));
      const reply = await api<{ message: string; sql?: string; runId: string }>('/sql/suggest', {
        method: 'POST', body: {
          datasetId, columns: [], question, initialSql: mode === 'review' ? sql : undefined,
          editor: { sql, day, history, explain: mode === 'explain' },
        },
      });
      const run = await api<Run>('/runs/' + reply.runId);
      setTurns([...turns, { question, message: reply.message, sql: reply.sql, base: sql, events: run.events }]);
      setInput('');
    } catch (reason) {
      setError(errorText(reason));
    } finally {
      setPending('');
    }
  }

  return <aside className="sql-assistant" aria-label="AI 编程助手">
    <header className="panel-heading">
      <h2><Bot size={18}/>AI 编程助手</h2>
      <button className="icon" title="新对话" aria-label="新对话" disabled={!!pending}
        onClick={() => { setTurns([]); setInput(''); setError(''); }}><MessageSquarePlus size={17}/></button>
    </header>
    <div className="assistant-context"><SquareCode size={15}/>
      {day ? '任务 SQL · ' + day : '当前 SQL'} · {sql.length} 字符
    </div>
    <div className="assistant-log" role="log" ref={log}>
      {!turns.length && !pending && <div className="assistant-welcome">
        <h3>需要查询什么数据？</h3>
        <p>我可以结合当前 SQL 和数据表回答问题。修改建议会先显示在这里。</p>
        <button className="secondary" disabled={!sql.trim()} onClick={() => void send('请只解释当前 SQL 的统计范围、分组和筛选条件。', 'explain')}>解释当前 SQL</button>
      </div>}
      {turns.map((turn, index) => <article key={index}>
        <p className="assistant-question">{turn.question}</p>
        <p>{turn.message}</p>
        {turn.sql && <pre aria-label="建议 SQL">{turn.sql}</pre>}
        {turn === latest && <>
          {turn.sql && turn.sql !== turn.base && <details>
            <summary>查看修改差异</summary>
            <pre>{diffLines(turn.base, turn.sql).map((part, i) => part.added
              ? <ins key={i}>{part.value}</ins> : part.removed ? <del key={i}>{part.value}</del> : part.value)}</pre>
          </details>}
          {turn.events && <details><summary>{turn.sql ? '查看 SQL 审核过程' : '查看处理过程'}</summary>
            <ExecutionFlow events={turn.events}/></details>}
          {turn.sql && (sql === turn.sql ? <p className="muted">与编辑器内容一致</p>
            : sql !== turn.base ? <p role="status">编辑器内容已变化，请基于当前 SQL 重新提问。</p>
            : <button className="primary" disabled={busy || !!pending} onClick={() => onApply(turn.sql!)}>应用修改</button>)}
        </>}
      </article>)}
      {pending && <><p className="assistant-question">{pending}</p><p role="status">正在分析 SQL…</p></>}
      {error && <p role="alert">{error}</p>}
    </div>
    <form className="assistant-compose" onSubmit={event => {
      event.preventDefault();
      if (input.trim() && !pending) void send(input.trim());
    }}>
      <textarea aria-label="向 AI 编程助手提问" placeholder={turns.length ? '继续追问或描述修改…' : '描述要查询的业务数据'}
        rows={3} maxLength={1000} value={input} disabled={!!pending} onChange={event => setInput(event.target.value)}
        onKeyDown={event => {
          if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault();
            event.currentTarget.form!.requestSubmit();
          }
        }}/>
      <div className="actions">
        <button type="button" className="secondary small" disabled={!sql.trim() || !!pending}
          onClick={() => void send(input.trim() || '审核并修正当前 SQL，保留原有查询目的。', 'review')}>AI 审核与修正</button>
        <button className="primary small" disabled={!input.trim() || !!pending}>{turns.length ? '发送' : 'AI 编写'}<ArrowUp size={14}/></button>
      </div>
    </form>
  </aside>;
}
