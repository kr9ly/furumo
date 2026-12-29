import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup, MIN } from '../testlib/helpers.ts';

const E = (error: string) => ({ ok: false, error });
const HOUR = 60 * MIN;

// 時計を進めて、トークン（30分で切れる）を取り直す。
async function later(s: Awaited<ReturnType<typeof setup>>, ms: number) {
  s.clock.t += ms;
  s.alice = await s.tok('alice');
  s.bob = await s.tok('bob');
  s.carol = await s.tok('carol');
}

// ---- 承認を取り消す（変更2） ----

// furumo: 承認を取り消す.ログインの期限が切れていると取り消せない #57abbe
test('ログインの期限が切れていると取り消せない', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.approve(s.bob, e.id, 1);
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.revokeApproval(s.bob, e.id, 1), E('unauthenticated'));
  assert.deepEqual(await s.server.revokeApproval('no-such-token', e.id, 1), E('unauthenticated'));
});

// furumo: 承認を取り消す.無い申請の承認は取り消せない #9e2223
test('無い申請と削除した下書きの承認は取り消せない。権限なしより先に返す', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.revokeApproval(s.carol, 'alice/1', 1), E('not_found'));
  assert.deepEqual(await s.server.revokeApproval(s.bob, 'bad-id', 1), E('not_found'));
  const d = await s.draft();
  await s.server.deleteDraft(s.alice, d.id);
  assert.deepEqual(await s.server.revokeApproval(s.bob, d.id, 1), E('not_found'));
});

// furumo: 承認を取り消す.最後に承認した人でないと取り消せない #20c04d
test('最後の承認をした利用者でないと「権限なし」。状態と版より先に返す', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(await s.server.revokeApproval(s.carol, e.id, 1), E('forbidden'));
  assert.deepEqual(await s.server.revokeApproval(s.alice, e.id, 99), E('forbidden'));
  // 二次承認者が承認したあとは、一次承認者は取り消せない
  const f = await s.firstApproved();
  await s.server.approve(s.carol, f.id, f.revision);
  assert.deepEqual(await s.server.revokeApproval(s.bob, f.id, f.revision), E('forbidden'));
  // 一次承認済みの申請を、まだ承認していない二次承認者は取り消せない
  const f2 = await s.firstApproved();
  assert.deepEqual(await s.server.revokeApproval(s.carol, f2.id, f2.revision), E('forbidden'));
  // 承認の記録が無い申請では、申請者と、承認者でない利用者は「権限なし」
  const e2 = await s.submitted();
  assert.deepEqual(await s.server.revokeApproval(s.alice, e2.id, 1), E('forbidden'));
  await s.server.registerUser('dave', null);
  assert.deepEqual(await s.server.revokeApproval(await s.tok('dave'), e2.id, 1), E('forbidden'));
});

test('承認者を変えたあとも、取り消せるのは承認した本人。新しい承認者は取り消せない', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.approve(s.bob, e.id, 1);
  await s.server.setApprover('alice', 'carol');
  assert.deepEqual(await s.server.revokeApproval(s.carol, e.id, 1), E('forbidden'));
  const r = await s.server.revokeApproval(s.bob, e.id, 1);
  assert.equal(r.ok && r.value.status, 'submitted');
});

// furumo: 承認を取り消す.承認されていない申請は取り消せない #b92a51
test('下書き、申請中、差し戻し、取り下げの申請は「状態が変更済み」。版より先に返す', async () => {
  const s = await setup();
  // 承認の記録が無い申請: いまの承認者が呼ぶと「状態が変更済み」
  const d = await s.draft();
  assert.deepEqual(await s.server.revokeApproval(s.bob, d.id, 1), E('state_changed'));
  const e = await s.submitted();
  assert.deepEqual(await s.server.revokeApproval(s.bob, e.id, 99), E('state_changed'));
  const r = await s.submitted();
  await s.server.sendBack(s.bob, r.id, 1, 'x');
  assert.deepEqual(await s.server.revokeApproval(s.bob, r.id, 1), E('state_changed'));
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.revokeApproval(s.bob, w.id, 1), E('state_changed'));
  // 一次承認したあとに取り下げた申請と、二次承認者が差し戻した申請: 一次承認した本人に「状態が変更済み」
  const fw = await s.firstApproved();
  await s.server.withdraw(s.alice, fw.id);
  assert.deepEqual(await s.server.revokeApproval(s.bob, fw.id, fw.revision), E('state_changed'));
  const fr = await s.firstApproved();
  await s.server.sendBack(s.carol, fr.id, fr.revision, 'x');
  assert.deepEqual(await s.server.revokeApproval(s.bob, fr.id, fr.revision), E('state_changed'));
  // もう1度申請して申請中になっても、取り消せる承認は無い
  await s.server.submit(s.alice, fr.id, s.rid());
  assert.deepEqual(await s.server.revokeApproval(s.bob, fr.id, fr.revision), E('state_changed'));
  // 取り消して申請中に戻った申請を、もう1度取り消す
  const e2 = await s.submitted();
  await s.server.approve(s.bob, e2.id, 1);
  await s.server.revokeApproval(s.bob, e2.id, 1);
  assert.deepEqual(await s.server.revokeApproval(s.bob, e2.id, 1), E('state_changed'));
});

// furumo: 承認を取り消す.内容が変わった一次承認済みの申請は取り消せない #ea911f
test('一次承認済みの申請を古い版で取り消すと「内容が変更済み」。期限切れより先に返す', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.revokeApproval(s.bob, f.id, f.revision + 1), E('content_changed'));
  await later(s, 24 * HOUR);
  assert.deepEqual(await s.server.revokeApproval(s.bob, f.id, f.revision + 1), E('content_changed'));
});

// furumo: 承認を取り消す.一次承認から24時間たつと取り消せない #dd185f
test('一次承認からちょうど24時間たつと「取り消し期限切れ」', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await later(s, 24 * HOUR);
  assert.deepEqual(await s.server.revokeApproval(s.bob, f.id, f.revision), E('revoke_expired'));
  const now = await s.server.getExpense(s.alice, f.id);
  assert.equal(now.ok && now.value.status, 'first_approved');
});

// furumo: 承認を取り消す.一次承認を取り消すと申請中に戻る #638094
test('一次承認者が一次承認済みの申請の承認を取り消すと、申請中に戻る。revision は増えない。24時間の1ミリ秒前は取り消せる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await later(s, 24 * HOUR - 1);
  const r = await s.server.revokeApproval(s.bob, f.id, f.revision);
  assert.deepEqual(r.ok && r.value, { ...f, status: 'submitted' });
  const toApprove = await s.server.listToApprove(s.bob);
  assert.deepEqual(toApprove.ok && toApprove.value.map((x) => x.id), [f.id]);
  const carolList = await s.server.listToApprove(s.carol);
  assert.deepEqual(carolList.ok && carolList.value, []);
});

// furumo: 承認を取り消す.内容が変わった承認済みの申請は取り消せない #59181d
test('承認済みの申請を古い版で取り消すと「内容が変更済み」', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(await s.server.revokeApproval(s.bob, e.id, 2), E('content_changed'));
  assert.deepEqual(await s.server.revokeApproval(s.bob, e.id, 0), E('content_changed'));
});

// furumo: 承認を取り消す.承認から24時間たつと取り消せない #af06bb
test('承認からちょうど24時間たつと「取り消し期限切れ」', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  const e = await s.submitted();
  await later(s, HOUR);
  await s.server.approve(s.carol, f.id, f.revision);
  await s.server.approve(s.bob, e.id, 1);
  await later(s, 24 * HOUR);
  assert.deepEqual(await s.server.revokeApproval(s.carol, f.id, f.revision), E('revoke_expired'));
  assert.deepEqual(await s.server.revokeApproval(s.bob, e.id, 1), E('revoke_expired'));
});

// furumo: 承認を取り消す.二次承認を取り消すと一次承認済みに戻る #fab3b2
test('二次承認者が承認済みの申請の承認を取り消すと、一次承認済みに戻る', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await s.server.approve(s.carol, f.id, f.revision);
  const r = await s.server.revokeApproval(s.carol, f.id, f.revision);
  assert.deepEqual(r.ok && r.value, { ...f, status: 'first_approved' });
  const list = await s.server.listToApprove(s.carol);
  assert.deepEqual(list.ok && list.value.map((x) => x.id), [f.id]);
  // もう1度二次承認できる
  const again = await s.server.approve(s.carol, f.id, f.revision);
  assert.equal(again.ok && again.value.status, 'approved');
});

// furumo: 承認を取り消す.一次承認者だけの承認を取り消すと申請中に戻る #9bb316
test('一次承認者の承認だけで承認済みになった申請の承認を取り消すと、申請中に戻る', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.approve(s.bob, e.id, 1);
  const r = await s.server.revokeApproval(s.bob, e.id, 1);
  assert.deepEqual(r.ok && r.value, { ...e, status: 'submitted' });
  // 一次承認者に承認者がいない50,000円以上の申請も同じ
  const big = await s.submitted({ amount: 80000 });
  await s.server.approve(s.bob, big.id, 1);
  const r2 = await s.server.revokeApproval(s.bob, big.id, 1);
  assert.equal(r2.ok && r2.value.status, 'submitted');
});

test('二次承認を取り消したあとは、一次承認者の承認が最後の承認になり、一次承認から24時間のあいだ取り消せる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await later(s, 10 * HOUR);
  await s.server.approve(s.carol, f.id, f.revision);
  await s.server.revokeApproval(s.carol, f.id, f.revision);
  // 二次承認者はもう取り消せない
  assert.deepEqual(await s.server.revokeApproval(s.carol, f.id, f.revision), E('forbidden'));
  const r = await s.server.revokeApproval(s.bob, f.id, f.revision);
  assert.equal(r.ok && r.value.status, 'submitted');
});

test('二次承認を取り消したあとの、一次承認の取り消しの期限は、一次承認の時刻から数える', async () => {
  const s = await setup();
  const f2 = await s.firstApproved();
  await later(s, 20 * HOUR);
  await s.server.approve(s.carol, f2.id, f2.revision);
  await later(s, 4 * HOUR);
  await s.server.revokeApproval(s.carol, f2.id, f2.revision);
  assert.deepEqual(await s.server.revokeApproval(s.bob, f2.id, f2.revision), E('revoke_expired'));
});

test('一次承認者で二次承認者でもある人は、2回の承認を順に取り消せる', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  await s.server.approve(s.bob, e.id, 1);
  await s.server.approve(s.bob, e.id, 1);
  const r1 = await s.server.revokeApproval(s.bob, e.id, 1);
  assert.equal(r1.ok && r1.value.status, 'first_approved');
  const r2 = await s.server.revokeApproval(s.bob, e.id, 1);
  assert.equal(r2.ok && r2.value.status, 'submitted');
});

test('取り消して申請中に戻った申請は、申請者が内容を変えられ、承認者は新しい版で承認する', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.approve(s.bob, e.id, 1);
  await s.server.revokeApproval(s.bob, e.id, 1);
  const u = await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 7000 }));
  assert.equal(u.ok && u.value.revision, 2);
  assert.deepEqual(await s.server.approve(s.bob, e.id, 1), E('content_changed'));
  const a = await s.server.approve(s.bob, e.id, 2);
  assert.equal(a.ok && a.value.status, 'approved');
});

test('取り消した申請も、月の上限の合計に入る（申請中に戻るため）', async () => {
  const s = await setup();
  const ids: string[] = [];
  for (let i = 0; i < 3; i++) ids.push((await s.submitted({ amount: 100000 })).id);
  await s.server.approve(s.bob, ids[0], 1);
  await s.server.revokeApproval(s.bob, ids[0], 1);
  const d = await s.draft({ amount: 1 });
  assert.deepEqual(await s.server.submit(s.alice, d.id, s.rid()), E('monthly_limit_exceeded'));
});

test('一次承認者の取り消しと二次承認者の承認が同時に届くと、どちらか1つだけが成功する', async () => {
  for (let i = 0; i < 10; i++) {
    const s = await setup();
    const f = await s.firstApproved();
    const calls = [s.server.revokeApproval(s.bob, f.id, f.revision), s.server.approve(s.carol, f.id, f.revision)];
    const [rv, ap] = i % 2 === 0 ? await Promise.all(calls) : (await Promise.all(calls.reverse())).reverse();
    assert.equal([rv, ap].filter((r) => r.ok).length, 1);
    const now = await s.server.getExpense(s.alice, f.id);
    assert.equal(now.ok && now.value.status, rv.ok ? 'submitted' : 'approved');
  }
});

test('取り消しと取り下げ、取り消しと差し戻しが同時に届いても、1つの状態に決まり、成功した操作の結果が残る', async () => {
  for (let i = 0; i < 10; i++) {
    const s = await setup();
    const f = await s.firstApproved();
    const [rv, w, sb] = await Promise.all([
      s.server.revokeApproval(s.bob, f.id, f.revision),
      s.server.withdraw(s.alice, f.id),
      s.server.sendBack(s.carol, f.id, f.revision, 'x'),
    ]);
    const now = await s.server.getExpense(s.alice, f.id);
    const status = now.ok && now.value.status;
    // 取り消しのあとは、申請中なので取り下げられる（二次承認者の差し戻しは権限なし）
    if (w.ok) assert.equal(status, 'withdrawn');
    else if (sb.ok) assert.equal(status, 'returned');
    else assert.equal(status, 'submitted');
    assert.ok(rv.ok || w.ok || sb.ok);
  }
});

test('同じ取り消しが同時に2回届いても、1回だけ成功する', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await s.server.approve(s.carol, f.id, f.revision);
  const rs = await Promise.all([
    s.server.revokeApproval(s.carol, f.id, f.revision),
    s.server.revokeApproval(s.carol, f.id, f.revision),
  ]);
  assert.equal(rs.filter((r) => r.ok).length, 1);
  const now = await s.server.getExpense(s.alice, f.id);
  assert.equal(now.ok && now.value.status, 'first_approved');
});
