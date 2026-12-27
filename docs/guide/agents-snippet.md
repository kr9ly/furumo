このリポジトリは、利用者の操作と、サーバーの処理について、どの状態のときに、何が起きて、どの結果になるかを、`spec/` の下の `.furumospec` のファイルに書く。このファイルをfurumospecと呼ぶ。

- 操作、画面に見えるもの、処理の結果、状態の変わり方を、足すか変えるときは、コードより先に、furumospecを直す
- 書き方は、いまあるfurumospecを見る。分からない構文は `furumo reference` で引く
- `spec/` の下にfurumospecが1つも無いときは、`furumo guide` を実行して、その説明に従って、最初から書く
- 完了の条件は、`furumo check spec/` がエラーを報告しない、`furumo coverage spec/` の `neither` が全部0で「path(s) end without reaching a scenario」の行が出ない、`furumo drift -code . spec/` が何も報告しない、テストが通る、の4つ
- 次のことは、自分で決めずに、人に確認する。`furumo check` の警告（`warning:` で始まる行）を、そのままにするか。テストしない分岐。直し方で、利用者に見える動きが変わるエラー。E2Eテスト（アプリとサーバーの両方をテスト対象にするテスト）で、どのシナリオを実行するか。仕様書を、どのまとまりでファイルに分けるか
