import type { Server } from '../interface.ts';
import { createApp } from '../src/app.ts';
import { setup } from './helpers.ts';

type Method = keyof Server;

// 本物のサーバーを包み、応答を落としたり、止めたりできる client。
export async function appSetup() {
  const s = await setup();
  const calls: { method: Method; args: unknown[] }[] = [];
  // 次の呼び出しの扱い。'lost-before': サーバーに届かない。'lost-after': サーバーは処理したが応答が届かない。
  const drops = new Map<Method, ('lost-before' | 'lost-after')[]>();
  // 止めた呼び出し。release を呼ぶまで応答しない。
  const holds = new Map<Method, { release: () => void }[]>();
  const pendingHolds: Method[] = [];

  const client = new Proxy({} as Server, {
    get(_t, prop: string) {
      const method = prop as Method;
      return async (...args: unknown[]) => {
        calls.push({ method, args });
        if (pendingHolds.includes(method)) {
          pendingHolds.splice(pendingHolds.indexOf(method), 1);
          await new Promise<void>((resolve) => {
            const list = holds.get(method) ?? [];
            list.push({ release: resolve });
            holds.set(method, list);
          });
        }
        const d = drops.get(method)?.shift();
        if (d === 'lost-before') throw new Error('network');
        const r = await (s.server[method] as (...a: unknown[]) => Promise<unknown>)(...args);
        if (d === 'lost-after') throw new Error('network');
        return r;
      };
    },
  });

  let n = 0;
  const app = createApp({ client, newRequestId: () => `app-req-${++n}` });

  return {
    ...s,
    app,
    calls,
    count: (m: Method) => calls.filter((c) => c.method === m).length,
    callsOf: (m: Method) => calls.filter((c) => c.method === m),
    drop: (m: Method, how: 'lost-before' | 'lost-after') => {
      const list = drops.get(m) ?? [];
      list.push(how);
      drops.set(m, list);
    },
    hold: (m: Method) => pendingHolds.push(m),
    release: (m: Method) => holds.get(m)?.shift()?.release(),
    waitHeld: async (m: Method) => {
      for (let i = 0; i < 1000 && !(holds.get(m)?.length); i++) await new Promise((r) => setImmediate(r));
    },
    fill: (amount: string, description = '交通費', usedOn = '2027-01-10') => {
      app.input('amount', amount);
      app.input('description', description);
      app.input('usedOn', usedOn);
    },
  };
}

export async function loggedIn() {
  const t = await appSetup();
  await t.app.login('alice');
  return t;
}

export async function onForm() {
  const t = await loggedIn();
  t.app.openForm();
  return t;
}
