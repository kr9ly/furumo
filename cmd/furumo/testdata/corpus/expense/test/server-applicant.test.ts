import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setup, MIN, NOW } from '../testlib/helpers.ts';

const E = (error: string) => ({ ok: false, error });
const long = (n: number) => 'あ'.repeat(n);

// ---- 下書きを作る ----

// furumo: 下書きを作る.ログインの期限が切れていると下書きを作れない #c19075
test('ログインの期限が切れていると下書きを作れない（入力が不正でも、ログイン期限切れを先に返す）', async () => {
  const s = await setup();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ amount: 0 })), E('unauthenticated'));
});

// furumo: 下書きを作る.同じ依頼をもう1度送ると同じ下書きを返す #f4abeb
test('同じ requestId でもう1度呼ぶと、何も変えずに同じ下書きを返す。失敗した requestId は使える', async () => {
  const s = await setup();
  const first = await s.server.createDraft(s.alice, 'r1', s.input());
  const again = await s.server.createDraft(s.alice, 'r1', s.input({ amount: 9 }));
  assert.deepEqual(again, first);
  const mine = await s.server.listMine(s.alice);
  assert.equal(mine.ok && mine.value.length, 1);
  assert.deepEqual(await s.server.createDraft(s.alice, 'r2', s.input({ amount: 0 })), E('invalid_amount'));
  const ok = await s.server.createDraft(s.alice, 'r2', s.input());
  assert.equal(ok.ok, true);
  // ほかの利用者の同じ requestId は別のもの
  const other = await s.server.createDraft(s.carol, 'r1', s.input());
  assert.equal(other.ok && other.value.applicantId, 'carol');
});

test('同じ requestId の呼び出しが同時に2回届いても、下書きは1つ', async () => {
  const s = await setup();
  const [a, b] = await Promise.all([
    s.server.createDraft(s.alice, 'same', s.input()),
    s.server.createDraft(s.alice, 'same', s.input()),
  ]);
  assert.deepEqual(a, b);
  const mine = await s.server.listMine(s.alice);
  assert.equal(mine.ok && mine.value.length, 1);
});

// furumo: 下書きを作る.下書きを作る #d0c651
test('下書きを作る。版は1、状態は下書き、コメントは null', async () => {
  const s = await setup();
  const r = await s.server.createDraft(s.alice, s.rid(), s.input({ amount: 100000, description: long(200), usedOn: '2027-01-15' }));
  assert.equal(r.ok, true);
  if (!r.ok) return;
  assert.equal(r.value.applicantId, 'alice');
  assert.equal(r.value.status, 'draft');
  assert.equal(r.value.revision, 1);
  assert.equal(r.value.comment, null);
  assert.equal(r.value.amount, 100000);
  const r1 = await s.server.createDraft(s.alice, s.rid(), s.input({ amount: 1, description: 'a' }));
  assert.equal(r1.ok, true);
});

// furumo: 下書きを作る.金額が範囲外だと下書きを作れない #90d10a
test('金額が0以下、100001以上、整数でないと「金額が範囲外」', async () => {
  const s = await setup();
  for (const amount of [0, -1, 100001, 1.5, NaN]) {
    assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ amount })), E('invalid_amount'), String(amount));
  }
  // 金額と説明と利用日が全部おかしければ、金額を先に返す
  assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ amount: 0, description: '', usedOn: 'x' })), E('invalid_amount'));
});

// furumo: 下書きを作る.説明が範囲外だと下書きを作れない #5c82fc
test('説明が0文字か201文字だと「説明が範囲外」。利用日より先に返す', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ description: '' })), E('invalid_description'));
  assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ description: long(201) })), E('invalid_description'));
  assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ description: '', usedOn: 'x' })), E('invalid_description'));
});

// furumo: 下書きを作る.利用日が不正だと下書きを作れない #654079
test('利用日が実在しないか、形が違うか、日本時間の今日より後だと「利用日が不正」', async () => {
  const s = await setup();
  for (const usedOn of ['2027-02-30', '2027-1-10', '20270110', '2027-13-01', '', '2027-01-16']) {
    assert.deepEqual(await s.server.createDraft(s.alice, s.rid(), s.input({ usedOn })), E('invalid_date'), usedOn);
  }
  // 日本時間では1月16日0時0分。UTCではまだ1月15日。
  s.clock.t = Date.parse('2027-01-15T15:00:00Z');
  const t1 = await s.tok('alice');
  assert.equal((await s.server.createDraft(t1, s.rid(), s.input({ usedOn: '2027-01-16' }))).ok, true);
  s.clock.t = Date.parse('2027-01-15T14:59:59.999Z');
  const t2 = await s.tok('alice');
  assert.deepEqual(await s.server.createDraft(t2, s.rid(), s.input({ usedOn: '2027-01-16' })), E('invalid_date'));
  // うるう年
  assert.equal((await s.server.createDraft(t2, s.rid(), s.input({ usedOn: '2024-02-29' }))).ok, true);
  assert.deepEqual(await s.server.createDraft(t2, s.rid(), s.input({ usedOn: '2025-02-29' })), E('invalid_date'));
});

// ---- 申請を変える ----

// furumo: 申請を変える.ログインの期限が切れていると変えられない #95d125
test('ログインの期限が切れていると変えられない', async () => {
  const s = await setup();
  const d = await s.draft();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.updateExpense(s.alice, d.id, 1, s.input()), E('unauthenticated'));
});

// furumo: 申請を変える.無い申請は変えられない #d6bc6d
test('無い申請と、削除した下書きは変えられない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.updateExpense(s.alice, 'alice/99', 1, s.input()), E('not_found'));
  assert.deepEqual(await s.server.updateExpense(s.alice, 'nothing', 1, s.input()), E('not_found'));
  const d = await s.draft();
  await s.server.deleteDraft(s.alice, d.id);
  assert.deepEqual(await s.server.updateExpense(s.alice, d.id, 1, s.input({ amount: 0 })), E('not_found'));
});

// furumo: 申請を変える.申請者でないと変えられない #38af3e
test('申請者でないと変えられない（承認者も）', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.updateExpense(s.bob, e.id, 99, s.input({ amount: 0 })), E('forbidden'));
  assert.deepEqual(await s.server.updateExpense(s.carol, e.id, 1, s.input()), E('forbidden'));
});

// furumo: 申請を変える.一次承認済みか承認済みか取り下げの申請は変えられない #af6b6f
test('一次承認済みか承認済みか取り下げの申請は「状態が変更済み」。版が違っても状態を先に返す', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.updateExpense(s.alice, f.id, f.revision, s.input()), E('state_changed'));
  assert.deepEqual(await s.server.updateExpense(s.alice, f.id, 99, s.input()), E('state_changed'));
  const a = await s.submitted();
  await s.server.approve(s.bob, a.id, a.revision);
  assert.deepEqual(await s.server.updateExpense(s.alice, a.id, 99, s.input()), E('state_changed'));
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.updateExpense(s.alice, w.id, 1, s.input()), E('state_changed'));
});

// furumo: 申請を変える.版が違うと下書きを変えられない #8d5766
test('版が違うと下書きを変えられない。入力が不正でも版を先に返す', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.updateExpense(s.alice, d.id, 2, s.input({ amount: 0 })), E('content_changed'));
});

// furumo: 申請を変える.下書きか差し戻しの内容を変える #60158b
test('下書きと差し戻しの内容を変えると、版が1増え、状態とコメントはそのまま', async () => {
  const s = await setup();
  const d = await s.draft();
  const r = await s.server.updateExpense(s.alice, d.id, 1, s.input({ amount: 7000, description: '宿泊', usedOn: '2027-01-11' }));
  assert.deepEqual(r.ok && r.value, { ...d, amount: 7000, description: '宿泊', usedOn: '2027-01-11', revision: 2 });
  const e = await s.submitted();
  await s.server.sendBack(s.bob, e.id, e.revision, '領収書');
  const r2 = await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 6000 }));
  assert.equal(r2.ok && r2.value.status, 'returned');
  assert.equal(r2.ok && r2.value.comment, '領収書');
  assert.equal(r2.ok && r2.value.revision, 2);
  // 差し戻しの変更では、月の上限を確かめない
  const r3 = await s.server.updateExpense(s.alice, e.id, 2, s.input({ amount: 100000 }));
  assert.equal(r3.ok, true);
});

// furumo: 申請を変える.金額が範囲外だと変えられない #599848
test('変えるときも金額が範囲外なら「金額が範囲外」', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.updateExpense(s.alice, d.id, 1, s.input({ amount: 100001 })), E('invalid_amount'));
});

// furumo: 申請を変える.説明が範囲外だと変えられない #d67258
test('変えるときも説明が範囲外なら「説明が範囲外」', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.updateExpense(s.alice, d.id, 1, s.input({ description: long(201) })), E('invalid_description'));
});

// furumo: 申請を変える.利用日が不正だと変えられない #afca68
test('変えるときも利用日が不正なら「利用日が不正」', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.updateExpense(s.alice, d.id, 1, s.input({ usedOn: '2027-04-31' })), E('invalid_date'));
});

// furumo: 申請を変える.版が違うと申請中の申請を変えられない #0a9657
test('版が違うと申請中の申請を変えられない', async () => {
  const s = await setup();
  const e = await s.submitted();
  await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 10 }));
  assert.deepEqual(await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 20 })), E('content_changed'));
});

// furumo: 申請を変える.申請中の申請の内容を変える #f8425d
test('申請中の申請を変えると申請中のままで版が増え、承認者の見た版は古くなる', async () => {
  const s = await setup();
  const e = await s.submitted({ amount: 200000 / 2 });
  await s.submitted({ amount: 100000 });
  await s.submitted({ amount: 90000 });
  // 合計 290000。e を 100000 から 110000 には変えられないが、自分の金額は除いて数える。
  const r = await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 100000, description: '変更' }));
  assert.equal(r.ok && r.value.status, 'submitted');
  assert.equal(r.ok && r.value.revision, 2);
  assert.deepEqual(await s.server.approve(s.bob, e.id, 1), E('content_changed'));
  // 締め切りは変更では確かめない
  s.clock.t = Date.parse('2027-03-01T00:00:00Z');
  const t = await s.tok('alice');
  assert.equal((await s.server.updateExpense(t, e.id, 2, s.input({ amount: 1 }))).ok, true);
});

// furumo: 申請を変える.月の上限を超える変更はできない #8feab1
test('申請中の申請を変えて、同じ月の合計が300000円を超えると「月の上限超過」。ちょうどなら通る。月を変えたら新しい月で確かめる', async () => {
  const s = await setup(Date.parse('2027-02-03T01:00:00Z'));
  await s.submitted({ amount: 100000 });
  await s.submitted({ amount: 100000 });
  const e = await s.submitted({ amount: 50000 });
  // 1月: 100000 + 100000 + 100000 = 300000 ちょうど
  const r = await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 100000 }));
  assert.deepEqual(r, { ok: true, value: { ...e, amount: 100000, revision: 2 } });
  // 2月: 100000 + 100000 + 50001 = 250001
  await s.submitted({ amount: 100000, usedOn: '2027-02-01' });
  await s.submitted({ amount: 100000, usedOn: '2027-02-02' });
  await s.submitted({ amount: 50001, usedOn: '2027-02-03' });
  assert.deepEqual(await s.server.updateExpense(s.alice, e.id, 2, s.input({ amount: 50000, usedOn: '2027-02-01' })), E('monthly_limit_exceeded'));
  assert.equal((await s.server.updateExpense(s.alice, e.id, 2, s.input({ amount: 49999, usedOn: '2027-02-01' }))).ok, true);
});

test('申請中の変更の上限: ちょうど300000円は通り、300001円は「月の上限超過」', async () => {
  const s = await setup();
  await s.submitted({ amount: 100000 });
  await s.submitted({ amount: 100000 });
  const e = await s.submitted({ amount: 1 });
  assert.equal((await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 100000 }))).ok, true);
  const d = await s.draft({ amount: 1 });
  // 下書きは数えない
  assert.equal((await s.server.updateExpense(s.alice, d.id, 1, s.input({ amount: 2 }))).ok, true);
  await s.server.updateExpense(s.alice, e.id, 2, s.input({ amount: 99999 }));
  const g = await s.submitted({ amount: 1 });
  assert.deepEqual(await s.server.updateExpense(s.alice, g.id, 1, s.input({ amount: 2 })), E('monthly_limit_exceeded'));
});

// furumo: 申請を変える.内容が正しくないと申請中の申請を変えられない #c160ea
test('申請中の申請も、内容が正しくないと変えられない。上限より入力を先に返す', async () => {
  const s = await setup();
  await s.submitted({ amount: 100000 });
  await s.submitted({ amount: 100000 });
  const e = await s.submitted({ amount: 100000 });
  assert.deepEqual(await s.server.updateExpense(s.alice, e.id, 1, s.input({ amount: 100001 })), E('invalid_amount'));
  assert.deepEqual(await s.server.updateExpense(s.alice, e.id, 1, s.input({ description: '' })), E('invalid_description'));
  assert.deepEqual(await s.server.updateExpense(s.alice, e.id, 1, s.input({ usedOn: '2099-01-01' })), E('invalid_date'));
});

// ---- 下書きを削除する ----

// furumo: 下書きを削除する.ログインの期限が切れていると削除できない #0dd796
test('ログインの期限が切れていると削除できない', async () => {
  const s = await setup();
  const d = await s.draft();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.deleteDraft(s.alice, d.id), E('unauthenticated'));
});

// furumo: 下書きを削除する.無い下書きは削除できない #7aae33
test('無い下書きと、削除済みの下書きは削除できない', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.deleteDraft(s.alice, d.id), { ok: true, value: null });
  assert.deepEqual(await s.server.deleteDraft(s.alice, d.id), E('not_found'));
  assert.deepEqual(await s.server.deleteDraft(s.alice, 'x/1'), E('not_found'));
});

// furumo: 下書きを削除する.申請者でないと削除できない #05302d
test('申請者でないと削除できない', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.deleteDraft(s.bob, d.id), E('forbidden'));
  assert.deepEqual(await s.server.deleteDraft(s.carol, d.id), E('forbidden'));
});

// furumo: 下書きを削除する.下書きを削除する #a0dc3d
test('下書きを削除すると、一覧にも出ず、見ることもできない', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.deleteDraft(s.alice, d.id), { ok: true, value: null });
  assert.deepEqual(await s.server.getExpense(s.alice, d.id), E('not_found'));
  const mine = await s.server.listMine(s.alice);
  assert.deepEqual(mine.ok && mine.value, []);
});

// furumo: 下書きを削除する.下書きでない申請は削除できない #2b2747
test('下書きでない申請は削除できない', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.deleteDraft(s.alice, e.id), E('state_changed'));
  await s.server.sendBack(s.bob, e.id, 1, 'x');
  assert.deepEqual(await s.server.deleteDraft(s.alice, e.id), E('state_changed'));
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.deleteDraft(s.alice, f.id), E('state_changed'));
});

// ---- 申請する ----

// furumo: 申請する.ログインの期限が切れていると申請できない #388637
test('ログインの期限が切れていると申請できない', async () => {
  const s = await setup();
  const d = await s.draft();
  s.clock.t += 30 * MIN;
  assert.deepEqual(await s.server.submit(s.alice, d.id, s.rid()), E('unauthenticated'));
});

// furumo: 申請する.同じ依頼をもう1度送ると同じ結果を返す #d0d69f
test('同じ requestId で申請し直すと、何も変えずに1回目と同じ結果を返す', async () => {
  const s = await setup();
  const d = await s.draft();
  const first = await s.server.submit(s.alice, d.id, 'sub-1');
  await s.server.sendBack(s.bob, d.id, 1, '直して');
  const again = await s.server.submit(s.alice, d.id, 'sub-1');
  assert.deepEqual(again, first);
  const now = await s.server.getExpense(s.alice, d.id);
  assert.equal(now.ok && now.value.status, 'returned');
  // 失敗した requestId は、もう1度使える
  const d2 = await s.draft({ usedOn: '2026-11-10' });
  assert.deepEqual(await s.server.submit(s.alice, d2.id, 'sub-2'), E('deadline_passed'));
  await s.server.updateExpense(s.alice, d2.id, 1, s.input());
  assert.equal((await s.server.submit(s.alice, d2.id, 'sub-2')).ok, true);
});

test('同じ requestId の申請が同時に2回届いても、同じ結果を返す', async () => {
  const s = await setup();
  const d = await s.draft();
  const [a, b] = await Promise.all([s.server.submit(s.alice, d.id, 'x'), s.server.submit(s.alice, d.id, 'x')]);
  assert.deepEqual(a, b);
  assert.equal(a.ok, true);
});

// furumo: 申請する.無い申請は申請できない #83de39
test('無い申請は申請できない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.submit(s.alice, 'alice/5', s.rid()), E('not_found'));
});

// furumo: 申請する.申請者でないと申請できない #278b4b
test('申請者でないと申請できない', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.submit(s.bob, d.id, s.rid()), E('forbidden'));
});

// furumo: 申請する.申請中か一次承認済みか承認済みか取り下げの申請は申請できない #e24c01
test('申請中か一次承認済みか承認済みか取り下げの申請は「状態が変更済み」。締め切り後でも状態を先に返す', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  assert.deepEqual(await s.server.submit(s.alice, f.id, s.rid()), E('state_changed'));
  const e = await s.submitted();
  assert.deepEqual(await s.server.submit(s.alice, e.id, s.rid()), E('state_changed'));
  await s.server.approve(s.bob, e.id, 1);
  assert.deepEqual(await s.server.submit(s.alice, e.id, s.rid()), E('state_changed'));
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  s.clock.t = Date.parse('2027-06-01T00:00:00Z');
  const t = await s.tok('alice');
  assert.deepEqual(await s.server.submit(t, w.id, s.rid()), E('state_changed'));
});

// furumo: 申請する.締め切り後は申請できない #a173a2
test('利用日の月の翌月5日の終わり（日本時間）まで申請でき、翌月6日0時0分から「締め切り後」', async () => {
  const s = await setup();
  // 2月5日 23:59:59.999（日本時間）
  s.clock.t = Date.parse('2027-02-05T14:59:59.999Z');
  const t = await s.tok('alice');
  const d = await s.draft({ usedOn: '2027-01-10' }, t);
  const d2 = await s.draft({ usedOn: '2027-01-31' }, t);
  assert.equal((await s.server.submit(t, d.id, s.rid())).ok, true);
  // 2月6日 0:00（日本時間）
  s.clock.t = Date.parse('2027-02-05T15:00:00Z');
  assert.deepEqual(await s.server.submit(t, d2.id, s.rid()), E('deadline_passed'));
  // 締め切り後で上限超過でも、締め切り後を先に返す
});

test('差し戻しをもう1度申請するときも締め切りを確かめる。年をまたぐ締め切り', async () => {
  const s = await setup();
  s.clock.t = Date.parse('2026-12-20T01:00:00Z');
  const t = await s.tok('alice');
  const b = await s.tok('bob');
  const d = await s.server.createDraft(t, s.rid(), s.input({ usedOn: '2026-12-15' }));
  assert.ok(d.ok);
  if (!d.ok) return;
  await s.server.submit(t, d.value.id, s.rid());
  await s.server.sendBack(b, d.value.id, 1, '直して');
  s.clock.t = Date.parse('2027-01-05T14:59:59Z');
  const t2 = await s.tok('alice');
  const d2 = await s.server.createDraft(t2, s.rid(), s.input({ usedOn: '2026-12-01' }));
  s.clock.t = Date.parse('2027-01-05T15:00:00Z');
  assert.deepEqual(await s.server.submit(t2, d.value.id, s.rid()), E('deadline_passed'));
  assert.ok(d2.ok);
});

// furumo: 申請する.下書きか差し戻しの申請を申請する #a85c37
test('下書きと差し戻しを申請すると申請中になる。差し戻しのコメントは残る', async () => {
  const s = await setup();
  const d = await s.draft();
  const r = await s.server.submit(s.alice, d.id, s.rid());
  assert.deepEqual(r.ok && r.value, { ...d, status: 'submitted' });
  await s.server.sendBack(s.bob, d.id, 1, '領収書');
  const r2 = await s.server.submit(s.alice, d.id, s.rid());
  assert.equal(r2.ok && r2.value.status, 'submitted');
  assert.equal(r2.ok && r2.value.comment, '領収書');
  await s.server.sendBack(s.bob, d.id, 1, '日付');
  const g = await s.server.getExpense(s.alice, d.id);
  assert.equal(g.ok && g.value.comment, '日付');
});

test('承認者がいない申請者も申請できる。誰も承認できない', async () => {
  const s = await setup();
  const d = await s.draft({}, s.carol);
  const r = await s.server.submit(s.carol, d.id, s.rid());
  assert.equal(r.ok && r.value.status, 'submitted');
  assert.deepEqual(await s.server.approve(s.bob, d.id, 1), E('forbidden'));
  assert.deepEqual(await s.server.approve(s.carol, d.id, 1), E('forbidden'));
});

// furumo: 申請する.月の上限を超えると申請できない #4062b3
test('同じ月の申請中と承認済みの合計が300000円を超えると「月の上限超過」。ちょうどなら通る', async () => {
  const s = await setup(Date.parse('2027-02-03T01:00:00Z'));
  const a = await s.submitted({ amount: 100000 });
  await s.server.approve(s.bob, a.id, 1);
  await s.submitted({ amount: 100000 });
  // 下書き、差し戻し、取り下げは数えない
  await s.draft({ amount: 100000 });
  const w = await s.submitted({ amount: 50000 });
  await s.server.withdraw(s.alice, w.id);
  const ret = await s.submitted({ amount: 50000 });
  await s.server.sendBack(s.bob, ret.id, 1, 'x');
  // 別の月は数えない
  await s.submitted({ amount: 100000, usedOn: '2027-02-01' });
  const over = await s.draft({ amount: 100000 });
  const ok = await s.draft({ amount: 99999 });
  const one = await s.draft({ amount: 1 });
  assert.equal((await s.server.submit(s.alice, ok.id, s.rid())).ok, true); // 299999
  assert.equal((await s.server.submit(s.alice, one.id, s.rid())).ok, true); // 300000 ちょうど
  assert.deepEqual(await s.server.submit(s.alice, over.id, s.rid()), E('monthly_limit_exceeded'));
  // 差し戻しをもう1度申請するときも確かめる
  assert.deepEqual(await s.server.submit(s.alice, ret.id, s.rid()), E('monthly_limit_exceeded'));
});

test('一次承認済みの申請も、月の上限の合計に数える', async () => {
  const s = await setup();
  await s.firstApproved({ amount: 100000 });
  await s.firstApproved({ amount: 100000 });
  await s.submitted({ amount: 50000 });
  const ok = await s.draft({ amount: 50000 });
  const over = await s.draft({ amount: 1 });
  assert.equal((await s.server.submit(s.alice, ok.id, s.rid())).ok, true); // 300000 ちょうど
  assert.deepEqual(await s.server.submit(s.alice, over.id, s.rid()), E('monthly_limit_exceeded'));
  // 申請中の申請を変えるときも数える
  const mine = await s.server.listMine(s.alice);
  const sub = mine.ok ? mine.value.find((e) => e.status === 'submitted' && e.amount === 50000)! : null!;
  assert.deepEqual(await s.server.updateExpense(s.alice, sub.id, sub.revision, s.input({ amount: 50001 })), E('monthly_limit_exceeded'));
});

test('同じ申請者の2つの申請が同時に届いても、月の上限を超えない', async () => {
  const s = await setup();
  await s.submitted({ amount: 100000 });
  await s.submitted({ amount: 100000 });
  const a = await s.draft({ amount: 100000 });
  const b = await s.draft({ amount: 100000 });
  const results = await Promise.all([s.server.submit(s.alice, a.id, s.rid()), s.server.submit(s.alice, b.id, s.rid())]);
  assert.equal(results.filter((r) => r.ok).length, 1);
  assert.deepEqual(results.find((r) => !r.ok), E('monthly_limit_exceeded'));
});

// ---- 取り下げる ----

// furumo: 取り下げる.ログインの期限が切れていると取り下げられない #e7566f
test('ログインの期限が切れていると取り下げられない', async () => {
  const s = await setup();
  const e = await s.submitted();
  s.clock.t = NOW + 30 * MIN;
  assert.deepEqual(await s.server.withdraw(s.alice, e.id), E('unauthenticated'));
});

// furumo: 取り下げる.無い申請は取り下げられない #c33f48
test('無い申請は取り下げられない', async () => {
  const s = await setup();
  assert.deepEqual(await s.server.withdraw(s.alice, 'alice/1'), E('not_found'));
});

// furumo: 取り下げる.申請者でないと取り下げられない #5caf08
test('申請者でないと取り下げられない', async () => {
  const s = await setup();
  const e = await s.submitted();
  assert.deepEqual(await s.server.withdraw(s.bob, e.id), E('forbidden'));
});

// furumo: 取り下げる.申請中の申請を取り下げる #aed609
test('申請中の申請を取り下げる', async () => {
  const s = await setup();
  const e = await s.submitted();
  const r = await s.server.withdraw(s.alice, e.id);
  assert.deepEqual(r.ok && r.value, { ...e, status: 'withdrawn' });
});

// furumo: 取り下げる.一次承認済みの申請を取り下げる #7328c3
test('一次承認済みの申請を取り下げる', async () => {
  const s = await setup();
  const f = await s.firstApproved();
  const r = await s.server.withdraw(s.alice, f.id);
  assert.deepEqual(r.ok && r.value, { ...f, status: 'withdrawn' });
  // 取り下げたあとは、二次承認者も承認できない
  assert.deepEqual(await s.server.approve(s.carol, f.id, f.revision), E('state_changed'));
});

// furumo: 取り下げる.申請中でも一次承認済みでもない申請は取り下げられない #392e6e
test('申請中でも一次承認済みでもない申請（下書き、承認済み、差し戻し、取り下げ）は「状態が変更済み」', async () => {
  const s = await setup();
  const d = await s.draft();
  assert.deepEqual(await s.server.withdraw(s.alice, d.id), E('state_changed'));
  const a = await s.submitted();
  await s.server.approve(s.bob, a.id, 1);
  assert.deepEqual(await s.server.withdraw(s.alice, a.id), E('state_changed'));
  const r = await s.submitted();
  await s.server.sendBack(s.bob, r.id, 1, 'x');
  assert.deepEqual(await s.server.withdraw(s.alice, r.id), E('state_changed'));
  const w = await s.submitted();
  await s.server.withdraw(s.alice, w.id);
  assert.deepEqual(await s.server.withdraw(s.alice, w.id), E('state_changed'));
});
