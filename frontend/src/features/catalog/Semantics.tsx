import { useState } from 'react';
const sections = [
  { key: 'terms', title: '术语', fields: { name: '名称', definition: '定义' } },
  { key: 'enums', title: '枚举', fields: { field: '字段', code: '原始值', label: '业务名称' } },
  { key: 'examples', title: '示例问答', fields: { question: '问题', answer: '参考答案' } },
];
type Row = Record<string, string>;
export function Semantics(
  { initial, save }: { initial?: Record<string, unknown>; save: (value: Record<string, unknown>) => void },
) {
  const [groups, setGroups] = useState<Record<string, Row[]>>(() =>
    Object.fromEntries(
      sections.map((section) => [section.key, Array.isArray(initial?.[section.key]) ? initial[section.key] : []]),
    ) as Record<string, Row[]>
  );
  return (
    <form
      className='studio'
      onSubmit={(event) => {
        event.preventDefault();
        save({ ...groups, ...Object.fromEntries(new FormData(event.currentTarget)) });
      }}
    >
      <label>
        业务域<input name='domain' required defaultValue={String(initial?.domain ?? '')} />
      </label>
      <label>
        业务过程<input name='process' required defaultValue={String(initial?.process ?? '')} />
      </label>
      {sections.map(({ key, title, fields }) => {
        const rows = groups[key];
        function update(next: Row[]) {
          setGroups({ ...groups, [key]: next });
        }
        return (
          <div key={key}>
            {rows.map((row, index) => (
              <div key={index} className='actions'>
                {Object.entries(fields).map(([field, label]) => {
                  function change(value: string) {
                    update(rows.map((item, position) => position === index ? { ...item, [field]: value } : item));
                  }
                  return field === 'field'
                    ? (
                      <select
                        key={field}
                        required
                        value={row[field] ?? ''}
                        onChange={(event) => change(event.target.value)}
                      >
                        <option value=''>选择字段</option>
                        {['store', 'country', 'channel', 'product', 'sku'].map((name) => (
                          <option key={name}>{name}</option>
                        ))}
                      </select>
                    )
                    : (
                      <input
                        key={field}
                        required
                        placeholder={label}
                        aria-label={label}
                        value={row[field] ?? ''}
                        onChange={(event) => change(event.target.value)}
                      />
                    );
                })}
                <button
                  type='button'
                  className='secondary'
                  onClick={() => update(rows.filter((item) => item !== row))}
                >
                  移除
                </button>
              </div>
            ))}
            <button type='button' className='secondary' onClick={() => update([...rows, {}])}>添加{title}</button>
          </div>
        );
      })}
      <button className='primary'>应用到目录编辑器</button>
    </form>
  );
}
