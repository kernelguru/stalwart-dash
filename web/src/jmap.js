// Helfer für die Stalwart-Verwaltungs-API (JMAP, Methoden mit "x:"-Präfix).
import { api } from './api.js';

export class JmapError extends Error {}

const describe = (e) => {
  if (!e) return 'Unbekannter Fehler';
  const parts = [e.type, e.description];
  if (e.properties?.length) parts.push(`(Felder: ${e.properties.join(', ')})`);
  return parts.filter(Boolean).join(' – ');
};

export async function call(methodCalls) {
  const r = await api('/jmap', { method: 'POST', body: { methodCalls } });
  for (const [name, args] of r.methodResponses) {
    if (name === 'error') throw new JmapError(`Stalwart: ${describe(args)}`);
  }
  return r.methodResponses;
}

// Liste per query + get in einer Anfrage.
export async function list(obj, { filter, sort, limit = 1000, properties } = {}) {
  const q = { limit };
  if (filter) q.filter = filter;
  if (sort) q.sort = sort;
  const g = { '#ids': { resultOf: 'q', name: `x:${obj}/query`, path: '/ids' } };
  if (properties) g.properties = properties;
  const res = await call([[`x:${obj}/query`, q, 'q'], [`x:${obj}/get`, g, 'g']]);
  const get = res.find(([n]) => n === `x:${obj}/get`);
  const query = res.find(([n]) => n === `x:${obj}/query`);
  return { list: get?.[1]?.list ?? [], total: query?.[1]?.total };
}

export async function get(obj, ids = null) {
  const res = await call([[`x:${obj}/get`, { ids }, 'g']]);
  return res[0][1].list ?? [];
}

export async function getSingleton(obj) {
  const l = await get(obj, ['singleton']);
  return l[0] ?? null;
}

export async function set(obj, args) {
  const res = await call([[`x:${obj}/set`, args, 's']]);
  const r = res[0][1];
  for (const key of ['notCreated', 'notUpdated', 'notDestroyed']) {
    const errs = r[key] && Object.values(r[key]);
    if (errs?.length) throw new JmapError(`Stalwart hat abgelehnt: ${describe(errs[0])}`);
  }
  return r;
}

export const create = async (obj, value) => {
  const r = await set(obj, { create: { n1: value } });
  return r.created?.n1;
};
export const update = (obj, id, patch) => set(obj, { update: { [id]: patch } });
export const destroy = (obj, ids) => set(obj, { destroy: Array.isArray(ids) ? ids : [ids] });

export async function action(type, fields = {}) {
  const r = await set('Action', { create: { a: { '@type': type, ...fields } } });
  return r.created?.a ?? {};
}

// Stalwart kodiert Listen als Objekte mit Index-Schlüsseln und Sets als {wert: true}.
export const asArray = (v) => (Array.isArray(v) ? v : v && typeof v === 'object' ? Object.values(v) : []);
export const toList = (arr) => Object.fromEntries(arr.map((v, i) => [String(i), v]));
export const setKeys = (v) => (Array.isArray(v) ? v : v && typeof v === 'object' ? Object.keys(v).filter((k) => v[k]) : []);
export const toSet = (arr) => Object.fromEntries(arr.map((k) => [k, true]));
