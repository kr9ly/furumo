import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup, MIN } from '../testlib/helpers.ts';

const E = (error: string) => ({ ok: false, error });

// ---- 承認する ----

// furumo: 承認する.ログインの期限が切れていると承認できない #bab559
test('ログインの期限が切れていると承認できない', async () => {
  const s = await setup();
  const e = await s.submitted();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.approve(s.bob, e.id, 1), E('unauthenticated'));
});

// furumo: 承認する.無い申請は承認できない #719bcc
test('無い申請は承認できない。権限なしより先に返す', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.approve(s.carol, 'alice/1', 1), E('not_found'));
});

// furumo: 承認する.いまの承認者でないと承認できない #83e5ec
test('いまの承認者でないと承認できない。自分の申請も承認できない', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.approve(s.carol, e.id, 1), E('forbidden'));
  assert.deepEqual(await s.server.approve(s.alice, e.id, 1), E('forbidden'));
  // 自分を承認者にしても、自分の申請は承認できない
  await s.server.setApprover('alice', 'alice');
  assert.deepEqual(await s.server.approve(s.alice, e.id, 1), E('forbidden'));
  assert.deepEqual(await s.server.sendBack(s.alice, e.id, 1, 'x'), E('forbidden'));
});

// furumo: 承認する.下書きは承認できない #3fd8d6
test('承認者に下書きは見せないので、下書きの承認は「権限なし」', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.approve(s.bob, d.id, 1), E('forbidden'));
});

// furumo: 承認する.申請中でない申請は承認できない #e504f7
test('承認済み、差し戻し、取り下げの申請は「状態が変更済み」。版が違っても状態を先に返す', async () => {
  const s = await setup();
  const a = await s.submitted();
  await s.server.approve(s.bob, a.id, 1);
  assert.deepEqual(await s.server.approve(s.bob, a.id, 9), E('state_changed'));
  const r = await s.submitted();
  await s.server.sendBack(s.bob, r.id, 1, 'x');
  assert.deepEqual(await s.server.approve(s.bob, r.id, 1), E('state_changed'));
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.approve(s.bob, w.id, 1), E('state_changed'));
});

// furumo: 承認する.申請を承認する #86528f
test('申請中の申請を、見た版で承認する。50,000円未満か、一次承認者に承認者がいなければ承認済みになる', async () => {
  const s = await setup();
  const e = await s.submitted();
  const r = await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(r.ok && r.value, { ...e, status: 'approved' });
  // bob に承認者がいないので、50,000円以上も1人の承認で承認済み
  const big = await s.submitted({ amount: 100000 });
  const r2 = await s.server.approve(s.bob, big.id, 1);
  assert.equal(r2.ok && r2.value.status, 'approved');
  // bob に承認者がいても、49,999円は1人の承認で承認済み
  await s.server.setApprover('bob', 'carol');
  const small = await s.submitted({ amount: 49999 });
  const r3 = await s.server.approve(s.bob, small.id, 1);
  assert.equal(r3.ok && r3.value.status, 'approved');
});

// furumo: 承認する.高額の申請を一次承認する #353776
test('一次承認者に承認者がいるとき、50,000円以上の申請を一次承認者が承認すると一次承認済みになる', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'carol');
  const e = await s.submitted({ amount: 50000 });
  const r = await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(r.ok && r.value, { ...e, status: 'first_approved' });
  const now = await s.server.getExpense(s.alice, e.id);
  assert.equal(now.ok && now.value.status, 'first_approved');
  // 申請中に金額を50,000円以上に変えた申請も、承認のときの金額で決める
  const e2 = await s.submitted({ amount: 1000 });
  await s.server.updateExpense(s.alice, e2.id, 1, s.input({ amount: 60000 }));
  const r2 = await s.server.approve(s.bob, e2.id, 2);
  assert.equal(r2.ok && r2.value.status, 'first_approved');
});

// furumo: 承認する.一次承認者は一次承認済みの申請を承認できない #7fce1a
test('一次承認者は、一次承認済みの申請を承認できない（「権限なし」）', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.approve(s.bob, f.id, f.revision), E('forbidden'));
  assert.deepEqual(await s.server.approve(s.bob, f.id, 99), E('forbidden'));
});

// furumo: 承認する.二次承認者は一次承認済みの前の申請を承認できない #5a1aaa
test('二次承認者は、下書きと申請中の申請を承認できない（「権限なし」）', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'carol');
  const d = await s.draft({ amount: 50000 });
  assert.deepEqual(await s.server.approve(s.carol, d.id, 1), E('forbidden'));
  const e = await s.submitted({ amount: 50000 });
  assert.deepEqual(await s.server.approve(s.carol, e.id, 1), E('forbidden'));
});

// furumo: 承認する.二次承認者は終わった申請を承認できない #36b733
test('二次承認者は、承認済み、差し戻し、取り下げの申請を承認できない（「状態が変更済み」）', async () => {
  const s = await setup();
  const a = await s.firstApproved();
  await s.server.approve(s.carol, a.id, a.revision);
  assert.deepEqual(await s.server.approve(s.carol, a.id, a.revision), E('state_changed'));
  const r = await s.firstApproved();
  await s.server.sendBack(s.carol, r.id, r.revision, 'x');
  assert.deepEqual(await s.server.approve(s.carol, r.id, r.revision), E('state_changed'));
  const w = await s.firstApproved();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.approve(s.carol, w.id, 99), E('state_changed'));
});

// furumo: 承認する.内容が変わった一次承認済みの申請は承認できない #c5d159
test('二次承認者が古い版で承認すると「内容が変更済み」', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.approve(s.carol, f.id, f.revision + 1), E('content_changed'));
});

// furumo: 承認する.一次承認済みの申請を二次承認する #fb1d1d
test('一次承認済みの申請を、二次承認者が見た版で承認すると承認済みになる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  const r = await s.server.approve(s.carol, f.id, f.revision);
  assert.deepEqual(r.ok && r.value, { ...f, status: 'approved' });
});

test('二次承認者は、操作のときの承認者で決める。承認者を変えたあとは、新しい二次承認者だけが承認できる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await s.server.registerUser('dave', null);
  const dave = await s.tok('dave');
  await s.server.setApprover('bob', 'dave');
  assert.deepEqual(await s.server.approve(s.carol, f.id, f.revision), E('forbidden'));
  assert.deepEqual(await s.server.getExpense(s.carol, f.id), E('forbidden'));
  // 一次承認者を変えると、その承認者の承認者が二次承認者になる
  await s.server.setApprover('alice', 'carol');
  await s.server.setApprover('carol', 'dave');
  assert.deepEqual(await s.server.approve(s.bob, f.id, f.revision), E('forbidden'));
  const r = await s.server.approve(dave, f.id, f.revision);
  assert.equal(r.ok && r.value.status, 'approved');
});

test('一次承認者の承認者がいなくなると、一次承認済みの申請は誰も承認できない。申請者は取り下げられる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  await s.server.setApprover('bob', null);
  assert.deepEqual(await s.server.approve(s.bob, f.id, f.revision), E('forbidden'));
  assert.deepEqual(await s.server.approve(s.carol, f.id, f.revision), E('forbidden'));
  assert.equal((await s.server.withdraw(s.alice, f.id)).ok, true);
});

test('自分の申請は、二次承認者としても承認と差し戻しができない', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'alice');
  const e = await s.submitted({ amount: 50000 });
  const r = await s.server.approve(s.bob, e.id, 1);
  assert.equal(r.ok && r.value.status, 'first_approved');
  assert.deepEqual(await s.server.approve(s.alice, e.id, 1), E('forbidden'));
  assert.deepEqual(await s.server.sendBack(s.alice, e.id, 1, 'x'), E('forbidden'));
});

// furumo: 承認する.一次承認者で二次承認者の人も下書きは承認できない #842528
test('一次承認者で二次承認者でもある人も、下書きは承認できない（「権限なし」）', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const d = await s.draft({ amount: 50000 });
  assert.deepEqual(await s.server.approve(s.bob, d.id, 1), E('forbidden'));
});

// furumo: 承認する.一次承認者で二次承認者の人も終わった申請は承認できない #19865e
test('一次承認者で二次承認者でもある人も、承認済み、差し戻し、取り下げの申請は承認できない', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const a = await s.submitted();
  await s.server.approve(s.bob, a.id, 1);
  assert.deepEqual(await s.server.approve(s.bob, a.id, 1), E('state_changed'));
  const r = await s.submitted();
  await s.server.sendBack(s.bob, r.id, 1, 'x');
  assert.deepEqual(await s.server.approve(s.bob, r.id, 1), E('state_changed'));
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.approve(s.bob, w.id, 1), E('state_changed'));
});

// furumo: 承認する.一次承認者で二次承認者の人も内容が変わった申請は承認できない #80704f
test('一次承認者で二次承認者でもある人が、申請中の申請を古い版で承認すると「内容が変更済み」', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  assert.deepEqual(await s.server.approve(s.bob, e.id, 2), E('content_changed'));
});

// furumo: 承認する.一次承認者で二次承認者の人が高額の申請を一次承認する #95bde2
// furumo: 承認する.一次承認者で二次承認者の人が二次承認する #026329
test('一次承認者で二次承認者でもある人は、同じ申請を2回承認できる（一次承認済み、承認済みの順）', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  const r1 = await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(r1.ok && r1.value, { ...e, status: 'first_approved' });
  const r2 = await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(r2.ok && r2.value, { ...e, status: 'approved' });
  // 50,000円未満は1回で承認済み
  // furumo: 承認する.一次承認者で二次承認者の人が申請を承認する #0fd223
  const small = await s.submitted({ amount: 49999 });
  const r3 = await s.server.approve(s.bob, small.id, 1);
  assert.equal(r3.ok && r3.value.status, 'approved');
});

// furumo: 承認する.一次承認者で二次承認者の人も内容が変わった一次承認済みの申請は承認できない #b9168a
test('一次承認者で二次承認者でもある人が、一次承認済みの申請を古い版で承認すると「内容が変更済み」', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(await s.server.approve(s.bob, e.id, 2), E('content_changed'));
});

// furumo: 承認する.内容が変わった申請は承認できない #59bc68
test('申請者が内容を変えたあとは、古い版の承認は「内容が変更済み」', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 1 }));
  assert.deepEqual(await s.server.approve(s.bob, e.id, 1), E('content_changed'));
  assert.equal((await s.server.approve(s.bob, e.id, 2)).ok, true);
});

test('承認と取り下げが同時に届くと、どちらか1つだけが成功し、もう1つは「状態が変更済み」', async () => {
  for (let i = 0; i < 10; i++) {
    const s = await setup();
    const e = await s.submitted();
    const [a, w] = await Promise.all([s.server.approve(s.bob, e.id, 1), s.server.withdraw(s.alice, e.id)]);
    assert.equal([a, w].filter((r) => r.ok).length, 1);
    const loser = a.ok ? w : a;
    assert.deepEqual(loser, E('state_changed'));
    const winner = a.ok ? a : w;
    const now = await s.server.getExpense(s.alice, e.id);
    assert.equal(now.ok && now.value.status, winner.ok && winner.value.status);
  }
});

test('一次承認済みの申請に、二次承認者の承認と取り下げが同時に届くと、どちらか1つだけが成功する', async () => {
  for (let i = 0; i < 10; i++) {
    const s = await setup();
    const f = await s.firstApproved();
    const [a, w] = await Promise.all([s.server.approve(s.carol, f.id, f.revision), s.server.withdraw(s.alice, f.id)]);
    assert.equal([a, w].filter((r) => r.ok).length, 1);
    assert.deepEqual(a.ok ? w : a, E('state_changed'));
    const winner = a.ok ? a : w;
    const now = await s.server.getExpense(s.alice, f.id);
    assert.equal(now.ok && now.value.status, winner.ok && winner.value.status);
  }
});

test('一次承認済みの申請に、二次承認者の承認と差し戻しと取り下げが同時に届いても、1つの状態に決まる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  const results = await Promise.all([
    s.server.approve(s.carol, f.id, f.revision),
    s.server.sendBack(s.carol, f.id, f.revision, '直して'),
    s.server.withdraw(s.alice, f.id),
    s.server.updateExpense(s.alice, f.id, f.revision, s.input({ amount: 2 })),
  ]);
  const ok = results.filter((r) => r.ok);
  assert.equal(ok.length, 1);
  const now = await s.server.getExpense(s.alice, f.id);
  assert.equal(now.ok && now.value.status, ok[0].ok && ok[0].value.status);
  assert.deepEqual(results[3], E('state_changed'));
});

test('同時に届く操作のどの組み合わせでも、申請は1つの状態に決まり、成功した操作の結果が残る', async () => {
  const s = await setup();
  const e = await s.submitted();
  const results = await Promise.all([
    s.server.approve(s.bob, e.id, 1),
    s.server.sendBack(s.bob, e.id, 1, '直して'),
    s.server.withdraw(s.alice, e.id),
    s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 2 })),
  ]);
  const now = await s.server.getExpense(s.alice, e.id);
  assert.ok(now.ok);
  if (!now.ok) return;
  const statusChanges = results.slice(0, 3).filter((r) => r.ok);
  assert.ok(statusChanges.length <= 1);
  if (statusChanges.length === 1 && statusChanges[0].ok) assert.equal(now.value.status, statusChanges[0].value.status);
  else assert.equal(now.value.status, 'submitted');
  for (const r of results) if (!r.ok) assert.ok(['state_changed', 'content_changed'].includes(r.error));
  const upd = results[3];
  assert.equal(now.value.revision, upd.ok ? 2 : 1);
});

// ---- 差し戻す ----

// furumo: 差し戻す.ログインの期限が切れていると差し戻せない #efc05a
test('ログインの期限が切れていると差し戻せない', async () => {
  const s = await setup();
  const e = await s.submitted();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 1, ''), E('unauthenticated'));
});

// furumo: 差し戻す.無い申請は差し戻せない #493774
test('無い申請は差し戻せない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.sendBack(s.bob, 'alice/3', 1, 'x'), E('not_found'));
});

// furumo: 差し戻す.いまの承認者でないと差し戻せない #e2e933
test('いまの承認者でないと差し戻せない', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.sendBack(s.carol, e.id, 1, ''), E('forbidden'));
});

// furumo: 差し戻す.下書きは差し戻せない #6a2a01
test('下書きの差し戻しは「権限なし」', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.sendBack(s.bob, d.id, 1, 'x'), E('forbidden'));
});

// furumo: 差し戻す.申請中でない申請は差し戻せない #e78525
test('申請中でない申請は差し戻せない', async () => {
  const s = await setup();
  const a = await s.submitted();
  await s.server.approve(s.bob, a.id, 1);
  assert.deepEqual(await s.server.sendBack(s.bob, a.id, 1, ''), E('state_changed'));
});

// furumo: 差し戻す.内容が変わった申請は差し戻せない #10ea2d
test('内容が変わった申請は差し戻せない。コメントより版を先に返す', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.updateExpense(s.alice, e.id, 1, s.input());
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 1, ''), E('content_changed'));
});

// furumo: 差し戻す.申請を差し戻す #d11514
test('申請中の申請をコメントを付けて差し戻す。1文字と200文字のコメントは通る', async () => {
  const s = await setup();
  const e = await s.submitted();
  const r = await s.server.sendBack(s.bob, e.id, 1, 'あ');
  assert.deepEqual(r.ok && r.value, { ...e, status: 'returned', comment: 'あ' });
  const e2 = await s.submitted();
  assert.equal((await s.server.sendBack(s.bob, e2.id, 1, 'あ'.repeat(200))).ok, true);
});

// furumo: 差し戻す.コメントが範囲外だと差し戻せない #9bffc2
test('コメントが0文字か201文字だと「コメントが範囲外」', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 1, ''), E('invalid_comment'));
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 1, 'あ'.repeat(201)), E('invalid_comment'));
});

// furumo: 差し戻す.一次承認者は一次承認済みの申請を差し戻せない #490cf7
test('一次承認者は、一次承認済みの申請を差し戻せない（「権限なし」）', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.sendBack(s.bob, f.id, f.revision, 'x'), E('forbidden'));
});

// furumo: 差し戻す.二次承認者は一次承認済みの前の申請を差し戻せない #f27c47
test('二次承認者は、下書きと申請中の申請を差し戻せない（「権限なし」）', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'carol');
  const d = await s.draft({ amount: 50000 });
  assert.deepEqual(await s.server.sendBack(s.carol, d.id, 1, 'x'), E('forbidden'));
  const e = await s.submitted({ amount: 50000 });
  assert.deepEqual(await s.server.sendBack(s.carol, e.id, 1, ''), E('forbidden'));
});

// furumo: 差し戻す.二次承認者は終わった申請を差し戻せない #33b2f0
test('二次承認者は、承認済み、差し戻し、取り下げの申請を差し戻せない（「状態が変更済み」）', async () => {
  const s = await setup();
  const a = await s.firstApproved();
  await s.server.approve(s.carol, a.id, a.revision);
  assert.deepEqual(await s.server.sendBack(s.carol, a.id, a.revision, 'x'), E('state_changed'));
  const r = await s.firstApproved();
  await s.server.sendBack(s.carol, r.id, r.revision, 'x');
  assert.deepEqual(await s.server.sendBack(s.carol, r.id, r.revision, 'x'), E('state_changed'));
  const w = await s.firstApproved();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.sendBack(s.carol, w.id, 99, ''), E('state_changed'));
});

// furumo: 差し戻す.内容が変わった一次承認済みの申請は差し戻せない #628a57
test('二次承認者が古い版で差し戻すと「内容が変更済み」。コメントより版を先に返す', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.sendBack(s.carol, f.id, f.revision + 1, ''), E('content_changed'));
});

// furumo: 差し戻す.一次承認済みの申請を二次承認者が差し戻す #04f4c7
test('一次承認済みの申請を、二次承認者がコメントを付けて差し戻すと差し戻しになる。もう1度申請すると申請中に戻る', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  const r = await s.server.sendBack(s.carol, f.id, f.revision, 'あ'.repeat(200));
  assert.deepEqual(r.ok && r.value, { ...f, status: 'returned', comment: 'あ'.repeat(200) });
  const again = await s.server.submit(s.alice, f.id, s.rid());
  assert.equal(again.ok && again.value.status, 'submitted');
  // 申請中に戻ったら、二次承認者には見せない。一次承認者からやり直す
  assert.deepEqual(await s.server.getExpense(s.carol, f.id), E('forbidden'));
  const r2 = await s.server.approve(s.bob, f.id, f.revision);
  assert.equal(r2.ok && r2.value.status, 'first_approved');
});

// furumo: 差し戻す.二次承認者もコメントが範囲外だと差し戻せない #3486ec
test('二次承認者も、コメントが0文字か201文字だと「コメントが範囲外」', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.sendBack(s.carol, f.id, f.revision, ''), E('invalid_comment'));
  assert.deepEqual(await s.server.sendBack(s.carol, f.id, f.revision, 'あ'.repeat(201)), E('invalid_comment'));
});

// furumo: 差し戻す.一次承認者で二次承認者の人も下書きは差し戻せない #72e2e5
test('一次承認者で二次承認者でもある人も、下書きは差し戻せない（「権限なし」）', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const d = await s.draft();
  assert.deepEqual(await s.server.sendBack(s.bob, d.id, 1, 'x'), E('forbidden'));
});

// furumo: 差し戻す.一次承認者で二次承認者の人も終わった申請は差し戻せない #4cc1a2
test('一次承認者で二次承認者でもある人も、承認済みの申請は差し戻せない（「状態が変更済み」）', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const a = await s.submitted();
  await s.server.approve(s.bob, a.id, 1);
  assert.deepEqual(await s.server.sendBack(s.bob, a.id, 1, 'x'), E('state_changed'));
});

// furumo: 差し戻す.一次承認者で二次承認者の人も内容が変わった申請は差し戻せない #696b85
test('一次承認者で二次承認者でもある人が、古い版で差し戻すと「内容が変更済み」', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 2, 'x'), E('content_changed'));
  await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 2, 'x'), E('content_changed'));
});

// furumo: 差し戻す.一次承認者で二次承認者の人が差し戻す #02e49a
test('一次承認者で二次承認者でもある人は、申請中と一次承認済みの申請を差し戻せる', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  const r1 = await s.server.sendBack(s.bob, e.id, 1, 'x');
  assert.equal(r1.ok && r1.value.status, 'returned');
  const f = await s.submitted({ amount: 50000 });
  await s.server.approve(s.bob, f.id, 1);
  const r2 = await s.server.sendBack(s.bob, f.id, 1, 'y');
  assert.deepEqual(r2.ok && r2.value, { ...f, status: 'returned', comment: 'y' });
});

// furumo: 差し戻す.一次承認者で二次承認者の人もコメントが範囲外だと差し戻せない #603f34
test('一次承認者で二次承認者でもある人も、コメントが範囲外だと差し戻せない', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'bob');
  const e = await s.submitted({ amount: 50000 });
  await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(await s.server.sendBack(s.bob, e.id, 1, ''), E('invalid_comment'));
});

// ---- 申請を見る ----

// furumo: 申請を見る.ログインの期限が切れていると見られない #e9d562
test('ログインの期限が切れていると見られない', async () => {
  const s = await setup();
  const e = await s.draft();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.getExpense(s.alice, e.id), E('unauthenticated'));
});

// furumo: 申請を見る.無い申請は見られない #f2f889
test('無い申請は見られない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.getExpense(s.carol, 'alice/1'), E('not_found'));
  assert.deepEqual(await s.server.getExpense(s.carol, ''), E('not_found'));
});

// furumo: 申請を見る.申請者が自分の申請を見る #75f0d5
test('申請者は、下書きも含めて自分の申請を見られる', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.getExpense(s.alice, d.id), { ok: true, value: d });
});

// furumo: 申請を見る.承認者は下書きを見られない #5c17a6
test('承認者は下書きを見られない', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.getExpense(s.bob, d.id), E('forbidden'));
});

// furumo: 申請を見る.承認者が申請を見る #7424e8
test('いまの承認者は、下書きでない申請を見られる', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.getExpense(s.bob, e.id), { ok: true, value: e });
  await s.server.withdraw(s.alice, e.id);
  assert.equal((await s.server.getExpense(s.bob, e.id)).ok, true);
});

// furumo: 申請を見る.ほかの人は申請を見られない #60d552
test('申請者でも、いまの承認者でもない利用者には「権限なし」。前の承認者も見られない', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.getExpense(s.carol, e.id), E('forbidden'));
  await s.server.setApprover('alice', 'carol');
  assert.deepEqual(await s.server.getExpense(s.bob, e.id), E('forbidden'));
});

// furumo: 申請を見る.二次承認者は一次承認済みの前の申請を見られない #79b79e
test('二次承認者には、下書きと申請中の申請は「権限なし」', async () => {
  const s = await setup();
  await s.server.setApprover('bob', 'carol');
  const d = await s.draft({ amount: 50000 });
  assert.deepEqual(await s.server.getExpense(s.carol, d.id), E('forbidden'));
  const e = await s.submitted({ amount: 50000 });
  assert.deepEqual(await s.server.getExpense(s.carol, e.id), E('forbidden'));
});

// furumo: 申請を見る.二次承認者が申請を見る #fad4d5
test('二次承認者は、一次承認済みと、そのあとの状態（承認済み、差し戻し、取り下げ）の申請を見られる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.getExpense(s.carol, f.id), { ok: true, value: f });
  // 一次承認者も、一次承認済みの申請を見られる
  assert.deepEqual(await s.server.getExpense(s.bob, f.id), { ok: true, value: f });
  await s.server.approve(s.carol, f.id, f.revision);
  assert.equal((await s.server.getExpense(s.carol, f.id)).ok, true);
  const r = await s.firstApproved();
  await s.server.sendBack(s.carol, r.id, r.revision, 'x');
  assert.equal((await s.server.getExpense(s.carol, r.id)).ok, true);
  const w = await s.firstApproved();
  await s.server.withdraw(s.alice, w.id);
  assert.equal((await s.server.getExpense(s.carol, w.id)).ok, true);
});
