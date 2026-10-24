import { dayNames } from './display';
import { Recurrence } from './management-types';
export function recurrenceLabel(r?: Recurrence | null, days: number[] = []) {
  const names = dayNames;
  if (!r || r.kind === 'weekly')
    return `毎週 ${(r?.weekdays || days).map((d) => names[d]).join('・')}`;
  if (r.kind === 'monthly')
    return `毎月 第${r.ordinals?.join('・')}${r.weekdays?.map((d) => names[d]).join('')}曜日`;
  if (r.kind === 'biweekly') return `${r.anchor}を基準に隔週`;
  return `指定日：${r.dates?.join('、')}`;
}

export { dateNow, futureYear, tomorrow } from './date-time';
