import assert from "node:assert/strict";
import { App } from "../src/app.ts";
import type { LoadOrderResult, Order, OrderServer, PayResult } from "../src/server.ts";
import { paymentMethods, type PaymentMethod } from "../src/payment.ts";

type Pending<T> = { resolve: (value: T) => void };

// 応答を返す時点を、テストが決める注文サーバー。呼び出しは、応答を返すまで待ったままになる。
export class FakeServer implements OrderServer {
  readonly loads: Pending<LoadOrderResult>[] = [];
  readonly pays: (Pending<PayResult> & { orderId: string; method: string })[] = [];

  loadOrder(): Promise<LoadOrderResult> {
    return new Promise((resolve) => this.loads.push({ resolve }));
  }

  pay(orderId: string, method: string): Promise<PayResult> {
    return new Promise((resolve) => this.pays.push({ resolve, orderId, method }));
  }

  // 待っている呼び出しのうち、いちばん古いものに応答を返し、アプリがそれを受け取るまで待つ。
  async respondLoad(result: LoadOrderResult): Promise<void> {
    const p = this.loads.shift();
    assert.ok(p, "注文の内容を読み込む呼び出しが無い");
    p.resolve(result);
    await settle();
  }

  async respondPay(result: PayResult): Promise<void> {
    const p = this.pays.shift();
    assert.ok(p, "支払いを頼む呼び出しが無い");
    p.resolve(result);
    await settle();
  }
}

export const order: Order = { id: "order-1", items: [{ name: "コーヒー豆", price: 1200 }], total: 1200 };
export const card: PaymentMethod = "クレジットカード";
export const loaded: LoadOrderResult = { kind: "loaded", order };

export function settle(): Promise<void> {
  return new Promise((resolve) => setImmediate(resolve));
}

export function setup(): { app: App; server: FakeServer } {
  const server = new FakeServer();
  return { app: new App(server), server };
}

export function screenOf<K extends string>(app: App, kind: K) {
  const s = app.screen;
  assert.ok(s, "アクティブな画面が無い");
  assert.equal(s.view().screen, kind);
  return s as any;
}

// アプリを起動して、注文の内容を読み込ませる。読み込みの結果は、引数で決める。
export async function launch(app: App, server: FakeServer, result: LoadOrderResult = loaded): Promise<void> {
  void app.launch();
  assert.equal(app.view()?.screen, "orderConfirm"); // 注文の確認の画面へ遷移する
  assert.equal(app.view()?.kind, "loading"); // 読み込み中と表示される
  await server.respondLoad(result);
}

// 起動して読み込み、支払いの画面へ進む。
export async function toPayment(app: App, server: FakeServer): Promise<void> {
  await launch(app, server);
  assert.equal(app.view()?.kind, "order");
  screenOf(app, "orderConfirm").proceedToPayment();
  assert.equal(app.view()?.screen, "payment"); // 支払いの画面へ遷移する
  assert.deepEqual(screenOf(app, "payment").view().methods, { kind: "list", options: paymentMethods }); // 支払い方法の一覧と、押せない支払うボタンが表示される
  assert.equal(screenOf(app, "payment").view().payButton, "disabled"); // 支払うボタンは押せない
}

// 支払い方法を選んで、支払うボタンを押す。応答は、まだ返さない。
export function chooseAndPay(app: App): void {
  const pay = screenOf(app, "payment");
  pay.chooseMethod(card);
  assert.deepEqual(screenOf(app, "payment").view().methods, { kind: "selected", method: card });
  assert.equal(screenOf(app, "payment").view().payButton, "enabled");
  void pay.pressPay();
  assert.equal(screenOf(app, "payment").view().status.kind, "sending");
}
