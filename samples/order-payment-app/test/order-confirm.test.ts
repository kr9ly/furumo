import { test } from "node:test";
import assert from "node:assert/strict";
import { launch, loaded, order, screenOf, setup } from "./helpers.ts";

// furumo: 注文を確認する.利用者が注文の内容を確かめる #62002d
test("利用者が注文の内容を確かめる", async () => {
  const { app, server } = setup();
  await launch(app, server, loaded);
  assert.deepEqual(app.view(), { screen: "orderConfirm", kind: "order", order, proceedButton: true });
});

// furumo: 注文を確認する.通信できずに注文を読み込めない #8572fb
test("通信できずに注文を読み込めない", async () => {
  const { app, server } = setup();
  await launch(app, server, { kind: "unreachable" });
  assert.deepEqual(app.view(), { screen: "orderConfirm", kind: "loadFailed", reloadButton: true });
});

// furumo: 注文を確認する.読み込み直して注文の内容を確かめる #d4b751
test("読み込み直して注文の内容を確かめる", async () => {
  const { app, server } = setup();
  await launch(app, server, { kind: "unreachable" });
  assert.equal(app.view()?.kind, "loadFailed");
  void screenOf(app, "orderConfirm").reload();
  assert.equal(app.view()?.kind, "loading");
  await server.respondLoad(loaded);
  assert.deepEqual(app.view(), { screen: "orderConfirm", kind: "order", order, proceedButton: true });
});

// furumo: 注文を確認する.読み込み直しても注文を読み込めない #0f898c
test("読み込み直しても注文を読み込めない", async () => {
  const { app, server } = setup();
  await launch(app, server, { kind: "unreachable" });
  void screenOf(app, "orderConfirm").reload();
  assert.equal(app.view()?.kind, "loading");
  await server.respondLoad({ kind: "unreachable" });
  assert.deepEqual(app.view(), { screen: "orderConfirm", kind: "loadFailed", reloadButton: true });
});

// furumo: 注文を確認する.利用者が支払いへ進む #9d205b
test("利用者が支払いへ進む", async () => {
  const { app, server } = setup();
  await launch(app, server, loaded);
  screenOf(app, "orderConfirm").proceedToPayment();
  assert.equal(app.view()?.screen, "payment");
});
