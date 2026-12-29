import { test } from 'node:test';
import assert from 'node:assert/strict';
import { appSetup, loggedIn, onForm } from '../testlib/fake-client.ts';
import { MIN } from '../testlib/helpers.ts';

const emptyForm = { amount: '', description: '', usedOn: '' };

// ---- 起動とログイン ----

// furumo: アプリを起動する.アプリを起動するとログインの画面になる #7bdfde
test('最初はログインの画面', async () => {
  const t = await appSetup();
  assert.deepEqual(t.app.state(), { screen: 'login', form: emptyForm, message: null, busy: false, list: [], editing: null });
});

// furumo: ログインする.ログインすると一覧を表示する #3c48e0
test('ログインすると一覧の画面に移り、自分の申請を読み込む', async () => {
  const t = await appSetup();
  const d = await t.draft();
  await t.app.login('alice');
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.deepEqual(st.list.map((e) => e.id), [d.id]);
  assert.equal(st.busy, false);
  assert.equal(st.message, null);
});

// furumo: ログインする.登録していない利用者はログインできない #5c4ab3
test('登録していない利用者はログインできず、ログインの画面に「権限なし」を表示する', async () => {
  const t = await appSetup();
  await t.app.login('nobody');
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'forbidden');
  await t.app.login('alice');
  assert.equal(t.app.state().message, null);
  assert.equal(t.app.state().screen, 'list');
});

// furumo: ログインする.ログインの応答が届かない #430ddd
test('ログインの応答が届かないと、ログインの画面に result_unknown を表示する', async () => {
  const t = await appSetup();
  t.drop('login', 'lost-after');
  await t.app.login('alice');
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().busy, false);
});

// furumo: ログインする.ログインの応答を待つあいだは何もしない #c4d10d
test('ログインの応答を待つあいだは busy で、もう1度のログインは何もしない', async () => {
  const t = await appSetup();
  t.hold('login');
  const p = t.app.login('alice');
  await t.waitHeld('login');
  assert.equal(t.app.state().busy, true);
  await t.app.login('alice');
  assert.equal(t.count('login'), 1);
  t.release('login');
  await p;
  assert.equal(t.app.state().screen, 'list');
});

// furumo: ログインし直す.ログインし直すと前の画面に戻る #89e605
test('入力の画面でログインの期限が切れると、ログインし直したあと入力の画面に戻り、入力欄が残る', async () => {
  const t = await onForm();
  t.fill('5000');
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'unauthenticated');
  await t.app.login('alice');
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.deepEqual(st.form, { amount: '5000', description: '交通費', usedOn: '2027-01-10' });
  assert.equal(st.message, null);
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().list[0].status, 'submitted');
});

test('一覧の読み込みでログインの期限が切れると、ログインし直したあと一覧の画面に戻り、読み込み直す', async () => {
  const t = await onForm();
  t.clock.t += 30 * MIN;
  await t.app.back();
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'unauthenticated');
  await t.draft({}, await t.tok('alice'));
  await t.app.login('alice');
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().list.length, 1);
});

// furumo: ログインし直す.登録していない利用者はログインし直せない #3a6a67
test('ログインし直す画面でも、登録していない利用者は「権限なし」', async () => {
  const t = await onForm();
  t.fill('5000');
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  await t.app.login('nobody');
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'forbidden');
});

// furumo: ログインし直す.ログインし直す応答が届かない #8716e3
test('ログインし直す応答が届かないと result_unknown', async () => {
  const t = await onForm();
  t.fill('5000');
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  t.drop('login', 'lost-before');
  await t.app.login('alice');
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'result_unknown');
  await t.app.login('alice');
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.app.state().form.amount, '5000');
});

// furumo: ログインし直す.ログインし直す応答を待つあいだは何もしない #e7ea63
test('ログインし直す応答を待つあいだは、ログインを呼んでも何もしない', async () => {
  const t = await onForm();
  t.fill('5000');
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  t.hold('login');
  const p = t.app.login('alice');
  await t.waitHeld('login');
  const before = t.count('login');
  await t.app.login('alice');
  assert.equal(t.count('login'), before);
  t.release('login');
  await p;
  assert.equal(t.app.state().screen, 'form');
});

// ---- 一覧と入力の画面 ----

// furumo: 入力の画面を開く.入力の画面を開く #612726
test('一覧の画面で openForm を呼ぶと、入力欄が空の入力の画面に移る', async () => {
  const t = await loggedIn();
  t.app.openForm();
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.deepEqual(st.form, emptyForm);
  assert.equal(st.editing, null);
});

test('一覧の応答が届かないと、一覧の画面で result_unknown を表示し、入力の画面は開ける', async () => {
  const t = await appSetup();
  t.drop('listMine', 'lost-before');
  await t.app.login('alice');
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, 'result_unknown');
  t.app.openForm();
  assert.equal(t.app.state().screen, 'form');
  assert.equal(t.app.state().message, null);
});

// furumo: 入力の画面を開く.一覧を読み込むあいだは入力の画面を開かない #bd208f
test('一覧を読み込むあいだは openForm を呼んでも何もしない', async () => {
  const t = await appSetup();
  t.hold('listMine');
  const p = t.app.login('alice');
  await t.waitHeld('listMine');
  t.app.openForm();
  assert.equal(t.app.state().screen, 'list');
  t.release('listMine');
  await p;
});

// ---- 申請する ----

// furumo: 申請する.応答を待つあいだは申請ボタンを押しても何もしない #a712d5
test('応答を待つあいだ（busy）は、pressSubmit、pressRetry、input、back を呼んでも何もしない', async () => {
  const t = await onForm();
  t.fill('5000');
  t.hold('createDraft');
  const p = t.app.pressSubmit();
  await t.waitHeld('createDraft');
  assert.equal(t.app.state().busy, true);
  await t.app.pressSubmit();
  await t.app.pressRetry();
  t.app.input('amount', '1');
  await t.app.back();
  assert.equal(t.count('createDraft'), 1);
  assert.equal(t.app.state().form.amount, '5000');
  assert.equal(t.app.state().screen, 'form');
  t.release('createDraft');
  await p;
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().busy, false);
});

// furumo: 申請する.金額の欄が整数でないとサーバーを呼ばない #60e7d1
test('金額の欄が整数の文字でなければ、サーバーを呼ばずに「金額が範囲外」を表示する', async () => {
  const t = await onForm();
  for (const amount of ['', 'abc', '1.5', '１２', '1e3', ' 1']) {
    t.fill(amount);
    await t.app.pressSubmit();
    assert.equal(t.app.state().message, 'invalid_amount', amount);
    assert.equal(t.app.state().screen, 'form');
  }
  assert.equal(t.count('createDraft'), 0);
  // 整数の文字ならサーバーに送る（範囲はサーバーが確かめる）
  t.fill('0');
  await t.app.pressSubmit();
  assert.equal(t.count('createDraft'), 1);
  assert.equal(t.app.state().message, 'invalid_amount');
  t.fill('-5');
  await t.app.pressSubmit();
  assert.equal(t.count('createDraft'), 2);
});

// furumo: 申請する.下書きを作って申請する #4c4ca9
test('pressSubmit は下書きを作って続けて申請し、一覧の画面に移って読み込み直す。入力欄は空になる', async () => {
  const t = await onForm();
  t.fill('5000');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.deepEqual(st.form, emptyForm);
  assert.equal(st.list.length, 1);
  assert.equal(st.list[0].status, 'submitted');
  assert.equal(st.list[0].amount, 5000);
  assert.equal(t.count('listMine'), 2);
  const sub = t.callsOf('submit')[0].args;
  const cre = t.callsOf('createDraft')[0].args;
  assert.notEqual(sub[2], cre[1]);
});

// furumo: 申請する.申請がエラーになると入力の画面にとどまる #c17911
test('申請がエラーになると、入力の画面にとどまってエラーを表示し、入力欄は残る', async () => {
  const t = await onForm();
  await t.submitted({ amount: 100000 });
  await t.submitted({ amount: 100000 });
  await t.submitted({ amount: 100000 });
  t.fill('1');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.equal(st.message, 'monthly_limit_exceeded');
  assert.equal(st.form.amount, '1');
  assert.equal(st.busy, false);
});

test('締め切り後の申請は「締め切り後」を表示する', async () => {
  const t = await onForm();
  t.fill('100', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'deadline_passed');
  assert.equal(t.app.state().screen, 'form');
});

// furumo: 申請する.申請の応答が届かない #4bf8b1
test('申請の応答が届かないと result_unknown で入力の画面にとどまり、input は何もしない', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('submit', 'lost-before');
  await t.app.pressSubmit();
  const st = t.app.state();
  assert.equal(st.screen, 'form');
  assert.equal(st.message, 'result_unknown');
  assert.equal(st.busy, false);
  t.app.input('amount', '9');
  assert.equal(t.app.state().form.amount, '5000');
  await t.app.pressSubmit();
  assert.equal(t.count('createDraft'), 1);
  assert.equal(t.count('submit'), 1);
});

// furumo: 申請する.下書きを作るときにログインの期限が切れる #25fb8a
test('下書きを作るときにログインの期限が切れると、ログインの画面に移る', async () => {
  const t = await onForm();
  t.fill('5000');
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.app.state().message, 'unauthenticated');
});

// furumo: 申請する.内容が正しくないと下書きを作れない #ba6bb4
test('サーバーが入力のエラーを返すと、入力の画面にとどまってエラーを表示する', async () => {
  const t = await onForm();
  t.fill('100001');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_amount');
  t.fill('1', '');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_description');
  t.fill('1', 'a', '2027-02-30');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_date');
  assert.deepEqual(t.app.state().form, { amount: '1', description: 'a', usedOn: '2027-02-30' });
  assert.equal(t.count('submit'), 0);
});

// furumo: 申請する.下書きを作る応答が届かない #3e855e
test('下書きを作る応答が届かないと result_unknown。back で一覧に戻れる', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('createDraft', 'lost-after');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().screen, 'form');
  await t.app.back();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, null);
  assert.deepEqual(t.app.state().form, emptyForm);
  assert.equal(t.app.state().list.length, 1);
  assert.equal(t.app.state().list[0].status, 'draft');
});

// furumo: 申請する.エラーのあとで直すと作った下書きを変えて申請する #c18d58
test('エラーのあとで入力欄を直して pressSubmit を呼ぶと、2つ目の下書きを作らず、作った下書きを変えてから申請する', async () => {
  const t = await onForm();
  await t.submitted({ amount: 100000 });
  await t.submitted({ amount: 100000 });
  await t.submitted({ amount: 99000 });
  t.fill('5000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'monthly_limit_exceeded');
  t.app.input('amount', '1000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('createDraft'), 1);
  assert.equal(t.count('updateExpense'), 1);
  const mine = t.app.state().list.filter((e) => e.amount === 1000);
  assert.equal(mine.length, 1);
  assert.equal(mine[0].status, 'submitted');
  assert.equal(mine[0].revision, 2);
  assert.equal(t.app.state().list.length, 4);
});

test('ログインし直したあとも、同じ申請の操作の下書きを使う', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'deadline_passed');
  t.clock.t += 30 * MIN;
  t.app.input('usedOn', '2027-01-10');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  await t.app.login('alice');
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.count('createDraft'), 1);
  assert.equal(t.app.state().list.length, 1);
});

// furumo: 申請する.変えたあとの申請が失敗する #16b743
test('下書きを変えたあとの申請がエラーなら、入力の画面にとどまる', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  t.app.input('amount', '6000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'deadline_passed');
  assert.equal(t.count('updateExpense'), 1);
  assert.equal(t.app.state().form.amount, '6000');
  // 変えたあとの申請の応答が届かない
  t.app.input('usedOn', '2027-01-10');
  t.drop('submit', 'lost-before');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
});

// furumo: 申請する.下書きを変えるときにログインの期限が切れる #835ae8
test('下書きを変えるときにログインの期限が切れると、ログインの画面に移る', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  t.clock.t += 30 * MIN;
  await t.app.pressSubmit();
  assert.equal(t.app.state().screen, 'login');
  assert.equal(t.callsOf('updateExpense').length, 1);
});

// furumo: 申請する.下書きを変えられないと入力の画面にとどまる #7c273b
test('下書きを変えられないと、入力の画面にとどまってエラーを表示する', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  t.app.input('amount', '100001');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_amount');
  // ほかから削除されていた
  const id = t.callsOf('submit')[0].args[1] as string;
  await t.server.deleteDraft(t.alice, id);
  t.app.input('amount', '1');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'not_found');
  assert.equal(t.app.state().screen, 'form');
});

// furumo: 申請する.下書きを変える応答が届かない #0a0e2b
test('下書きを変える応答が届かないと result_unknown', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  t.app.input('usedOn', '2027-01-10');
  t.drop('updateExpense', 'lost-before');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  assert.equal(t.app.state().screen, 'form');
});

// ---- もう1度送る ----

// furumo: もう1度送る.結果不明でないときは再送ボタンを押しても何もしない #f5274a
test('result_unknown でないときは pressRetry を呼んでも何もしない', async () => {
  const t = await onForm();
  t.fill('5000');
  await t.app.pressRetry();
  assert.equal(t.calls.length, 2); // login と listMine だけ
});

// furumo: もう1度送る.下書きを作る呼び出しを同じ依頼で送り直す #61e1d8
test('pressRetry は、届かなかった下書きの作成を同じ requestId で送り直す。1回目が届いていても下書きは1つ', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('createDraft', 'lost-after');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  const [a, b] = t.callsOf('createDraft');
  assert.equal(a.args[1], b.args[1]);
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().list.length, 1);
  assert.equal(t.app.state().list[0].status, 'submitted');
});

test('届いていなかった下書きの作成を送り直しても、下書きは1つ', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('createDraft', 'lost-before');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  assert.equal(t.app.state().list.length, 1);
});

// furumo: もう1度送る.内容を変える呼び出しを送り直す #6a72ad
test('pressRetry は、届かなかった内容の変更を同じ引数で送り直し、続けて申請する', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  t.app.input('usedOn', '2027-01-10');
  t.drop('updateExpense', 'lost-before');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  const [a, b] = t.callsOf('updateExpense');
  assert.deepEqual(a.args, b.args);
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().list[0].status, 'submitted');
});

test('内容の変更が届いていて応答だけ落ちたときは、送り直すと「内容が変更済み」を表示する', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  t.app.input('usedOn', '2027-01-10');
  t.drop('updateExpense', 'lost-after');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  assert.equal(t.app.state().message, 'content_changed');
  assert.equal(t.app.state().screen, 'form');
});

// furumo: もう1度送る.申請する呼び出しを同じ依頼で送り直す #b40a1e
test('pressRetry は、届かなかった申請を同じ requestId で送り直す。1回目が届いていても同じ結果', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('submit', 'lost-after');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'result_unknown');
  await t.app.pressRetry();
  const [a, b] = t.callsOf('submit');
  assert.deepEqual(a.args, b.args);
  assert.equal(t.app.state().screen, 'list');
  assert.equal(t.app.state().message, null);
  assert.equal(t.count('createDraft'), 1);
});

test('送り直しも届かなければ、また result_unknown', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('submit', 'lost-before');
  t.drop('submit', 'lost-before');
  await t.app.pressSubmit();
  await t.app.pressRetry();
  assert.equal(t.app.state().message, 'result_unknown');
  await t.app.pressRetry();
  assert.equal(t.app.state().screen, 'list');
  assert.equal(new Set(t.callsOf('submit').map((c) => c.args[2])).size, 1);
});

// ---- 入力欄 ----

// furumo: 入力欄に入れる.入力欄の文字を変える #cd2abb
test('input は入力欄の文字を変える', async () => {
  const t = await onForm();
  t.app.input('amount', '12');
  t.app.input('description', '説明');
  t.app.input('usedOn', '2027-01-01');
  assert.deepEqual(t.app.state().form, { amount: '12', description: '説明', usedOn: '2027-01-01' });
});

// furumo: 入力欄に入れる.応答を待つあいだと結果不明のときは入力欄が変わらない #53e40d
test('busy のあいだと result_unknown のあとは、input は何もしない', async () => {
  const t = await onForm();
  t.fill('5000');
  t.drop('createDraft', 'lost-before');
  await t.app.pressSubmit();
  t.app.input('description', 'x');
  assert.equal(t.app.state().form.description, '交通費');
});

// ---- 一覧に戻る ----

// furumo: 一覧に戻る.一覧に戻ると一覧を読み込み直す #ba76d1
test('back は一覧の画面に戻り、一覧を読み込み直す。入力欄は空にし、message を消す', async () => {
  const t = await onForm();
  t.fill('abc');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, 'invalid_amount');
  await t.draft();
  await t.app.back();
  const st = t.app.state();
  assert.equal(st.screen, 'list');
  assert.equal(st.message, null);
  assert.deepEqual(st.form, emptyForm);
  assert.equal(st.list.length, 1);
  t.app.openForm();
  assert.deepEqual(t.app.state().form, emptyForm);
});

test('back で離れたあとの申請の操作では、新しい下書きを作る', async () => {
  const t = await onForm();
  t.fill('5000', '交通費', '2026-12-01');
  await t.app.pressSubmit();
  await t.app.back();
  t.app.openForm();
  t.fill('5000');
  await t.app.pressSubmit();
  assert.equal(t.count('createDraft'), 2);
  assert.equal(t.count('updateExpense'), 0);
});

// furumo: 一覧に戻る.応答を待つあいだは戻らない #e9e2e2
test('応答を待つあいだは back を呼んでも戻らない', async () => {
  const t = await onForm();
  t.fill('5000');
  t.hold('submit');
  const p = t.app.pressSubmit();
  await t.waitHeld('submit');
  await t.app.back();
  assert.equal(t.app.state().screen, 'form');
  t.release('submit');
  await p;
  assert.equal(t.app.state().screen, 'list');
});

test('message は次の pressSubmit、pressRetry、openForm、back まで残る', async () => {
  const t = await onForm();
  t.fill('x');
  await t.app.pressSubmit();
  t.app.input('amount', '5');
  assert.equal(t.app.state().message, 'invalid_amount');
  t.fill('5000');
  await t.app.pressSubmit();
  assert.equal(t.app.state().message, null);
});
