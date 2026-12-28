import type { Navigator } from "./app.ts";
import type { OrderServer } from "./server.ts";

export const paymentMethods = ["クレジットカード", "コンビニ払い"] as const;
export type PaymentMethod = (typeof paymentMethods)[number];

// 支払い方法を選んだか。送信の状態は、支払い方法を選んだあとにだけある。
type Payment = { kind: "notSelected" } | { kind: "selected"; method: PaymentMethod; send: SendState };

type SendState = "notSent" | "sending" | "failed";

// 支払いの画面で見えるものは、3つの部品から組み立てる。支払い方法の欄、支払うボタン、送信の状況の欄。
// 部品ごとに、支払い方法と送信の状態を見て、自分の見え方を決める。
export type MethodsPart =
  | { kind: "list"; options: readonly PaymentMethod[] } // 支払い方法の一覧
  | { kind: "selected"; method: PaymentMethod } // 選んだ支払い方法
  | { kind: "hidden" };

export type PayButtonPart = "enabled" | "disabled";

export type StatusPart =
  | { kind: "none" }
  | { kind: "sending" } // 支払いを送信中という知らせ
  | { kind: "failed"; retryButton: true }; // 支払いを終えられなかったという知らせと、もう1度試すボタン

export type PaymentView = {
  screen: "payment";
  methods: MethodsPart;
  payButton: PayButtonPart;
  status: StatusPart;
};

// 支払いの画面。
export class PaymentScreen {
  private payment: Payment = { kind: "notSelected" };
  private readonly server: OrderServer;
  private readonly nav: Navigator;
  private readonly orderId: string;

  constructor(server: OrderServer, nav: Navigator, orderId: string) {
    this.server = server;
    this.nav = nav;
    this.orderId = orderId;
  }

  // 画面が自分で始める処理は無い。
  started(): Promise<void> {
    return Promise.resolve();
  }

  // furumo: アプリ.支払い.支払い方法を選ぶ #422be4
  chooseMethod(method: PaymentMethod): void {
    if (this.payment.kind === "selected" && this.payment.send === "sending") return;
    this.payment = { kind: "selected", method, send: "notSent" };
  }

  // furumo: アプリ.支払い.支払うボタンを押す #a4e236
  pressPay(): Promise<void> {
    if (this.payment.kind !== "selected" || this.payment.send !== "notSent") return Promise.resolve();
    return this.send(this.payment.method);
  }

  // furumo: アプリ.支払い.もう1度試す #93c495
  retry(): Promise<void> {
    // もう1度試すボタンは、通信できなかったときだけ表示される。
    if (this.payment.kind !== "selected" || this.payment.send !== "failed") return Promise.resolve();
    return this.send(this.payment.method);
  }

  // furumo: アプリ.支払い.戻る #338152
  back(): void {
    if (this.payment.kind === "selected" && this.payment.send === "sending") return;
    this.nav.back();
  }

  // furumo: アプリ.支払い.支払いを送る #a18e55
  private async send(method: PaymentMethod): Promise<void> {
    this.payment = { kind: "selected", method, send: "sending" };
    // furumo: アプリ.支払い.支払いを送る > 注文サーバー.注文の代金を支払う #90aae0
    const result = await this.server.pay(this.orderId, method);
    if (!this.nav.isActive(this)) return; // 画面を離れたら、結果を捨てる
    switch (result.kind) {
      case "paid":
      case "alreadyPaid":
        this.nav.goComplete();
        return;
      case "cardDeclined":
        this.payment = { kind: "notSelected" };
        this.nav.notify("cardDeclined");
        return;
      case "unreachable":
      case "unknown":
        this.payment = { kind: "selected", method, send: "failed" };
        return;
    }
  }

  view(): PaymentView {
    return { screen: "payment", methods: this.methodsPart(), payButton: this.payButtonPart(), status: this.statusPart() };
  }

  // 支払い方法の欄。送信中と、送れなかったときは、欄を出さない。
  private methodsPart(): MethodsPart {
    switch (this.payment.kind) {
      // furumo: アプリ.支払い.支払い方法.未選択 #c18f7d
      case "notSelected":
        return { kind: "list", options: paymentMethods };
      // furumo: アプリ.支払い.支払い方法.選択済み #02cdfd
      case "selected":
        switch (this.payment.send) {
          // furumo: アプリ.支払い.送信状態.送信前 #c69c8f
          case "notSent":
            return { kind: "selected", method: this.payment.method };
          default:
            return { kind: "hidden" };
        }
    }
  }

  // 支払うボタン。押せるのは、支払い方法を選んで、まだ送信していないときだけ。
  private payButtonPart(): PayButtonPart {
    // furumo: アプリ.支払い.支払い方法.未選択 #c18f7d
    if (this.payment.kind === "notSelected") return "disabled";
    switch (this.payment.send) {
      // furumo: アプリ.支払い.送信状態.送信前 #c69c8f
      case "notSent":
        return "enabled";
      // furumo: アプリ.支払い.送信状態.送信中 #50941b
      // furumo: アプリ.支払い.送信状態.送信失敗 #732888
      case "sending":
      case "failed":
        return "disabled";
    }
  }

  // 送信の状況の欄。送信中の知らせと、送れなかったときの知らせともう1度試すボタン。
  private statusPart(): StatusPart {
    if (this.payment.kind === "notSelected") return { kind: "none" };
    switch (this.payment.send) {
      // furumo: アプリ.支払い.送信状態.送信中 #50941b
      case "sending":
        return { kind: "sending" };
      // furumo: アプリ.支払い.送信状態.送信失敗 #732888
      case "failed":
        return { kind: "failed", retryButton: true };
      default:
        return { kind: "none" };
    }
  }
}
