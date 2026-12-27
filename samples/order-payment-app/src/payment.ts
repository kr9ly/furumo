import type { Navigator } from "./app.ts";
import type { OrderServer } from "./server.ts";

export const paymentMethods = ["クレジットカード", "コンビニ払い"] as const;
export type PaymentMethod = (typeof paymentMethods)[number];

type Display =
  | { kind: "notSelected" }
  | { kind: "selected"; method: PaymentMethod }
  | { kind: "sending"; method: PaymentMethod }
  | { kind: "failed"; method: PaymentMethod };

// 支払いの画面で見えるものは、3つの部品から組み立てる。支払い方法の欄、支払うボタン、送信の状況の欄。
// 部品ごとに、表示の値を見て、自分の見え方を決める。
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
  private display: Display = { kind: "notSelected" };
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

  // furumo: アプリ.支払い.支払い方法を選ぶ #b1f56a
  chooseMethod(method: PaymentMethod): void {
    if (this.display.kind === "sending") return;
    this.display = { kind: "selected", method };
  }

  // furumo: アプリ.支払い.支払うボタンを押す #f78920
  pressPay(): Promise<void> {
    if (this.display.kind !== "selected") return Promise.resolve();
    return this.send(this.display.method);
  }

  // furumo: アプリ.支払い.もう1度試す #3a7bc4
  retry(): Promise<void> {
    // もう1度試すボタンは、通信できなかったときだけ表示される。
    if (this.display.kind !== "failed") return Promise.resolve();
    return this.send(this.display.method);
  }

  // furumo: アプリ.支払い.戻る #13585a
  back(): void {
    if (this.display.kind === "sending") return;
    this.nav.back();
  }

  // furumo: アプリ.支払い.支払いを送る #56085f
  private async send(method: PaymentMethod): Promise<void> {
    this.display = { kind: "sending", method };
    // furumo: アプリ.支払い.支払いを送る > 注文サーバー.注文の代金を支払う #dfb27e
    const result = await this.server.pay(this.orderId, method);
    if (!this.nav.isActive(this)) return; // 画面を離れたら、結果を捨てる
    switch (result.kind) {
      case "paid":
      case "alreadyPaid":
        this.nav.goComplete();
        return;
      case "cardDeclined":
        this.display = { kind: "notSelected" };
        this.nav.notify("cardDeclined");
        return;
      case "unreachable":
      case "unknown":
        this.display = { kind: "failed", method };
        return;
    }
  }

  view(): PaymentView {
    return { screen: "payment", methods: this.methodsPart(), payButton: this.payButtonPart(), status: this.statusPart() };
  }

  // 支払い方法の欄。送信中と、送れなかったときは、欄を出さない。
  private methodsPart(): MethodsPart {
    switch (this.display.kind) {
      // furumo: アプリ.支払い.表示.未選択 #c18f7d
      case "notSelected":
        return { kind: "list", options: paymentMethods };
      // furumo: アプリ.支払い.表示.選択済み #c69c8f
      case "selected":
        return { kind: "selected", method: this.display.method };
      default:
        return { kind: "hidden" };
    }
  }

  // 支払うボタン。押せるのは、支払い方法を選んだときだけ。
  private payButtonPart(): PayButtonPart {
    switch (this.display.kind) {
      // furumo: アプリ.支払い.表示.選択済み #c69c8f
      case "selected":
        return "enabled";
      // furumo: アプリ.支払い.表示.未選択 #c18f7d
      // furumo: アプリ.支払い.表示.送信中 #50941b
      // furumo: アプリ.支払い.表示.失敗 #732888
      case "notSelected":
      case "sending":
      case "failed":
        return "disabled";
    }
  }

  // 送信の状況の欄。送信中の知らせと、送れなかったときの知らせともう1度試すボタン。
  private statusPart(): StatusPart {
    switch (this.display.kind) {
      // furumo: アプリ.支払い.表示.送信中 #50941b
      case "sending":
        return { kind: "sending" };
      // furumo: アプリ.支払い.表示.失敗 #732888
      case "failed":
        return { kind: "failed", retryButton: true };
      default:
        return { kind: "none" };
    }
  }

}
