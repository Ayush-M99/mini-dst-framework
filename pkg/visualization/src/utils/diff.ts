export type DiffType = 'added' | 'removed' | 'changed' | 'unchanged';

export interface DiffNode {
  path: string;
  key: string;
  type: DiffType;
  oldValue?: any;
  newValue?: any;
  children?: DiffNode[];
}

export function diffObjects(oldObj: any, newObj: any, path = ''): DiffNode[] {
  const result: DiffNode[] = [];
  const allKeys = new Set([...Object.keys(oldObj || {}), ...Object.keys(newObj || {})]);

  for (const key of allKeys) {
    const newPath = path ? `${path}.${key}` : key;
    const oldVal = oldObj?.[key];
    const newVal = newObj?.[key];

    if (oldVal === undefined) {
      result.push({ path: newPath, key, type: 'added', newValue: newVal });
    } else if (newVal === undefined) {
      result.push({ path: newPath, key, type: 'removed', oldValue: oldVal });
    } else if (JSON.stringify(oldVal) === JSON.stringify(newVal)) {
      result.push({ path: newPath, key, type: 'unchanged', oldValue: oldVal, newValue: newVal });
    } else if (isObject(oldVal) && isObject(newVal)) {
      const children = diffObjects(oldVal, newVal, newPath);
      result.push({ path: newPath, key, type: 'changed', oldValue: oldVal, newValue: newVal, children });
    } else {
      result.push({ path: newPath, key, type: 'changed', oldValue: oldVal, newValue: newVal });
    }
  }

  return result;
}

function isObject(val: any): boolean {
  return val !== null && typeof val === 'object' && !Array.isArray(val);
}

export function formatValue(val: any): string {
  if (val === undefined) return 'undefined';
  if (val === null) return 'null';
  if (typeof val === 'string') return `"${val}"`;
  if (typeof val === 'bigint') return `${val}n`;
  return JSON.stringify(val, (_, v) => typeof v === 'bigint' ? `${v}n` : v, 2);
}