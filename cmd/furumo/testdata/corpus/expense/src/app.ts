import type { App, AppDeps, AppState, CreateApp, ErrorCode, Expense, ExpenseInput, Message, Screen } from '../interface.ts';

type Field = 'amount' | 'description' | 'usedOn';

// 応答が届かなかった呼び出し。pressRetry で同じ引数のまま送り直す。
type Pending =
  | { kind: 'create'; requestId: string; input: ExpenseInput }
  | { kind: 'update'; id: string; revision: number; input: ExpenseInput }
  | { kind: 'submit'; id: string; requestId: string }
  // openExisting で開いた申請の呼び出し
  | { kind: 'editUpdate'; id: string; revision: number; input: ExpenseInput }
  | { kind: 'editSubmit'; id: string; requestId: string }
  | { kind: 'reread'; id: string; input: ExpenseInput };

// openExisting で開いた申請について、アプリが持つサーバーの内容。
type Opened = { id: string; revision: number; input: ExpenseInput };

const emptyForm = () => ({ amount: '', description: '', usedOn: '' });

// furumo: アプリ.金額の欄を確かめる #57e72e
export function isIntegerText(text: string): boolean {
  return /^-?[0-9]+$/.test(text);
}

// furumo: アプリ.開ける申請かを確かめる #cae386
export function canOpen(list: Expense[], id: string): Expense | null {
  const e = list.find((x) => x.id === id);
  return e && (e.status === 'draft' || e.status === 'returned') ? e : null;
}

// furumo: アプリ.入力欄を比べる #4cb6fd
export function sameContent(a: ExpenseInput, b: ExpenseInput): boolean {
  return a.amount === b.amount && a.description === b.description && a.usedOn === b.usedOn;
}

// furumo: アプリ.読み直した申請を確かめる #deb2d2
export function canChange(e: Expense): boolean {
  return e.status === 'draft' || e.status === 'returned';
}

// furumo: アプリ.起動する #46bfc9
export const createApp: CreateApp = (deps: AppDeps): App => {
  const { client, newRequestId } = deps;

  // furumo: アプリ.ログイン.ログイン状態.入力中 #d3c450
  let screen: Screen = 'login';
  let form = emptyForm();
  let message: Message = null;
  let busy = false;
  let list: AppState['list'] = [];

  let token: string | null = null;
  // ログインし直したあとに戻る画面。null なら最初のログイン。
  let returnTo: 'list' | 'form' | null = null;
  // この申請の操作で作った下書き。
  let draft: { id: string; revision: number } | null = null;
  let pending: Pending | null = null;
  // openExisting で開いた申請。null なら openForm で開いた（入力の対象.対象.新しい申請）。
  let editing: AppState['editing'] = null;
  let opened: Opened | null = null;
  // サーバーが「内容が変更済み」を返し、持っている revision が古い。
  // furumo: アプリ.入力.版.読んだ版 #78a07a
  // furumo: アプリ.入力.版.古い版 #78a07a
  let stale = false;

  // ログインの期限が切れたら、ログインの画面へ移り、ログインし直したあとに戻る画面を覚える。
  function toRelogin(from: 'list' | 'form') {
    // furumo: アプリ.ログインし直す.再ログイン状態.入力中 #34e032
    returnTo = from;
    screen = 'login';
    message = 'unauthenticated';
  }

  // furumo: アプリ.一覧.一覧を読み込む #ed78ce
  async function loadList(): Promise<void> {
    // furumo: アプリ.一覧.読み込み状態.読み込み前 #980817
    // furumo: アプリ.一覧.読み込み状態.読み込み中 #980817
    busy = true;
    try {
      const r = await client.listMine(token ?? '');
      if (r.ok) {
        // furumo: アプリ.一覧.読み込み状態.読み込み済み #65bd75
        list = r.value;
      } else if (r.error === 'unauthenticated') {
        toRelogin('list');
      } else {
        message = r.error;
      }
    } catch {
      // furumo: アプリ.一覧.読み込み状態.読み込み不明 #faade5
      message = 'result_unknown';
    } finally {
      busy = false;
    }
  }

  function showError(code: ErrorCode) {
    if (code === 'unauthenticated') {
      toRelogin('form');
    } else {
      // furumo: アプリ.入力.送信状態.入力中 #4f6b99
      message = code;
    }
  }

  function readInput(): ExpenseInput {
    return { amount: Number(form.amount), description: form.description, usedOn: form.usedOn };
  }

  function resetForm() {
    form = emptyForm();
    // furumo: アプリ.入力.下書き.未作成 #78a07a
    draft = null;
    pending = null;
    editing = null;
    opened = null;
    stale = false;
  }

  // 開いた申請が、ほかの端末で申請か削除されていた。表示して一覧の画面に移り、読み込み直す。
  async function leaveToList(code: ErrorCode): Promise<void> {
    resetForm();
    screen = 'list';
    message = code;
    await loadList();
  }

  // furumo: アプリ.入力.開いた申請を送る #923828
  async function sendEditSubmit(id: string, requestId: string): Promise<void> {
    let r;
    try {
      r = await client.submit(token ?? '', id, requestId);
    } catch {
      // furumo: アプリ.入力.届かなかった呼び出し.開いた申請の申請 #4f0c95
      pending = { kind: 'editSubmit', id, requestId };
      message = 'result_unknown';
      return;
    }
    pending = null;
    if (!r.ok) {
      if (r.error === 'state_changed' || r.error === 'not_found') return leaveToList(r.error);
      showError(r.error);
      return;
    }
    resetForm();
    screen = 'list';
    await loadList();
  }

  // furumo: アプリ.入力.開いた申請を変えて申請する #61c84c
  async function sendEditUpdate(id: string, revision: number, input: ExpenseInput): Promise<void> {
    let r;
    try {
      r = await client.updateExpense(token ?? '', id, revision, input);
    } catch {
      // furumo: アプリ.入力.届かなかった呼び出し.開いた申請の変更 #4f0c95
      pending = { kind: 'editUpdate', id, revision, input };
      message = 'result_unknown';
      return;
    }
    pending = null;
    if (!r.ok) {
      if (r.error === 'state_changed' || r.error === 'not_found') return leaveToList(r.error);
      if (r.error === 'content_changed') stale = true;
      showError(r.error);
      return;
    }
    opened = toOpened(r.value);
    await sendEditSubmit(id, newRequestId());
  }

  // furumo: アプリ.入力.版を読み直して申請する #afcaad
  async function sendReread(id: string, input: ExpenseInput): Promise<void> {
    // furumo: アプリ.入力.送信状態.読み直し中 #7158f8
    let r;
    try {
      r = await client.getExpense(token ?? '', id);
    } catch {
      // furumo: アプリ.入力.届かなかった呼び出し.読み直し #4f0c95
      pending = { kind: 'reread', id, input };
      message = 'result_unknown';
      return;
    }
    pending = null;
    if (!r.ok) {
      if (r.error === 'not_found') return leaveToList(r.error);
      showError(r.error);
      return;
    }
    // ほかの端末で申請していたなど、下書きでも差し戻しでもなければ、内容を変えずに一覧へ戻る。
    if (!canChange(r.value)) return leaveToList('state_changed');
    opened = toOpened(r.value);
    stale = false;
    await sendEditUpdate(id, r.value.revision, input);
  }

  function toOpened(e: Expense): Opened {
    return { id: e.id, revision: e.revision, input: { amount: e.amount, description: e.description, usedOn: e.usedOn } };
  }

  // furumo: アプリ.入力.申請を送る #b68ec6
  async function sendSubmit(id: string, requestId: string): Promise<void> {
    // furumo: アプリ.入力.送信状態.申請送信中 #7158f8
    let r;
    try {
      r = await client.submit(token ?? '', id, requestId);
    } catch {
      // furumo: アプリ.入力.送信状態.結果不明 #862109
      // furumo: アプリ.入力.届かなかった呼び出し.申請 #4f0c95
      pending = { kind: 'submit', id, requestId };
      message = 'result_unknown';
      return;
    }
    pending = null;
    if (!r.ok) {
      showError(r.error);
      return;
    }
    resetForm();
    screen = 'list';
    await loadList();
  }

  // furumo: アプリ.入力.下書きを作って申請する #7e727e
  async function sendCreate(requestId: string, input: ExpenseInput): Promise<void> {
    // furumo: アプリ.入力.送信状態.作成中 #7158f8
    let r;
    try {
      r = await client.createDraft(token ?? '', requestId, input);
    } catch {
      // furumo: アプリ.入力.届かなかった呼び出し.作成 #4f0c95
      pending = { kind: 'create', requestId, input };
      message = 'result_unknown';
      return;
    }
    pending = null;
    if (!r.ok) {
      showError(r.error);
      return;
    }
    // furumo: アプリ.入力.下書き.作成済み #78a07a
    draft = { id: r.value.id, revision: r.value.revision };
    await sendSubmit(r.value.id, newRequestId());
  }

  // furumo: アプリ.入力.下書きを変えて申請する #bfaf55
  async function sendUpdate(id: string, revision: number, input: ExpenseInput): Promise<void> {
    // furumo: アプリ.入力.送信状態.変更中 #7158f8
    let r;
    try {
      r = await client.updateExpense(token ?? '', id, revision, input);
    } catch {
      // furumo: アプリ.入力.届かなかった呼び出し.変更 #4f0c95
      pending = { kind: 'update', id, revision, input };
      message = 'result_unknown';
      return;
    }
    pending = null;
    if (!r.ok) {
      showError(r.error);
      return;
    }
    draft = { id: r.value.id, revision: r.value.revision };
    await sendSubmit(r.value.id, newRequestId());
  }

  async function withBusy(f: () => Promise<void>): Promise<void> {
    busy = true;
    try {
      await f();
    } finally {
      busy = false;
    }
  }

  return {
    state(): AppState {
      return { screen, form: { ...form }, message, busy, list: [...list], editing: editing ? { ...editing } : null };
    },

    // furumo: アプリ.ログイン.ログインボタンを押す #975038
    // furumo: アプリ.ログインし直す.ログインし直すボタンを押す #cab662
    async login(userId) {
      if (screen !== 'login' || busy) return;
      // furumo: アプリ.ログイン.ログイン状態.ログイン中 #f5a509
      // furumo: アプリ.ログインし直す.再ログイン状態.ログイン中 #f5a509
      busy = true;
      let r;
      try {
        r = await client.login(userId);
      } catch {
        busy = false;
        message = 'result_unknown';
        return;
      }
      busy = false;
      if (!r.ok) {
        message = r.error;
        return;
      }
      token = r.value.token;
      message = null;
      const back = returnTo;
      returnTo = null;
      if (back === 'form') {
        // furumo: アプリ.入力 #03c646
        screen = 'form';
        return;
      }
      screen = 'list';
      await loadList();
    },

    // furumo: アプリ.一覧.入力ボタンを押す #686bc7
    openForm() {
      if (screen !== 'list' || busy) return;
      message = null;
      resetForm();
      screen = 'form';
    },

    // furumo: アプリ.一覧.申請を開く #661f0b
    openExisting(id: string) {
      if (screen !== 'list' || busy) return;
      const e = canOpen(list, id);
      if (!e) return;
      resetForm();
      form = { amount: String(e.amount), description: e.description, usedOn: e.usedOn };
      editing = { id: e.id, comment: e.comment };
      opened = toOpened(e);
      screen = 'form';
    },

    // furumo: アプリ.入力.入力欄に入れる #6b0614
    input(field: Field, text: string) {
      if (screen !== 'form' || busy || pending) return;
      form = { ...form, [field]: text };
    },

    // furumo: アプリ.入力.申請ボタンを押す #f1e6b2
    async pressSubmit() {
      if (screen !== 'form' || busy || pending) return;
      message = null;
      if (!isIntegerText(form.amount)) {
        message = 'invalid_amount';
        return;
      }
      const input = readInput();
      if (opened) {
        const o = opened;
        if (stale) {
          await withBusy(() => sendReread(o.id, input));
        } else if (!sameContent(o.input, input)) {
          await withBusy(() => sendEditUpdate(o.id, o.revision, input));
        } else {
          await withBusy(() => sendEditSubmit(o.id, newRequestId()));
        }
        return;
      }
      const current = draft;
      await withBusy(() => (current ? sendUpdate(current.id, current.revision, input) : sendCreate(newRequestId(), input)));
    },

    // furumo: アプリ.入力.再送ボタンを押す #3ee6f0
    async pressRetry() {
      if (screen !== 'form' || busy || !pending) return;
      message = null;
      const p = pending;
      await withBusy(async () => {
        if (p.kind === 'create') await sendCreate(p.requestId, p.input);
        else if (p.kind === 'update') await sendUpdate(p.id, p.revision, p.input);
        else if (p.kind === 'submit') await sendSubmit(p.id, p.requestId);
        else if (p.kind === 'editUpdate') await sendEditUpdate(p.id, p.revision, p.input);
        else if (p.kind === 'editSubmit') await sendEditSubmit(p.id, p.requestId);
        else await sendReread(p.id, p.input);
      });
    },

    // furumo: アプリ.入力.戻るボタンを押す #8e4a22
    async back() {
      if (screen !== 'form' || busy) return;
      message = null;
      resetForm();
      screen = 'list';
      await loadList();
    },
  };
};
