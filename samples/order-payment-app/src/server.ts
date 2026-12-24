// 注文サーバーとのやりとり。アプリは、このインターフェースを通して呼び出す。
// テストでは、応答を返す時点を決められるものに差し替える。

export type Order = {
  id: string;
  items: { name: string; price: number }[];
  total: number;
};

// 通信の失敗。furumospecの shape ネットワーク越し の「通信できない」と「成否が分からない」にあたる。
export type NetworkFailure = { kind: "unreachable" } | { kind: "unknown" };

export type LoadOrderResult = { kind: "loaded"; order: Order } | NetworkFailure;

export type PayResult =
  | { kind: "paid" }
  | { kind: "alreadyPaid" }
  | { kind: "cardDeclined" }
  | NetworkFailure;

export interface OrderServer {
  loadOrder(): Promise<LoadOrderResult>;
  pay(orderId: string, method: string): Promise<PayResult>;
}
