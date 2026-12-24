import { test } from "node:test";
import assert from "node:assert/strict";
import { chooseAndPay, screenOf, setup, toPayment } from "./helpers.ts";

// furumo: アプリを閉じる.利用者が完了の画面からアプリを閉じる #21a712
test("利用者が完了の画面からアプリを閉じる", async () => {
  const { app, server } = setup();
  await toPayment(app, server);
  chooseAndPay(app);
  await server.respondPay({ kind: "paid" });
  assert.deepEqual(app.view(), { screen: "complete", kind: "done" });
  screenOf(app, "complete").close();
  assert.equal(app.closed, true);
});
