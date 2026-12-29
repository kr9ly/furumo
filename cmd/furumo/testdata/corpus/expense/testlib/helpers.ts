import type { Store, StoreEntry, Clock, Server } from '../interface.ts';
import { createServer } from '../src/server.ts';

// 呼び出しのたびに、ほかの処理へ順番を譲るメモリの保存先。
export class MemoryStore implements Store {
  data = new Map<string, StoreEntry>();
  async tick() {
    await new Promise((r) => setImmediate(r));
  }
  async get(key: string) {
    await this.tick();
    const e = this.data.get(key);
    return e ? { key: e.key, value: structuredClone(e.value), version: e.version } : null;
  }
  async put(key: string, value: unknown, expectedVersion: number | null) {
    await this.tick();
    const e = this.data.get(key);
    if (expectedVersion === null ? e !== undefined : e === undefined || e.version !== expectedVersion) return false;
    this.data.set(key, { key, value: structuredClone(value), version: (e?.version ?? 0) + 1 });
    return true;
  }
  async list(prefix: string) {
    await this.tick();
    return [...this.data.values()].filter((e) => e.key.startsWith(prefix)).map((e) => ({ ...e, value: structuredClone(e.value) }));
  }
}

export class FakeClock implements Clock {
  t: number;
  constructor(t: number) {
    this.t = t;
  }
  now() {
    return this.t;
  }
}

// 2027-01-15 10:00（日本時間）
export const NOW = Date.parse('2027-01-15T01:00:00Z');
export const MIN = 60 * 1000;

export async function setup(start: number = NOW) {
  const store = new MemoryStore();
  const clock = new FakeClock(start);
  const server: Server = createServer({ store, clock });
  await server.registerUser('alice', 'bob');
  await server.registerUser('bob', null);
  await server.registerUser('carol', null);
  const tok = async (u: string) => {
    const r = await server.login(u);
    if (!r.ok) throw new Error('login failed');
    return r.value.token;
  };
  const alice = await tok('alice');
  const bob = await tok('bob');
  const carol = await tok('carol');
  let n = 0;
  const rid = () => `req-${++n}`;
  const input = (o: Partial<{ amount: number; description: string; usedOn: string }> = {}) => ({
    amount: 5000,
    description: '交通費',
    usedOn: '2027-01-10',
    ...o,
  });
  const draft = async (o = {}, token = alice) => {
    const r = await server.createDraft(token, rid(), input(o));
    if (!r.ok) throw new Error('draft failed: ' + r.error);
    return r.value;
  };
  const submitted = async (o = {}) => {
    const d = await draft(o);
    const r = await server.submit(alice, d.id, rid());
    if (!r.ok) throw new Error('submit failed: ' + r.error);
    return r.value;
  };
  // bob の承認者を carol にして、50,000円以上の申請を bob が一次承認する（carol が二次承認者）。
  const firstApproved = async (o = {}) => {
    await server.setApprover('bob', 'carol');
    const e = await submitted({ amount: 50000, ...o });
    const r = await server.approve(bob, e.id, e.revision);
    if (!r.ok || r.value.status !== 'first_approved') throw new Error('first approve failed');
    return r.value;
  };
  return { store, clock, server, alice, bob, carol, rid, input, draft, submitted, firstApproved, tok };
}
