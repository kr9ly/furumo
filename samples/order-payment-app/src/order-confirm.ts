import type { Navigator } from "./app.ts";
import type { Order, OrderServer } from "./server.ts";

type Load =
  | { kind: "notYet" }
  | { kind: "loading" }
  | { kind: "loaded"; order: Order }
  | { kind: "failed" };

export type OrderConfirmView =
  | { screen: "orderConfirm"; kind: "loading" }
  | { screen: "orderConfirm"; kind: "order"; order: Order; proceedButton: true }
  | { screen: "orderConfirm"; kind: "loadFailed"; reloadButton: true };

// 注文の確認の画面。
export class OrderConfirmScreen {
  private load: Load = { kind: "notYet" };
  private readonly server: OrderServer;
  private readonly nav: Navigator;

  constructor(server: OrderServer, nav: Navigator) {
    this.server = server;
    this.nav = nav;
  }

  // furumo: アプリ.注文確認.最初に読み込む #353c19
  started(): Promise<void> {
    if (this.load.kind !== "notYet") return Promise.resolve();
    return this.loadOrder();
  }

  // furumo: アプリ.注文確認.注文を読み込む #042f5e
  private async loadOrder(): Promise<void> {
    if (this.load.kind !== "notYet" && this.load.kind !== "failed") return;
    this.load = { kind: "loading" };
    // furumo: アプリ.注文確認.注文を読み込む > 注文サーバー.注文を読み込む #0b5fb2
    const result = await this.server.loadOrder();
    if (!this.nav.isActive(this)) return; // 画面を離れたら、結果を捨てる
    switch (result.kind) {
      case "loaded":
        this.load = { kind: "loaded", order: result.order };
        return;
      case "unreachable":
      case "unknown":
        this.load = { kind: "failed" };
        return;
    }
  }

  // furumo: アプリ.注文確認.読み込み直す #251d55
  reload(): Promise<void> {
    // 読み込み直すボタンは、読み込めなかったときだけ表示される。
    if (this.load.kind !== "failed") return Promise.resolve();
    return this.loadOrder();
  }

  // furumo: アプリ.注文確認.支払いへ進む #05620e
  proceedToPayment(): void {
    // 支払いへ進むボタンは、注文の内容を読み込めたときだけ表示される。
    if (this.load.kind !== "loaded") return;
    this.nav.goPayment(this.load.order.id);
  }

  view(): OrderConfirmView {
    switch (this.load.kind) {
      // 表示した時点で、すぐ読み込み中になる。まだ読み込んでいないときも、読み込み中と同じに描く。
      // furumo: アプリ.注文確認.読み込み状態.読み込み前 #980817
      // furumo: アプリ.注文確認.読み込み状態.読み込み中 #980817
      case "notYet":
      case "loading":
        return { screen: "orderConfirm", kind: "loading" };
      // furumo: アプリ.注文確認.読み込み状態.読み込み済み #591894
      case "loaded":
        return { screen: "orderConfirm", kind: "order", order: this.load.order, proceedButton: true };
      // furumo: アプリ.注文確認.読み込み状態.読み込み失敗 #1448e5
      case "failed":
        return { screen: "orderConfirm", kind: "loadFailed", reloadButton: true };
    }
  }
}
