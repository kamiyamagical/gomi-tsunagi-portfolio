export const time = (v: string) =>
  new Intl.DateTimeFormat('ja-JP', {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: 'Asia/Tokyo',
  }).format(new Date(v));

export const today = () =>
  new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo' }).format(
    new Date(),
  );

export const visitDate = (value: string) =>
  new Intl.DateTimeFormat('ja-JP', {
    year: 'numeric',
    month: 'long',
    day: 'numeric',
    weekday: 'short',
    timeZone: 'Asia/Tokyo',
  }).format(new Date(`${value}T00:00:00+09:00`));

export const localNow = () =>
  new Date(Date.now() + 9 * 60 * 60 * 1000).toISOString().slice(0, -1);

export const stamp = (v: string) => new Date(v + '+09:00').toISOString();

export const format = (v: string) =>
  new Date(v).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' });

export const dateNow = () =>
  new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });

export const tomorrow = () => {
  const d = new Date(`${dateNow()}T00:00:00+09:00`);
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
};

export const futureYear = () => {
  const d = new Date(`${dateNow()}T00:00:00+09:00`);
  d.setUTCFullYear(d.getUTCFullYear() + 1);
  return d.toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
};

export const localDeadline = (s: string) =>
  new Date(new Date(s).getTime() + 9 * 3600000).toISOString().slice(0, 16);
