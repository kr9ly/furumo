import type { Navigator } from "./app.ts";

export type CompleteView = { screen: "complete"; kind: "done" };

// 完了の画面。
export class CompleteScreen {
  private readonly nav: Navigator;

  constructor(nav: Navigator) {
    this.nav = nav;
  }

  started(): Promise<void> {
    return Promise.resolve();
  }

  // furumo: アプリ.完了.閉じる #745c80
  close(): void {
    this.nav.exit();
  }

  // furumo: アプリ.完了 #9ebe03
  view(): CompleteView {
    return { screen: "complete", kind: "done" };
  }
}
