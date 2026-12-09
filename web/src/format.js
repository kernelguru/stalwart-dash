const nf = new Intl.NumberFormat('de-DE');
const nf1 = new Intl.NumberFormat('de-DE', { maximumFractionDigits: 1 });

export const num = (v) => nf.format(Math.round(v ?? 0));

export const compact = (v) => {
  const a = Math.abs(v ?? 0);
  if (a >= 1e6) return `${nf1.format(v / 1e6)} Mio.`;
  if (a >= 1e4) return `${nf1.format(v / 1e3)} Tsd.`;
  return num(v);
};

export const bytes = (v) => {
  if (!v) return '0 B';
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let x = v;
  while (x >= 1024 && i < u.length - 1) {
    x /= 1024;
    i++;
  }
  return `${nf1.format(x)} ${u[i]}`;
};

export const fmtValue = (card) => (card.unit === 'bytes' ? bytes(card.value) : num(card.value));

// Trend gegenüber dem Vortag in Prozent (null, wenn nicht sinnvoll).
export const trend = (card) => {
  if (card.previous == null) return null;
  if (card.previous === 0) return card.value === 0 ? 0 : null;
  return ((card.value - card.previous) / card.previous) * 100;
};

export const timeLabel = (t, stepSec) => {
  const d = new Date(t * 1000);
  if (stepSec < 86400 && stepSec <= 3600) {
    return d.toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit' });
  }
  if (stepSec < 86400) {
    return `${d.toLocaleDateString('de-DE', { weekday: 'short' })} ${d.toLocaleTimeString('de-DE', { hour: '2-digit' })} Uhr`;
  }
  return d.toLocaleDateString('de-DE', { day: '2-digit', month: '2-digit' });
};

export const fullTime = (t) =>
  new Date(t * 1000).toLocaleString('de-DE', {
    weekday: 'short', day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit',
  });
