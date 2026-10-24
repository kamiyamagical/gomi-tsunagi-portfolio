import { type PublicVisit } from './api';
export const dayNames = ['', '月', '火', '水', '木', '金', '土', '日'];

export const days = (v: number[]) => v.map((d) => dayNames[d]).join('・');

export const resultNames = {
  collected: '収集済み',
  no_waste: 'ごみなし',
  unable_to_collect: '収集できず',
  not_visited: '未訪問',
};

export const roleNames = {
  desk: '窓口',
  field: '収集担当者',
  supporter: '家族・関係者',
};

export const wasteName = (v: PublicVisit) =>
  v.category_label ||
  (
    { burnable: '燃やすごみ', non_burnable: '燃やさないごみ' } as Record<
      string,
      string
    >
  )[v.waste_type] ||
  v.waste_type;

export { time, today, visitDate } from './date-time';
