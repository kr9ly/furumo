import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup, MIN } from '../testlib/helpers.ts';

// furumo: 利用者を登録する.利用者を登録する #2fd280
test('利用者を登録すると、ログインできる。登録し直すと承認者が置き換わる', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.registerUser('dave', 'bob'), { ok: true, value: null });
  const dave = await s.tok('dave');
  const e = await s.draft({}, dave);
  await s.server.submit(dave, e.id, s.rid());
  assert.equal((await s.server.getExpense(s.bob, e.id)).ok, true);
  assert.deepEqual(await s.server.registerUser('dave', 'carol'), { ok: true, value: null });
  assert.deepEqual(await s.server.getExpense(s.bob, e.id), { ok: false, error: 'forbidden' });
  assert.equal((await s.server.getExpense(s.carol, e.id)).ok, true);
});

// furumo: 承認者を設定する.承認者を変える #c8647f
test('承認者を変えると、新しい承認者だけが承認と差し戻しをできる', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.setApprover('alice', 'carol'), { ok: true, value: null });
  assert.deepEqual(await s.server.approve(s.bob, e.id, e.revision), { ok: false, error: 'forbidden' });
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, e.revision, 'x'), { ok: false, error: 'forbidden' });
  const r = await s.server.approve(s.carol, e.id, e.revision);
  assert.equal(r.ok && r.value.status, 'approved');
});

// furumo: 承認者を設定する.登録していない利用者の承認者は変えられない #f67d45
test('登録していない利用者の承認者は変えられない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.setApprover('nobody', 'bob'), { ok: false, error: 'not_found' });
});

// furumo: ログインする.ログインする #425457
test('登録した利用者はログインでき、トークンは発行から30分のあいだ使える', async () => {
  const s = await setup();
  const r = await s.server.login('alice');
  assert.equal(r.ok, true);
  const token = r.ok ? r.value.token : '';
  s.clock.t += 30 * MIN - 1;
  assert.equal((await s.server.listMine(token)).ok, true);
  s.clock.t += 1;
  assert.deepEqual(await s.server.listMine(token), { ok: false, error: 'unauthenticated' });
});

// furumo: ログインする.登録していない利用者はログインできない #5c4ab3
test('登録していない利用者はログインできない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.login('nobody'), { ok: false, error: 'forbidden' });
});

test('発行していないトークンは「ログイン期限切れ」', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.listMine('not-a-token'), { ok: false, error: 'unauthenticated' });
});

// furumo: 自分の申請を一覧する.自分の申請を一覧する #09ca29
test('listMine は自分の申請を全部返し、削除した下書きは返さない', async () => {
  const s = await setup();
  const a = await s.draft();
  const b = await s.submitted();
  const c = await s.draft();
  await s.server.deleteDraft(s.alice, c.id);
  await s.draft({}, s.carol);
  const r = await s.server.listMine(s.alice);
  assert.deepEqual(r.ok && r.value.map((e) => e.id), [a.id, b.id]);
});

// furumo: 自分の申請を一覧する.ログインの期限が切れていると一覧できない #06c50a
test('ログインの期限が切れていると一覧できない', async () => {
  const s = await setup();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.listMine(s.alice), { ok: false, error: 'unauthenticated' });
});

// furumo: 承認する申請を一覧する.承認する申請を一覧する #ac3f74
test('listToApprove は、自分が承認者である利用者の、申請中の申請だけを返す', async () => {
  const s = await setup();
  await s.draft();
  const sub = await s.submitted();
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  await s.server.registerUser('dave', 'carol');
  const dave = await s.tok('dave');
  const d = await s.draft({}, dave);
  await s.server.submit(dave, d.id, s.rid());
  const r = await s.server.listToApprove(s.bob);
  assert.deepEqual(r.ok && r.value.map((e) => e.id), [sub.id]);
  await s.server.setApprover('alice', 'carol');
  const r2 = await s.server.listToApprove(s.bob);
  assert.deepEqual(r2.ok && r2.value, []);
  const r3 = await s.server.listToApprove(s.carol);
  assert.deepEqual(r3.ok && r3.value.map((e) => e.id).sort(), [sub.id, d.id].sort());
});

test('listToApprove は、自分が一次承認者である申請中の申請と、自分が二次承認者である一次承認済みの申請を返す', async () => {
  const s = await setup();
  const f = await s.firstApproved(); // alice の申請。bob が一次承認、carol が二次承認者
  const sub = await s.submitted({ amount: 50000 });
  await s.server.registerUser('dave', 'carol');
  const dave = await s.tok('dave');
  const d = await s.draft({}, dave);
  await s.server.submit(dave, d.id, s.rid());
  const r = await s.server.listToApprove(s.bob);
  assert.deepEqual(r.ok && r.value.map((e) => e.id), [sub.id]);
  const r2 = await s.server.listToApprove(s.carol);
  assert.deepEqual(r2.ok && r2.value.map((e) => e.id).sort(), [f.id, d.id].sort());
  // 二次承認者が承認したら、一覧から消える
  await s.server.approve(s.carol, f.id, f.revision);
  const r3 = await s.server.listToApprove(s.carol);
  assert.deepEqual(r3.ok && r3.value.map((e) => e.id), [d.id]);
  // 自分の申請は、二次承認者としても返さない
  await s.server.setApprover('bob', 'alice');
  const g = await s.submitted({ amount: 50000 });
  await s.server.approve(s.bob, g.id, 1);
  const r4 = await s.server.listToApprove(s.alice);
  assert.deepEqual(r4.ok && r4.value, []);
});

// furumo: 承認する申請を一覧する.ログインの期限が切れていると承認する申請を一覧できない #29a22e
test('ログインの期限が切れていると承認する申請を一覧できない', async () => {
  const s = await setup();
  s.clock.t += 31 * MIN;
  assert.deepEqual(await s.server.listToApprove(s.bob), { ok: false, error: 'unauthenticated' });
});
