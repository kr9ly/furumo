import type {
  CreateServer,
  ErrorCode,
  Expense,
  ExpenseInput,
  Result,
  Server,
  ServerDeps,
  Status,
  StoreEntry,
} from '../interface.ts';

// ---- 保存する形 ----

interface UserDoc {
  approverId: string | null;
}

interface TokenDoc {
  userId: string;
  issuedAt: number;
}

// 承認1回の記録。取り消すと、最後の記録を外す（1つ前の承認が、最後の承認に戻る）。
interface ApprovalRecord {
  by: string;
  at: number;
  from: Status;
  to: Status;
}

interface ExpenseRecord extends Expense {
  seq: number;
  deleted: boolean;
  approvals?: ApprovalRecord[];
}

// 申請者ごとに、申請と、requestId の記録を1つの値にまとめる。
// 1つの値を version で書き換えるので、同じ申請者の操作は1つずつ順に決まる。
interface ApplicantDoc {
  nextSeq: number;
  expenses: Record<string, ExpenseRecord>;
  createRequests: Record<string, Expense>;
  submitRequests: Record<string, Expense>;
}

const TOKEN_TTL_MS = 30 * 60 * 1000;
const JST_OFFSET_MS = 9 * 60 * 60 * 1000;
const MONTHLY_LIMIT = 300_000;
const COUNTED: Status[] = ['submitted', 'first_approved', 'approved'];
// この金額以上の申請は、二次承認者の承認も要る。
const SECOND_APPROVAL_FROM = 50_000;
// 承認から、この時間のあいだだけ取り消せる。ちょうどこの時間たつと取り消せない。
const REVOKE_TTL_MS = 24 * 60 * 60 * 1000;

const userKey = (id: string) => `user:${id}`;
const tokenKey = (t: string) => `token:${t}`;
const applicantKey = (id: string) => `applicant:${id}`;

const ok = <T>(value: T): Result<T> => ({ ok: true, value });
const err = <T>(error: ErrorCode): Result<T> => ({ ok: false, error });

function emptyApplicant(): ApplicantDoc {
  return { nextSeq: 1, expenses: {}, createRequests: {}, submitRequests: {} };
}

function toExpense(r: ExpenseRecord): Expense {
  return {
    id: r.id,
    applicantId: r.applicantId,
    amount: r.amount,
    description: r.description,
    usedOn: r.usedOn,
    status: r.status,
    revision: r.revision,
    comment: r.comment,
  };
}

function clone<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T;
}

// 申請のIDは「申請者のID/番号」。番号に / は入らないので、最後の / で分ける。
function applicantOf(expenseId: string): string | null {
  if (typeof expenseId !== 'string') return null;
  const i = expenseId.lastIndexOf('/');
  if (i <= 0) return null;
  if (!/^[0-9]+$/.test(expenseId.slice(i + 1))) return null;
  return expenseId.slice(0, i);
}

export function jstDate(ms: number): string {
  return new Date(ms + JST_OFFSET_MS).toISOString().slice(0, 10);
}

function isRealDate(s: string): boolean {
  if (typeof s !== 'string' || !/^[0-9]{4}-[0-9]{2}-[0-9]{2}$/.test(s)) return false;
  const [y, m, d] = s.split('-').map(Number);
  if (m < 1 || m > 12 || d < 1) return false;
  const dt = new Date(Date.UTC(y, m - 1, d));
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d;
}

function charCount(s: string): number {
  return [...s].length;
}

function textInRange(s: unknown): boolean {
  return typeof s === 'string' && charCount(s) >= 1 && charCount(s) <= 200;
}

// 締め切り: 利用日の月の翌月6日0時0分（日本時間）より前。
export function deadlineOf(usedOn: string): number {
  const [y, m] = usedOn.split('-').map(Number);
  return Date.UTC(y, m, 6) - JST_OFFSET_MS;
}

function monthOf(usedOn: string): string {
  return usedOn.slice(0, 7);
}

function monthTotal(doc: ApplicantDoc, month: string, excludeId: string): number {
  let total = 0;
  for (const e of Object.values(doc.expenses)) {
    if (e.deleted || e.id === excludeId) continue;
    if (!COUNTED.includes(e.status)) continue;
    if (monthOf(e.usedOn) !== month) continue;
    total += e.amount;
  }
  return total;
}

export const createServer: CreateServer = (deps: ServerDeps): Server => {
  const { store, clock } = deps;

  async function getValue<T>(key: string): Promise<{ value: T | null; version: number | null }> {
    const e: StoreEntry | null = await store.get(key);
    if (!e) return { value: null, version: null };
    return { value: clone(e.value as T), version: e.version };
  }

  // 値を読み、変えて、version が同じときだけ書く。書けなければ読み直してやり直す。
  // update が { write: false } を返したら、書かずにその結果を返す。
  async function modify<T, R>(
    key: string,
    init: () => T,
    update: (value: T, existed: boolean) => Promise<{ write: boolean; result: R }> | { write: boolean; result: R },
  ): Promise<R> {
    for (;;) {
      const { value, version } = await getValue<T>(key);
      const existed = value !== null;
      const current = existed ? (value as T) : init();
      const { write, result } = await update(current, existed);
      if (!write) return result;
      if (await store.put(key, current, version)) return result;
    }
  }

  // furumo: 経費サーバー.トークンを確かめる #22e056
  async function authenticate(token: string): Promise<string | null> {
    if (typeof token !== 'string') return null;
    const { value } = await getValue<TokenDoc>(tokenKey(token));
    if (!value) return null;
    if (clock.now() - value.issuedAt >= TOKEN_TTL_MS) return null;
    return value.userId;
  }

  // furumo: 経費サーバー.内容を確かめる #e08c69
  function validateInput(input: ExpenseInput): ErrorCode | null {
    const amount = input?.amount;
    if (typeof amount !== 'number' || !Number.isInteger(amount) || amount < 1 || amount > 100_000) {
      return 'invalid_amount';
    }
    if (!textInRange(input.description)) return 'invalid_description';
    if (!isRealDate(input.usedOn)) return 'invalid_date';
    if (input.usedOn > jstDate(clock.now())) return 'invalid_date';
    return null;
  }

  // furumo: 経費サーバー.コメントを確かめる #b7f67c
  function validateComment(comment: string): ErrorCode | null {
    return textInRange(comment) ? null : 'invalid_comment';
  }

  // furumo: 経費サーバー.締め切りを確かめる #7ec2a8
  function checkDeadline(usedOn: string): ErrorCode | null {
    return clock.now() < deadlineOf(usedOn) ? null : 'deadline_passed';
  }

  // furumo: 経費サーバー.申請の上限を確かめる #a39189
  function checkSubmitLimit(doc: ApplicantDoc, e: ExpenseRecord): ErrorCode | null {
    return monthTotal(doc, monthOf(e.usedOn), e.id) + e.amount <= MONTHLY_LIMIT ? null : 'monthly_limit_exceeded';
  }

  // furumo: 経費サーバー.変更の上限を確かめる #3d4103
  function checkUpdateLimit(doc: ApplicantDoc, e: ExpenseRecord, input: ExpenseInput): ErrorCode | null {
    return monthTotal(doc, monthOf(input.usedOn), e.id) + input.amount <= MONTHLY_LIMIT ? null : 'monthly_limit_exceeded';
  }

  // furumo: 経費サーバー.版を確かめる #3a0c55
  function checkRevision(e: ExpenseRecord, revision: number): ErrorCode | null {
    return e.revision === revision ? null : 'content_changed';
  }

  // furumo: 経費サーバー.申請者かを確かめる #7e7bfa
  function isApplicant(userId: string, e: ExpenseRecord): boolean {
    return e.applicantId === userId;
  }

  async function approverOf(userId: string): Promise<string | null> {
    const { value } = await getValue<UserDoc>(userKey(userId));
    return value?.approverId ?? null;
  }

  // 操作のときの承認者で、一次承認者（申請者の承認者）と二次承認者（一次承認者の承認者）を決める。
  // 申請者は、どちらにも当たらない。
  // furumo: 経費サーバー.承認する人を確かめる #5873ff
  async function rolesOf(userId: string, applicantId: string): Promise<{ first: boolean; second: boolean; firstHasApprover: boolean }> {
    const firstId = await approverOf(applicantId);
    if (firstId === null) return { first: false, second: false, firstHasApprover: false };
    const secondId = await approverOf(firstId);
    const self = userId === applicantId;
    return { first: !self && firstId === userId, second: !self && secondId === userId, firstHasApprover: secondId !== null };
  }

  // furumo: 経費サーバー.承認の段階を確かめる #a7738a
  function needsSecondApproval(e: ExpenseRecord, firstHasApprover: boolean): boolean {
    return e.amount >= SECOND_APPROVAL_FROM && firstHasApprover;
  }

  // 承認と差し戻しの前に、権限と状態を確かめる。続けてよければ null。
  // 一次承認者は申請中の申請を、二次承認者は一次承認済みの申請を扱う。
  function checkApproverTurn(roles: { first: boolean; second: boolean }, e: ExpenseRecord): ErrorCode | null {
    if (!roles.first && !roles.second) return 'forbidden';
    if (e.status === 'draft') return 'forbidden';
    if (e.status === 'submitted') return roles.first ? null : 'forbidden';
    if (e.status === 'first_approved') return roles.second ? null : 'forbidden';
    return 'state_changed';
  }

  function lastApproval(e: ExpenseRecord): ApprovalRecord | null {
    const list = e.approvals ?? [];
    return list.length > 0 ? list[list.length - 1] : null;
  }

  function recordApproval(e: ExpenseRecord, by: string, from: Status, to: Status) {
    (e.approvals ??= []).push({ by, at: clock.now(), from, to });
  }

  // 承認の記録があれば、最後の承認をした本人だけ。記録が無ければ、いまの一次承認者か二次承認者
  // （状態が変更済みを返すため。記録の無い申請は、取り消せる状態にない）。
  // furumo: 経費サーバー.取り消す人を確かめる #f442d2
  async function canRevoke(userId: string, e: ExpenseRecord): Promise<boolean> {
    if (userId === e.applicantId) return false;
    const last = lastApproval(e);
    if (last) return last.by === userId;
    const roles = await rolesOf(userId, e.applicantId);
    return roles.first || roles.second;
  }

  // furumo: 経費サーバー.取り消し期限を確かめる #f791d2
  function checkRevokeDeadline(last: ApprovalRecord): ErrorCode | null {
    return clock.now() - last.at < REVOKE_TTL_MS ? null : 'revoke_expired';
  }

  // 申請者の値を読み、申請を探す。無いか削除済みなら null。
  function findExpense(doc: ApplicantDoc, id: string): ExpenseRecord | null {
    const e = doc.expenses[id];
    if (!e || e.deleted) return null;
    return e;
  }

  // 申請1件に対する操作の共通の形。
  async function onExpense(
    id: string,
    body: (doc: ApplicantDoc, e: ExpenseRecord) => Promise<{ write: boolean; result: Result<Expense> }> | { write: boolean; result: Result<Expense> },
  ): Promise<Result<Expense>> {
    const applicantId = applicantOf(id);
    if (applicantId === null) return err('not_found');
    return modify<ApplicantDoc, Result<Expense>>(applicantKey(applicantId), emptyApplicant, async (doc, existed) => {
      const e = existed ? findExpense(doc, id) : null;
      if (!e) return { write: false, result: err('not_found') };
      return body(doc, e);
    });
  }

  const keep = (result: Result<Expense>) => ({ write: false, result });

  return {
    // furumo: 経費サーバー.利用者を登録する #4cc37e
    async registerUser(userId, approverId) {
      await modify<UserDoc, null>(userKey(userId), () => ({ approverId: null }), (doc) => {
        doc.approverId = approverId;
        return { write: true, result: null };
      });
      // furumo: 経費サーバー.利用者を登録する.登録完了 #99b30d
      return ok(null);
    },

    // furumo: 経費サーバー.承認者を設定する #520c08
    async setApprover(userId, approverId) {
      return modify<UserDoc, Result<null>>(userKey(userId), () => ({ approverId: null }), (doc, existed) => {
        // furumo: 経費サーバー.承認者を設定する.該当する利用者なし #49cffc
        if (!existed) return { write: false, result: err('not_found') };
        doc.approverId = approverId;
        // furumo: 経費サーバー.承認者を設定する.設定完了 #cf16dc
        return { write: true, result: ok(null) };
      });
    },

    // furumo: 経費サーバー.ログインする #f9759a
    async login(userId) {
      const { value } = await getValue<UserDoc>(userKey(userId));
      // furumo: 経費サーバー.ログインする.権限なし #b41b05
      if (!value) return err('forbidden');
      for (;;) {
        const token = crypto.randomUUID();
        if (await store.put(tokenKey(token), { userId, issuedAt: clock.now() } satisfies TokenDoc, null)) {
          // furumo: 経費サーバー.ログインする.ログイン完了 #ee2870
          return ok({ token });
        }
      }
    },

    // furumo: 経費サーバー.下書きを作る #3ffb8d
    async createDraft(token, requestId, input) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.下書きを作る.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      return modify<ApplicantDoc, Result<Expense>>(applicantKey(userId), emptyApplicant, (doc) => {
        const done = doc.createRequests[requestId];
        // furumo: 経費サーバー.下書きを作る.作成済み #b0746e
        if (done) return keep(ok(done));
        const invalid = validateInput(input);
        // furumo: 経費サーバー.下書きを作る.金額が範囲外 #84ef74
        // furumo: 経費サーバー.下書きを作る.説明が範囲外 #f3cb97
        // furumo: 経費サーバー.下書きを作る.利用日が不正 #bc2893
        if (invalid) return keep(err(invalid));
        const seq = doc.nextSeq++;
        const record: ExpenseRecord = {
          id: `${userId}/${seq}`,
          applicantId: userId,
          amount: input.amount,
          description: input.description,
          usedOn: input.usedOn,
          status: 'draft',
          revision: 1,
          comment: null,
          seq,
          deleted: false,
        };
        doc.expenses[record.id] = record;
        const expense = toExpense(record);
        doc.createRequests[requestId] = expense;
        // furumo: 経費サーバー.下書きを作る.作成完了 #a74cec
        return { write: true, result: ok(expense) };
      });
    },

    // furumo: 経費サーバー.申請を変える #083f0a
    async updateExpense(token, id, revision, input) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.申請を変える.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.申請を変える.該当する申請なし #851191
      return onExpense(id, (doc, e) => {
        // furumo: 経費サーバー.申請を変える.権限なし #b41b05
        if (!isApplicant(userId, e)) return keep(err('forbidden'));
        // furumo: 経費サーバー.申請を変える.状態が変更済み #777c45
        if (e.status === 'first_approved' || e.status === 'approved' || e.status === 'withdrawn') return keep(err('state_changed'));
        const changed = checkRevision(e, revision);
        // furumo: 経費サーバー.申請を変える.内容が変更済み #ff15f7
        if (changed) return keep(err(changed));
        const invalid = validateInput(input);
        // furumo: 経費サーバー.申請を変える.金額が範囲外 #84ef74
        // furumo: 経費サーバー.申請を変える.説明が範囲外 #f3cb97
        // furumo: 経費サーバー.申請を変える.利用日が不正 #bc2893
        if (invalid) return keep(err(invalid));
        if (e.status === 'submitted') {
          const over = checkUpdateLimit(doc, e, input);
          // furumo: 経費サーバー.申請を変える.月の上限超過 #020e3e
          if (over) return keep(err(over));
        }
        e.amount = input.amount;
        e.description = input.description;
        e.usedOn = input.usedOn;
        e.revision += 1;
        // furumo: 経費サーバー.申請を変える.変更完了 #6edbd4
        return { write: true, result: ok(toExpense(e)) };
      });
    },

    // furumo: 経費サーバー.下書きを削除する #88e415
    async deleteDraft(token, id) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.下書きを削除する.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.下書きを削除する.該当する申請なし #851191
      const r = await onExpense(id, (_doc, e) => {
        // furumo: 経費サーバー.下書きを削除する.権限なし #b41b05
        if (!isApplicant(userId, e)) return keep(err('forbidden'));
        // furumo: 経費サーバー.下書きを削除する.状態が変更済み #777c45
        if (e.status !== 'draft') return keep(err('state_changed'));
        e.deleted = true;
        // furumo: 経費サーバー.下書きを削除する.削除完了 #6b987b
        return { write: true, result: ok(toExpense(e)) };
      });
      return r.ok ? ok(null) : r;
    },

    // furumo: 経費サーバー.申請する #b3ce13
    async submit(token, id, requestId) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.申請する.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // requestId の記録は、呼んだ利用者の値にある。
      const own = await getValue<ApplicantDoc>(applicantKey(userId));
      const done = own.value?.submitRequests[requestId];
      // furumo: 経費サーバー.申請する.申請済み #7f2ff0
      if (done) return ok(done);
      // furumo: 経費サーバー.申請する.該当する申請なし #851191
      return onExpense(id, (doc, e) => {
        // 同じ申請者の値の中で、もう1度 requestId を確かめる（同時に届いた2回目のため）。
        const again = doc.submitRequests[requestId];
        if (again && e.applicantId === userId) return keep(ok(again));
        // furumo: 経費サーバー.申請する.権限なし #b41b05
        if (!isApplicant(userId, e)) return keep(err('forbidden'));
        // furumo: 経費サーバー.申請する.状態が変更済み #777c45
        if (e.status !== 'draft' && e.status !== 'returned') return keep(err('state_changed'));
        const late = checkDeadline(e.usedOn);
        // furumo: 経費サーバー.申請する.締め切り後 #9cfd7a
        if (late) return keep(err(late));
        const over = checkSubmitLimit(doc, e);
        // furumo: 経費サーバー.申請する.月の上限超過 #020e3e
        if (over) return keep(err(over));
        e.status = 'submitted';
        const expense = toExpense(e);
        doc.submitRequests[requestId] = expense;
        // furumo: 経費サーバー.申請する.申請完了 #19f1ef
        return { write: true, result: ok(expense) };
      });
    },

    // furumo: 経費サーバー.取り下げる #6a9a50
    async withdraw(token, id) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.取り下げる.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.取り下げる.該当する申請なし #851191
      return onExpense(id, (_doc, e) => {
        // furumo: 経費サーバー.取り下げる.権限なし #b41b05
        if (!isApplicant(userId, e)) return keep(err('forbidden'));
        // furumo: 経費サーバー.取り下げる.状態が変更済み #777c45
        if (e.status !== 'submitted' && e.status !== 'first_approved') return keep(err('state_changed'));
        e.status = 'withdrawn';
        // furumo: 経費サーバー.取り下げる.取り下げ完了 #d1538f
        return { write: true, result: ok(toExpense(e)) };
      });
    },

    // furumo: 経費サーバー.承認する #6e7a2e
    async approve(token, id, revision) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.承認する.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.承認する.該当する申請なし #851191
      return onExpense(id, async (_doc, e) => {
        const roles = await rolesOf(userId, e.applicantId);
        const turn = checkApproverTurn(roles, e);
        // furumo: 経費サーバー.承認する.権限なし #b41b05
        // furumo: 経費サーバー.承認する.状態が変更済み #777c45
        if (turn) return keep(err(turn));
        const changed = checkRevision(e, revision);
        // furumo: 経費サーバー.承認する.内容が変更済み #ff15f7
        if (changed) return keep(err(changed));
        const from = e.status;
        if (e.status === 'submitted' && needsSecondApproval(e, roles.firstHasApprover)) {
          e.status = 'first_approved';
          recordApproval(e, userId, from, e.status);
          // furumo: 経費サーバー.承認する.一次承認完了 #03eb8d
          return { write: true, result: ok(toExpense(e)) };
        }
        e.status = 'approved';
        recordApproval(e, userId, from, e.status);
        // furumo: 経費サーバー.承認する.承認完了 #0ca651
        return { write: true, result: ok(toExpense(e)) };
      });
    },

    // furumo: 経費サーバー.差し戻す #96687c
    async sendBack(token, id, revision, comment) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.差し戻す.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.差し戻す.該当する申請なし #851191
      return onExpense(id, async (_doc, e) => {
        const turn = checkApproverTurn(await rolesOf(userId, e.applicantId), e);
        // furumo: 経費サーバー.差し戻す.権限なし #b41b05
        // furumo: 経費サーバー.差し戻す.状態が変更済み #777c45
        if (turn) return keep(err(turn));
        const changed = checkRevision(e, revision);
        // furumo: 経費サーバー.差し戻す.内容が変更済み #ff15f7
        if (changed) return keep(err(changed));
        const invalid = validateComment(comment);
        // furumo: 経費サーバー.差し戻す.コメントが範囲外 #5acbaa
        if (invalid) return keep(err(invalid));
        e.status = 'returned';
        e.comment = comment;
        // furumo: 経費サーバー.差し戻す.差し戻し完了 #2d59ab
        return { write: true, result: ok(toExpense(e)) };
      });
    },

    // furumo: 経費サーバー.承認を取り消す #be7b59
    async revokeApproval(token, id, revision) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.承認を取り消す.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.承認を取り消す.該当する申請なし #851191
      return onExpense(id, async (_doc, e) => {
        // furumo: 経費サーバー.承認を取り消す.権限なし #b41b05
        if (!(await canRevoke(userId, e))) return keep(err('forbidden'));
        const last = lastApproval(e);
        // 取り消せるのは、一次承認済みか承認済みで、その状態にした承認が最後の承認のときだけ。
        // furumo: 経費サーバー.承認を取り消す.状態が変更済み #777c45
        if (!last || (e.status !== 'first_approved' && e.status !== 'approved') || last.to !== e.status) {
          return keep(err('state_changed'));
        }
        const changed = checkRevision(e, revision);
        // furumo: 経費サーバー.承認を取り消す.内容が変更済み #ff15f7
        if (changed) return keep(err(changed));
        const expired = checkRevokeDeadline(last);
        // furumo: 経費サーバー.承認を取り消す.取り消し期限切れ #b91497
        if (expired) return keep(err(expired));
        // furumo: 経費サーバー.承認の前の状態を確かめる #b392a8
        e.status = last.from;
        e.approvals!.pop();
        // revision は増やさない。
        // furumo: 経費サーバー.承認を取り消す.取り消し完了 #8c5fb7
        return { write: true, result: ok(toExpense(e)) };
      });
    },

    // furumo: 経費サーバー.申請を見る #b4f090
    async getExpense(token, id) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.申請を見る.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      // furumo: 経費サーバー.申請を見る.該当する申請なし #851191
      return onExpense(id, async (_doc, e) => {
        // furumo: 経費サーバー.見る人を確かめる #dcc84d
        if (isApplicant(userId, e)) {
          // furumo: 経費サーバー.申請を見る.取得完了 #db4a22
          return keep(ok(toExpense(e)));
        }
        const roles = await rolesOf(userId, e.applicantId);
        // 一次承認者は下書きでない申請を、二次承認者は一次承認済みとそのあとの状態の申請を見られる。
        const visible =
          (roles.first && e.status !== 'draft') || (roles.second && e.status !== 'draft' && e.status !== 'submitted');
        // furumo: 経費サーバー.申請を見る.権限なし #b41b05
        if (!visible) return keep(err('forbidden'));
        // furumo: 経費サーバー.申請を見る.取得完了 #db4a22
        return keep(ok(toExpense(e)));
      });
    },

    // furumo: 経費サーバー.自分の申請を一覧する #29b411
    async listMine(token) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.自分の申請を一覧する.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      const { value } = await getValue<ApplicantDoc>(applicantKey(userId));
      const list = value
        ? Object.values(value.expenses).filter((e) => !e.deleted).sort((a, b) => a.seq - b.seq).map(toExpense)
        : [];
      // furumo: 経費サーバー.自分の申請を一覧する.一覧取得完了 #d42b41
      return ok(list);
    },

    // furumo: 経費サーバー.承認する申請を一覧する #c68b56
    async listToApprove(token) {
      const userId = await authenticate(token);
      // furumo: 経費サーバー.承認する申請を一覧する.ログイン期限切れ #9eb006
      if (userId === null) return err('unauthenticated');
      const users = await store.list('user:');
      const approverOfUser = new Map(users.map((u) => [u.key.slice('user:'.length), (u.value as UserDoc).approverId]));
      // 自分が一次承認者である申請者と、自分が二次承認者である申請者。
      const applicants = [...approverOfUser.keys()]
        .filter((id) => id !== userId)
        .map((id) => {
          const firstId = approverOfUser.get(id) ?? null;
          const secondId = firstId === null ? null : (approverOfUser.get(firstId) ?? null);
          return { id, first: firstId === userId, second: secondId === userId };
        })
        .filter((a) => a.first || a.second)
        .sort((x, y) => (x.id < y.id ? -1 : x.id > y.id ? 1 : 0));
      const list: Expense[] = [];
      for (const a of applicants) {
        const { value } = await getValue<ApplicantDoc>(applicantKey(a.id));
        if (!value) continue;
        for (const e of Object.values(value.expenses).sort((x, y) => x.seq - y.seq)) {
          if (e.deleted) continue;
          if ((a.first && e.status === 'submitted') || (a.second && e.status === 'first_approved')) list.push(toExpense(e));
        }
      }
      // furumo: 経費サーバー.承認する申請を一覧する.一覧取得完了 #d42b41
      return ok(list);
    },
  };
};
