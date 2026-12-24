import type { OrderServer } from "./server.ts";
import { OrderConfirmScreen } from "./order-confirm.ts";
import { PaymentScreen } from "./payment.ts";
import { CompleteScreen } from "./complete.ts";

// 画面は、DOMに依存しない。状態を持ち、利用者の操作をメソッドで受け取り、いま見えているものを view で返す。
// 描画する側は、view の結果を描き、操作をメソッドへ渡す。

export type Screen = OrderConfirmScreen | PaymentScreen | CompleteScreen;

export type View = ReturnType<Screen["view"]>;

// 画面の遷移の受け口。画面は、ほかの画面を直接作らずに、これを通して遷移する。
export interface Navigator {
  goPayment(orderId: string): void;
  goComplete(): void;
  back(): void;
  exit(): void;
  isActive(screen: Screen): boolean;
  notify(message: Notice): void;
}

// その時点で1回だけ見せるもの。画面の状態には残らない。
export type Notice = "cardDeclined";

export class App implements Navigator {
  private stack: Screen[] = [];
  readonly notices: Notice[] = [];
  private readonly server: OrderServer;

  constructor(server: OrderServer) {
    this.server = server;
  }

  get screen(): Screen | undefined {
    return this.stack[this.stack.length - 1];
  }

  get closed(): boolean {
    return this.stack.length === 0;
  }

  view(): View | undefined {
    return this.screen?.view();
  }

  // furumo: アプリ.起動する #4f170b
  launch(): Promise<void> {
    // 使っている途中の起動は、アプリを終了させて起動し直す場合にあたる。
    this.stack = [];
    return this.open(new OrderConfirmScreen(this.server, this));
  }

  goPayment(orderId: string): void {
    void this.open(new PaymentScreen(this.server, this, orderId));
  }

  // 支払いの画面を取り除いてから、完了の画面を表示する。完了の画面から、支払いの画面へは戻らない。
  goComplete(): void {
    this.stack.pop();
    void this.open(new CompleteScreen(this));
  }

  back(): void {
    this.stack.pop();
  }

  exit(): void {
    this.stack = [];
  }

  isActive(screen: Screen): boolean {
    return this.screen === screen;
  }

  notify(message: Notice): void {
    this.notices.push(message);
  }

  // 画面を表示して、画面が自分で始める処理を始める。返すPromiseは、その処理が終わると解決する。
  private open(screen: Screen): Promise<void> {
    this.stack.push(screen);
    return screen.started();
  }
}
