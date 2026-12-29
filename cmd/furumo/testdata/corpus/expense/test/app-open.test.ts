// 変更3: 一覧の画面で、下書きと差し戻しの申請を開いて直す
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { appSetup } from '../testlib/fake-client.ts';
import { MIN } from '../testlib/helpers.ts';

const emptyForm = { amount: '', description: '', usedOn: '' };

// alice の下書きを1つ作ってからログインし、一覧の画面にいる状態にする。
async function withDraft(o: Partial<{ amount: number; description: string; usedOn: string }> = {}) {
  const t = await appSetup();
  const d = await t.draft(o);
  await t.app.login('alice');
  return { ...t, d };
}

// 一覧の画面で、下書きを開いた状態にする。
async function openedDraft(o: Partial<{ amount: number; description: string; usedOn: string }> = {}) {
  const t = await withDraft(o);
  t.app.openExisting(t.d.id);
  return t;
}

async function serverExpense(t: Awaited<ReturnType<typeof appSetup>>, id: string) {
  const r = await t.server.getExpense(await t.tok('alice'), id);
  if (!r.ok) throw new Error('get failed: ' + r.error);
  return r.value;
}

// ---- 申請を開く ----

// furumo: 申請を開く.下書きか差し戻しの申請を開く #f659a4
test('openExisting で下書きを開くと、入力欄に内容が入り、editing に id と null のコメントが入る', async () => {
  const t = await withDraft({ amount: 1234, description: '会議費', usedOn: '2027-01-05' });
  t.app.openExisting(t.d.id);
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.deepEqual(st.form, { amount: '1234', description: '会議費', usedOn: '2027-01-05' });
  assert.deepEqual(st.editing, { id: t.d.id, comment: null });
  assert.equal(st.busy, false);
});

test('openExisting で差し戻しの申請を開くと、editing に差し戻しのコメントが入る', async () => {
  const t = await appSetup();
  const e = await t.submitted({ amount: 2000 });
  const r = await t.server.sendBack(t.bob, e.id, e.revision, '領収書を付けてください');
  assert.ok(r.ok);
  await t.app.login('alice');
  t.app.openExisting(e.id);
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.deepEqual(st.form, { amount: '2000', description: '交通費', usedOn: '2027-01-10' });
  assert.deepEqual(st.editing, { id: e.id, comment: '領収書を付けてください' });
});

test('差し戻しの申請を開いて直すと、内容を変えてもう1度申請する', async () => {
  const t = await appSetup();
  const e = await t.submitted({ amount: 2000 });
  await t.server.sendBack(t.bob, e.id, e.revision, '金額が違います');
  await t.app.login('alice');
  t.app.openExisting(e.id);
  t.app.input('amount', '2100');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.editing, null);
  assert.equal(t.count('createDraft'), 0);
  const x = await serverExpense(t, e.id);
  assert.equal(x.status, 'submitted');
  assert.equal(x.amount, 2100);
});

// furumo: 申請を開く.開けない申請を選んでも何もしない #1405f1
test('一覧に無い id と、下書きでも差し戻しでもない申請の id には、何もしない', async () => {
  const t = await appSetup();
  const s = await t.submitted();
  const d = await t.draft();
  await t.server.deleteDraft(t.alice, d.id);
  const bobs = await t.draft({}, t.bob);
  await t.app.login('alice');
  const before = t.app.state();
  for (const id of [s.id, d.id, bobs.id, 'no-such-id']) {
    t.app.openExisting(id);
    assert.deepEqual(t.app.state(), before, id);
  }
  // 承認済み、取り下げも開かない
  const a = await t.submitted();
  await t.server.approve(t.bob, a.id, a.revision);
  const w = await t.submitted();
  await t.server.withdraw(t.alice, w.id);
  await t.app.back(); // 一覧の画面のままなので何もしない
  t.app.openForm();
  await t.app.back();
  const st = t.app.state();
  t.app.openExisting(a.id);
  t.app.openExisting(w.id);
  assert.deepEqual(t.app.state(), st);
});

// furumo: 申請を開く.一覧を読み込むあいだは申請を開かない #286235
test('一覧を読み込むあいだは openExisting を呼んでも何もしない', async () => {
  const t = await withDraft();
  t.app.openForm();
  t.hold('listMine');
  const p = t.app.back();
  await t.waitHeld('listMine');
  t.app.openExisting(t.d.id);
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().editing, null);
  t.release('listMine');
  await p;
});

test('入力の画面では openExisting を呼んでも何もしない', async () => {
  const t = await withDraft();
  t.app.openForm();
  t.app.openExisting(t.d.id);
  assert.equal(t.app.state().editing, null);
  assert.deepEqual(t.app.state().form, emptyForm);
});

test('openForm で開いた入力の画面では editing は null', async () => {
  const t = await openedDraft();
  await t.app.back();
  t.app.openForm();
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.app.state().editing, null);
  assert.deepEqual(t.app.state().form, emptyForm);
});

test('openExisting は message を消さない（9節で消すのは pressSubmit、pressRetry、openForm、back）', async () => {
  const t = await appSetup();
  const d = await t.draft();
  t.drop('listMine', 'lost-before');
  await t.app.login('alice');
  assert.equal(t.app.state().message, 'result_unknown');
  // 前に読み込んだ一覧が空なので、読み込み直してから開く
  t.app.openForm();
  await t.app.back();
  t.drop('listMine', 'lost-before');
  t.app.openForm();
  await t.app.back();
  assert.equal(t.app.state().message, 'result_unknown');
  t.app.openExisting(d.id);
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.app.state().message, 'result_unknown');
});

// ---- 開いた申請を申請する ----

// furumo: 申請する.開いた申請を変えて申請する #41f407
test('開いた申請の入力欄を変えて pressSubmit を呼ぶと、新しい下書きを作らず、内容を変えてから申請する', async () => {
  const t = await openedDraft();
  t.app.input('description', '交通費（往復）');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.deepEqual(st.form, emptyForm);
  assert.equal(st.editing, null);
  assert.equal(st.message, null);
  assert.equal(t.count('createDraft'), 0);
  assert.deepEqual(t.callsOf('updateExpense')[0].args.slice(1), [t.d.id, 1, { amount: 5000, description: '交通費（往復）', usedOn: '2027-01-10' }]);
  assert.equal(st.list.length, 1);
  assert.equal(st.list[0].status, 'submitted');
  assert.equal(st.list[0].description, '交通費（往復）');
  assert.equal(st.list[0].revision, 2);
});

// furumo: 申請する.開いた申請を変えずに申請する #76845b
test('開いた申請の入力欄が同じなら、内容を変えずにそのまま申請する', async () => {
  const t = await openedDraft();
  t.app.input('amount', '05000'); // 数としては同じ
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('updateExpense'), 0);
  assert.equal(t.count('createDraft'), 0);
  assert.equal(t.callsOf('submit')[0].args[1], t.d.id);
  assert.equal(t.app.state().list[0].status, 'submitted');
  assert.equal(t.app.state().list[0].revision, 1);
});

test('開いた申請でも、金額の欄が整数の文字でなければサーバーを呼ばない', async () => {
  const t = await openedDraft();
  t.app.input('amount', '1.5');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_amount');
  assert.equal(t.count('updateExpense') + t.count('submit') + t.count('getExpense'), 0);
  assert.deepEqual(t.app.state().editing, { id: t.d.id, comment: null });
});

// furumo: 申請する.開いた申請を変えたあと申請できる状態でなければ一覧に戻る #5ef86c
test('内容を変えたあとの申請が「状態が変更済み」なら、表示して一覧の画面に移り、読み込み直す', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.hold('submit');
  const p = t.app.pressSubmit();
  await t.waitHeld('submit');
  // ほかの端末で申請していた
  await t.server.submit(await t.tok('alice'), t.d.id, 'other-device');
  t.release('submit');
  await p;
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.message, 'state_changed');
  assert.deepEqual(st.form, emptyForm);
  assert.equal(st.editing, null);
  assert.equal(st.list[0].status, 'submitted');
  assert.equal(t.count('listMine'), 2);
});

test('内容を変えたあとの申請が「該当する申請なし」なら、表示して一覧の画面に移る', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.hold('submit');
  const p = t.app.pressSubmit();
  await t.waitHeld('submit');
  await t.server.deleteDraft(await t.tok('alice'), t.d.id);
  t.release('submit');
  await p;
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, 'not_found');
  assert.equal(t.app.state().editing, null);
  assert.equal(t.app.state().list.length, 0);
});

// furumo: 申請する.開いた申請を変えたあとの申請が失敗する #94e706
test('内容を変えたあとの申請がエラーなら入力の画面にとどまる。そのまま押すと、変えずに申請する', async () => {
  const t = await openedDraft({ usedOn: '2026-12-01' });
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  let st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.equal(st.message, 'deadline_passed');
  assert.equal(st.form.amount, '6000');
  assert.deepEqual(st.editing, { id: t.d.id, comment: null });
  assert.equal(t.count('updateExpense'), 1);
  // 入力欄は、サーバーで変えたあとの内容と同じなので、もう1度は変えない
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'deadline_passed');
  assert.equal(t.count('updateExpense'), 1);
  assert.equal(t.count('submit'), 2);
  // 利用日を直すと、変えてから申請する（revision は 2 → 3）
  t.app.input('usedOn', '2027-01-10');
  await t.app.pressSubmit();
  st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(t.callsOf('updateExpense')[1].args[2], 2);
  assert.equal(st.list[0].revision, 3);
  assert.equal(st.list[0].status, 'submitted');
});

test('内容を変えたあとの申請の応答が届かないと result_unknown', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.drop('submit', 'lost-before');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().screen, 'form');
  t.app.input('amount', '7000');
  assert.equal(t.app.state().form.amount, '6000');
});

// furumo: 申請する.ほかの端末で内容を変えていると入力の画面にとどまる #b7f4b9
test('サーバーが「内容が変更済み」を返すと、表示して入力の画面にとどまり、入力欄の値を残す', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.equal(st.message, 'content_changed');
  assert.deepEqual(st.form, { amount: '6000', description: '交通費', usedOn: '2027-01-10' });
  assert.deepEqual(st.editing, { id: t.d.id, comment: null });
  assert.equal(t.count('submit'), 0);
});

// furumo: 申請する.版を読み直して変えてから申請する #764c9b
test('「内容が変更済み」のあとで pressSubmit を呼ぶと、いまの revision を読み直してから、入力欄の内容で変えて申請する', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'content_changed');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.message, null);
  assert.equal(st.editing, null);
  assert.equal(t.count('getExpense'), 1);
  const ups = t.callsOf('updateExpense');
  assert.equal(ups.length, 2);
  assert.equal(ups[1].args[2], 2);
  assert.deepEqual(ups[1].args[3], { amount: 6000, description: '交通費', usedOn: '2027-01-10' });
  const x = await serverExpense(t, t.d.id);
  assert.equal(x.status, 'submitted');
  assert.equal(x.amount, 6000);
  assert.equal(x.revision, 3);
});

test('読み直した内容が入力欄と同じでも、入力欄の内容で変えてから申請する', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 6000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'content_changed');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('updateExpense'), 2);
});

// furumo: 申請する.版を読み直したあとの変更が失敗する #f986e5
test('読み直したあとの変更がエラーなら、入力の画面にとどまる。次は読み直さずに変える', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '100001');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'content_changed');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_amount');
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.count('getExpense'), 1);
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('getExpense'), 1);
  assert.equal(t.callsOf('updateExpense')[2].args[2], 2);
});

// furumo: 申請する.読み直した申請が下書きでも差し戻しでもなければ一覧に戻る #0cc7bd
test('読み直した申請が申請中になっていたら、内容を変えずに「状態が変更済み」を表示して一覧の画面に移る', async () => {
  const t = await openedDraft();
  const alice = await t.tok('alice');
  await t.server.updateExpense(alice, t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  await t.server.submit(alice, t.d.id, 'other-device');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.message, 'state_changed');
  assert.equal(st.editing, null);
  assert.deepEqual(st.form, emptyForm);
  assert.equal(t.count('updateExpense'), 1);
  const x = await serverExpense(t, t.d.id);
  assert.equal(x.amount, 8000);
  assert.equal(x.status, 'submitted');
});

// furumo: 申請する.読み直す申請が削除されていると一覧に戻る #9238db
test('読み直す申請が削除されていたら、「該当する申請なし」を表示して一覧の画面に移る', async () => {
  const t = await openedDraft();
  const alice = await t.tok('alice');
  await t.server.updateExpense(alice, t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  await t.server.deleteDraft(alice, t.d.id);
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, 'not_found');
  assert.equal(t.app.state().editing, null);
  assert.equal(t.app.state().list.length, 0);
});

// furumo: 申請する.読み直せないと入力の画面にとどまる #81e09e
test('読み直すときにログインの期限が切れると、ログインし直して入力の画面に戻り、続けて読み直して申請できる', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'unauthenticated');
  await t.app.login('alice');
  let st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.deepEqual(st.editing, { id: t.d.id, comment: null });
  assert.equal(st.form.amount, '6000');
  await t.app.pressSubmit();
  st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(t.count('getExpense'), 2);
  assert.equal((await serverExpense(t, t.d.id)).amount, 6000);
});

// furumo: 申請する.読み直す応答が届かない #007394
test('読み直す応答が届かないと result_unknown で入力の画面にとどまる', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  t.drop('getExpense', 'lost-before');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.app.state().busy, false);
});

// furumo: 申請する.ほかの端末で申請か削除していると一覧に戻る #aee413
test('内容を変えるときに「状態が変更済み」なら、表示して一覧の画面に移り、入力欄を空にする', async () => {
  const t = await appSetup();
  const e = await t.submitted();
  await t.server.sendBack(t.bob, e.id, e.revision, '直して');
  await t.app.login('alice');
  t.app.openExisting(e.id);
  // ほかの端末で申請し、承認された
  const alice = await t.tok('alice');
  await t.server.submit(alice, e.id, 'other-device');
  await t.server.approve(t.bob, e.id, e.revision);
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.message, 'state_changed');
  assert.deepEqual(st.form, emptyForm);
  assert.equal(st.editing, null);
  assert.equal(st.list[0].status, 'approved');
});

test('内容を変えるときに「該当する申請なし」なら、表示して一覧の画面に移る', async () => {
  const t = await openedDraft();
  await t.server.deleteDraft(await t.tok('alice'), t.d.id);
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, 'not_found');
  assert.equal(t.app.state().editing, null);
  assert.equal(t.count('listMine'), 2);
});

// furumo: 申請する.開いた申請を変えるときにログインの期限が切れる #22e267
test('開いた申請を変えるときにログインの期限が切れると、ログインし直したあと入力の画面に戻り、editing が残っている', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  await t.app.login('alice');
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.deepEqual(st.editing, { id: t.d.id, comment: null });
  assert.equal(st.form.amount, '6000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('createDraft'), 0);
  assert.equal((await serverExpense(t, t.d.id)).amount, 6000);
});

// furumo: 申請する.開いた申請を変えられないと入力の画面にとどまる #526dec
test('開いた申請を変えられないと、入力の画面にとどまってエラーを表示する', async () => {
  const t = await openedDraft();
  t.app.input('amount', '100001');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.app.state().message, 'invalid_amount');
  assert.equal(t.app.state().form.amount, '100001');
  t.app.input('amount', '1');
  t.app.input('description', '');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_description');
  assert.deepEqual(t.app.state().editing, { id: t.d.id, comment: null });
  assert.equal(t.count('submit'), 0);
});

// furumo: 申請する.開いた申請を変える応答が届かない #bf2c1b
test('開いた申請を変える応答が届かないと result_unknown。back で一覧に戻り、申請は残る', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.drop('updateExpense', 'lost-after');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().screen, 'form');
  await t.app.back();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.editing, null);
  assert.equal(st.list.length, 1);
  assert.equal(st.list[0].status, 'draft');
  assert.equal(st.list[0].amount, 6000);
});

// furumo: 申請する.開いた申請が申請できる状態でなければ一覧に戻る #3d92f9
test('変えずに申請して「状態が変更済み」か「該当する申請なし」なら、表示して一覧の画面に移る', async () => {
  const t = await appSetup();
  const d1 = await t.draft();
  const d2 = await t.draft();
  await t.app.login('alice');
  const alice = await t.tok('alice');
  t.app.openExisting(d1.id);
  await t.server.submit(alice, d1.id, 'other-1');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, 'state_changed');
  assert.equal(t.app.state().editing, null);
  t.app.openExisting(d2.id);
  await t.server.deleteDraft(alice, d2.id);
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, 'not_found');
  assert.deepEqual(t.app.state().form, emptyForm);
  assert.equal(t.count('updateExpense'), 0);
});

// furumo: 申請する.開いた申請の申請がエラーになると入力の画面にとどまる #a42461
test('変えずに申請してエラーなら、入力の画面にとどまってエラーを表示する', async () => {
  const t = await openedDraft({ usedOn: '2026-12-01' });
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.equal(st.message, 'deadline_passed');
  assert.deepEqual(st.form, { amount: '5000', description: '交通費', usedOn: '2026-12-01' });
  assert.deepEqual(st.editing, { id: t.d.id, comment: null });
  assert.equal(t.count('updateExpense'), 0);
});

test('変えずに申請するときにログインの期限が切れると、ログインし直して入力の画面に戻る', async () => {
  const t = await openedDraft();
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  await t.app.login('alice');
  assert.equal(t.app.state().screen, 'form');
  assert.deepEqual(t.app.state().editing, { id: t.d.id, comment: null });
});

// furumo: 申請する.開いた申請の申請の応答が届かない #4b4324
test('変えずに申請した応答が届かないと result_unknown で入力の画面にとどまる', async () => {
  const t = await openedDraft();
  t.drop('submit', 'lost-after');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().screen, 'form');
  // 応答を待つあいだと同じく、もう1度の pressSubmit は何もしない
  await t.app.pressSubmit();
  assert.equal(t.count('submit'), 1);
});

test('開いた申請の応答を待つあいだは、pressSubmit、pressRetry、input、back を呼んでも何もしない', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.hold('updateExpense');
  const p = t.app.pressSubmit();
  await t.waitHeld('updateExpense');
  assert.equal(t.app.state().busy, true);
  await t.app.pressSubmit();
  await t.app.pressRetry();
  t.app.input('amount', '1');
  await t.app.back();
  assert.equal(t.count('updateExpense'), 1);
  assert.equal(t.app.state().screen, 'form');
  t.release('updateExpense');
  await p;
  assert.equal(t.app.state().screen, 'list');
});

test('読み直す応答を待つあいだも、pressSubmit と back は何もしない', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  t.hold('getExpense');
  const p = t.app.pressSubmit();
  await t.waitHeld('getExpense');
  assert.equal(t.app.state().busy, true);
  await t.app.pressSubmit();
  await t.app.back();
  assert.equal(t.count('getExpense'), 1);
  t.release('getExpense');
  await p;
  assert.equal(t.app.state().screen, 'list');
});

// ---- もう1度送る ----

// furumo: もう1度送る.開いた申請の内容を変える呼び出しを送り直す #8a747f
test('pressRetry は、届かなかった開いた申請の変更を同じ引数で送り直し、続けて申請する', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.drop('updateExpense', 'lost-before');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  const [a, b] = t.callsOf('updateExpense');
  assert.deepEqual(a.args, b.args);
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().editing, null);
  assert.equal(t.app.state().list[0].status, 'submitted');
});

test('開いた申請の変更が届いていて応答だけ落ちたときは、送り直すと「内容が変更済み」。次の pressSubmit で読み直して申請する', async () => {
  const t = await openedDraft();
  t.app.input('amount', '6000');
  t.drop('updateExpense', 'lost-after');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  assert.equal(t.app.state().message, 'content_changed');
  assert.equal(t.app.state().screen, 'form');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('getExpense'), 1);
  const x = await serverExpense(t, t.d.id);
  assert.equal(x.status, 'submitted');
  assert.equal(x.amount, 6000);
});

// furumo: もう1度送る.開いた申請を申請する呼び出しを同じ依頼で送り直す #439b6c
test('pressRetry は、届かなかった開いた申請の申請を同じ requestId で送り直す', async () => {
  const t = await openedDraft();
  t.drop('submit', 'lost-after');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  const [a, b] = t.callsOf('submit');
  assert.deepEqual(a.args, b.args);
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, null);
  assert.equal(t.app.state().editing, null);
  assert.equal(t.app.state().list[0].status, 'submitted');
});

// furumo: もう1度送る.開いた申請を読み直す呼び出しを送り直す #8a669e
test('pressRetry は、届かなかった読み直しを送り直し、続けて変えて申請する', async () => {
  const t = await openedDraft();
  await t.server.updateExpense(await t.tok('alice'), t.d.id, 1, t.input({ amount: 8000 }));
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  t.drop('getExpense', 'lost-before');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  assert.equal(t.count('getExpense'), 2);
  assert.equal(t.app.state().screen, 'list');
  assert.equal((await serverExpense(t, t.d.id)).amount, 6000);
});

// ---- 戻る ----

test('back は editing を null にし、開いた申請はサーバーに残す（削除しない）', async () => {
  const t = await openedDraft();
  t.app.input('amount', '9999');
  await t.app.back();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.editing, null);
  assert.deepEqual(st.form, emptyForm);
  assert.equal(t.count('deleteDraft'), 0);
  assert.equal(st.list.length, 1);
  assert.equal(st.list[0].amount, 5000);
  assert.equal(st.list[0].status, 'draft');
});

test('openForm で開いて pressSubmit がエラーになったあとの動き（作った下書きを変えてから申請する）は変わらない', async () => {
  const t = await appSetup();
  await t.app.login('alice');
  t.app.openForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'deadline_passed');
  assert.equal(t.app.state().editing, null);
  t.app.input('usedOn', '2027-01-10');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('createDraft'), 1);
  assert.equal(t.count('updateExpense'), 1);
  assert.equal(t.count('getExpense'), 0);
});
