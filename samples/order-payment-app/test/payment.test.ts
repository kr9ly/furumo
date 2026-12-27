import { test } from "node:test";
import assert from "node:assert/strict";
import { card, chooseAndPay, screenOf, setup, toPayment } from "./helpers.ts";
import { paymentMethods } from "../src/payment.ts";
import type { PayResult } from "../src/server.ts";

const choose = { screen: "payment", methods: { kind: "list", options: paymentMethods }, payButton: "disabled", status: { kind: "none" } };
const ready = { screen: "payment", methods: { kind: "selected", method: card }, payButton: "enabled", status: { kind: "none" } };
const sending = { screen: "payment", methods: { kind: "hidden" }, payButton: "disabled", status: { kind: "sending" } };
const failed = { screen: "payment", methods: { kind: "hidden" }, payButton: "disabled", status: { kind: "failed", retryButton: true } };

// furumo: 注文の支払いをする.利用者が支払い方法を選ぶ #2b0935
test("利用者が支払い方法を選ぶ", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  assert.deepEqual(app.view(), choose);
  screenOf(app, "payment").chooseMethod(card);
  assert.deepEqual(app.view(), ready);
});

// furumo: 注文の支払いをする.利用者が支払い方法を選び直す #578654
test("利用者が支払い方法を選び直す", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  screenOf(app, "payment").chooseMethod("コンビニ払い");
  screenOf(app, "payment").chooseMethod(card);
  assert.deepEqual(app.view(), ready);
});

// furumo: 注文の支払いをする.通信できなかったあとで支払い方法を選び直す #f59c11
test("通信できなかったあとで支払い方法を選び直す", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  await server.respondPay({ kind: "unreachable" });
  assert.deepEqual(app.view(), failed);
  screenOf(app, "payment").chooseMethod(card);
  assert.deepEqual(app.view(), ready);
});

// furumo: 注文の支払いをする.送信中に支払い方法を選んでも何も起きない #85f4f4
test("送信中に支払い方法を選んでも何も起きない", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  screenOf(app, "payment").chooseMethod("コンビニ払い");
  assert.deepEqual(app.view(), sending);
});

// 支払うボタンを押して、応答を返す。完了の画面へ進むかどうかを返す。
async function payWith(result: PayResult) {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  assert.deepEqual(server.pays.map((p) => p.method), [card]);
  await server.respondPay(result);
  return app;
}

// furumo: 注文の支払いをする.利用者が注文の支払いをする #e56e11
test("利用者が注文の支払いをする", async () => {
  const app = await payWith({ kind: "paid" });
  assert.deepEqual(app.view(), { screen: "complete", kind: "done" }); // 完了の画面へ遷移し、支払いが完了したと表示される
  // 支払いの画面は残っていない（go replace）。完了の画面の下は、注文の確認の画面。
  app.back();
  assert.equal(app.view()?.screen, "orderConfirm");
});

// furumo: 注文の支払いをする.すでに支払い済みだった注文で完了の画面へ進む #b38adc
test("すでに支払い済みだった注文で完了の画面へ進む", async () => {
  const app = await payWith({ kind: "alreadyPaid" });
  assert.deepEqual(app.view(), { screen: "complete", kind: "done" }); // 完了の画面へ遷移し、支払いが完了したと表示される
});

// furumo: 注文の支払いをする.カードが使えずに支払い方法を選び直す #645549
test("カードが使えずに支払い方法を選び直す", async () => {
  const app = await payWith({ kind: "cardDeclined" });
  assert.deepEqual(app.view(), choose);
  assert.deepEqual(app.notices, ["cardDeclined"]);
});

// furumo: 注文の支払いをする.通信できずに支払えない #a2b3ee
test("通信できずに支払えない", async () => {
  const app = await payWith({ kind: "unreachable" });
  assert.deepEqual(app.view(), failed);
});

// furumo: 注文の支払いをする.支払えたかどうかが分からない #98f2aa
test("支払えたかどうかが分からない", async () => {
  const app = await payWith({ kind: "unknown" });
  assert.deepEqual(app.view(), failed);
});

// furumo: 注文の支払いをする.支払い方法を選ぶ前は支払うボタンを押せない #423320
test("支払い方法を選ぶ前は支払うボタンを押せない", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  await screenOf(app, "payment").pressPay();
  assert.deepEqual(app.view(), choose);
  assert.equal(server.pays.length, 0);
});

// furumo: 注文の支払いをする.送信中に支払うボタンを押しても何も起きない #ec2f46
test("送信中に支払うボタンを押しても何も起きない", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  await screenOf(app, "payment").pressPay();
  assert.deepEqual(app.view(), sending);
  assert.equal(server.pays.length, 1);
});

// furumo: 注文の支払いをする.通信できなかったあとは支払うボタンでは送らない #bfada2
test("通信できなかったあとは支払うボタンでは送らない", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  await server.respondPay({ kind: "unreachable" });
  await screenOf(app, "payment").pressPay();
  assert.deepEqual(app.view(), failed);
  assert.equal(server.pays.length, 0);
});

// 支払いを1度、通信できずに失敗させてから、もう1度試すボタンを押して、応答を返す。
async function retryWith(result: PayResult) {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  await server.respondPay({ kind: "unreachable" });
  assert.deepEqual(app.view(), failed);
  void screenOf(app, "payment").retry();
  assert.deepEqual(app.view(), sending);
  assert.deepEqual(server.pays.map((p) => p.method), [card]);
  await server.respondPay(result);
  return app;
}

// furumo: 注文の支払いをする.もう1度試して支払う #f105a3
test("もう1度試して支払う", async () => {
  const app = await retryWith({ kind: "paid" });
  assert.deepEqual(app.view(), { screen: "complete", kind: "done" }); // 完了の画面へ遷移し、支払いが完了したと表示される
});

// furumo: 注文の支払いをする.もう1度試すと支払い済みだった #ece4ea
test("もう1度試すと支払い済みだった", async () => {
  const app = await retryWith({ kind: "alreadyPaid" });
  assert.deepEqual(app.view(), { screen: "complete", kind: "done" }); // 完了の画面へ遷移し、支払いが完了したと表示される
});

// furumo: 注文の支払いをする.もう1度試すとカードが利用不可 #5ff817
test("もう1度試すとカードが利用不可", async () => {
  const app = await retryWith({ kind: "cardDeclined" });
  assert.deepEqual(app.view(), choose);
  assert.deepEqual(app.notices, ["cardDeclined"]);
});

// furumo: 注文の支払いをする.もう1度試しても通信できない #9ae98c
test("もう1度試しても通信できない", async () => {
  const app = await retryWith({ kind: "unreachable" });
  assert.deepEqual(app.view(), failed);
});

// furumo: 注文の支払いをする.支払いの画面から注文の確認の画面へ戻る #593ef2
test("支払いの画面から注文の確認の画面へ戻る", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  screenOf(app, "payment").back();
  assert.equal(app.view()?.screen, "orderConfirm");
});

// furumo: 注文の支払いをする.送信中は注文の確認の画面へ戻れない #9c3bce
test("送信中は注文の確認の画面へ戻れない", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  screenOf(app, "payment").back();
  assert.deepEqual(app.view(), sending);
});
