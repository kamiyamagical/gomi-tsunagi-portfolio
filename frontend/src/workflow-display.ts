export const reasonLabels: Record<string, string> = {
  not_present: '対象のごみがない',
  sorting: '分別不備',
  hazard: '危険物の疑い',
  inaccessible: '接近不可',
  other: 'その他',
  weather: '天候',
  route: '経路上の問題',
  suspension: '確定した休止',
};

export const methods = [
  ['phone', '電話'],
  ['in_person', '対面'],
  ['paper', '紙'],
];

export const statusText = {
  pending: '窓口で確認中',
  applied: '休止確定',
  rejected: '休止を適用せず',
};

export { format, localNow, stamp, today } from './date-time';
