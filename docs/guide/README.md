# furumo guide

furumospecは、拡張子 `.furumospec` のファイル。利用者の操作とサーバーの処理について、どの状態のときに何が起きて、どの結果になるかを、起こりうる場合の全部について書く。画面、サーバー、外部のサービスは、それぞれ `system` として書く。

furumoは、furumospecを検査し、人が読む仕様書（シーケンス図、画面遷移図、テスト仕様書など）を生成する。コードのコメントに置いたマーカーとfurumospecの乖離も報告する。furumospecはAIが書き、人は生成した仕様書を読む。識別子は、仕様書を読む人の言葉（日本語なら日本語）で書く。

## 作業の順番

する側は3つ。エージェント（このページを読むAI）、人（エージェントに仕事を頼み、生成した仕様書を読む人）、furumo（コマンド）。furumoは、エージェントがfurumospecに書いた、操作ごとの動きと結果を、人が確認するための道具。人が決めることを、エージェントが自分で片づけない。

| 順 | エージェントがすること | 人に確認すること |
|---|---|---|
| 1 | furumospecを書く。furumoは、コマンドに渡したディレクトリの下の `.furumospec` を、全部まとめて読む | 要件に書いていない動きは、決めてもらう。答えを待たずに自分で決めて書いた動きは、決めた所に `@todo` で「人に確認していない」と、何を決めたかを書く。未決事項の一覧（`furumo views open-issues`）に載る |
| 2 | `furumo check <furumospecのディレクトリ>` を実行し、エラーを直す | 直し方で、利用者に見える動きが変わるエラーは、直し方を選んでもらう。警告（エラーではない報告。`check` の終了コードを変えない）は、そのままにするか直すかを決めてもらう。そのままにするなら、理由をアノテーションに書く |
| 3 | `furumo coverage <furumospecのディレクトリ>` を実行し、`scenario` も `untested` も無い分岐に、`scenario` を書く | テストしない分岐を決めてもらい、理由を `untested` に書く。「decision … so no test can tell its results apart」の行は、その判断のどの結果でも、期待結果と事後条件が同じになることを示す。人に報告し、違いを結果の名前か `after` に書くか、理由をアノテーションに書くかを決めてもらう。「no test data meets」の行は、その条件を確かめるテストデータが無いことを示す。`scenario` を足すか、テストしないかを人に決めてもらう |
| 4 | `furumo views <種類> <furumospecのディレクトリ>` で仕様書を生成する。`check` のエラーがあるあいだは、仕様書は出ない。`group` を書いたときは、テスト仕様書（`scenario-tests`）とシーケンス図（`sequences`）に `-out <ディレクトリ>` を付ける。`group` ごとのファイルと、目次の `README.md` ができる。`group` を書かないときは、種類の名前のファイルに書き出す。`-system` を付けたものは、`docs/scenario-tests.server.md` のように、その `system` を表す語を付ける（E2Eテストは `docs/scenario-tests.md`。`test-data` も同じ形。`test-design` は `-system` を付けたときだけ出る）。テスト仕様書の手順が、そのとおりに実施できるかを、自分で読んで確認する。画面の構成（`screens`）は、画面の入れ子だけを載せる。表示とボタンは、テスト仕様書で読む | 仕様書を読んで、作りたいものと合っているかを確認してもらう。テスト設計仕様書（`test-design`）では、境界値がどちらの同値パーティションに入るかを、要件と照らして確認してもらう。未決事項の一覧（`open-issues`）に載った点を、決めてもらう |
| 5 | コードとテストを書き、マーカーを置く。`furumo drift -code <コードのディレクトリ> <furumospecのディレクトリ>` を実行し、報告が無くなるまで直す | |

完了の条件は、次の4つ。

- `furumo check` が、エラーを報告しない
- `furumo coverage` の `neither` が、全部0で、「path(s) end without reaching a scenario」の行が出ない
- `furumo drift` が、何も報告しない
- テストが通る

## 話題
エージェントは、要る話題のページを `furumo guide <話題>` で読む。最初から書くときは、どの話題も要るので、上から順に全部読む。順番は、あとの話題が、前の話題で書いたものを使う順にしてある。サーバーだけを書くときは、`screen` と `go` と、`paths` の別の画面から戻る経路の節は読まなくてよい。

- `files`: ファイルの置き方、文の区切り、コメント、アノテーション、`describe`、名前の付け方。どの話題の例も、この規則で書いてある
- `system`: `system`、`shape`、`actor`、`entry`、`operation`、`decision`。ほかの全部を、この骨組みの中に書く
- `state`: `entity`、`state`、値の入れ子、`many`、`given`、`external`、`invariant`。`system` の中に置き、`when` と `move` が使う
- `relations`: レコードのあいだの関係（`references`、多重度、`inverse`、関係で決める `given`、`null`、`add` と `remove`、結ぶだけのレコード）。`state` で書いた `entity` に、ほかのレコードを指す関連端を足す
- `records`: レコードの生成と削除（`create`、`delete`、無いかもしれない `given`、`external` の `entity`）。`relations` のあとに読む
- `when`: 条件の分岐（`when`、`never`）と、`state` の遷移（`move`。遷移元の値の中の条件、中の中の値を入れ子で決める書き方を含む）。`state` を使い、`call` の結果の受け取りも同じ形で書く
- `call`: 呼び出し（`call`）と結果の受け取り、`result` と `fail`、`cancel` と `when cancel`、`policy`、`send`、`process`、`tx`、`idempotent`。`entry` と画面の `on`、`do` の中身になる
- `screen`: 画面（`screen`、`on`、`do`、`show`、値の中の `state` に入ったときに見えるもの、`ignore`、入れ子の画面）。`state`、`when`、`call` を使う
- `go`: 画面の遷移（`go push`、`go replace`、`go back`、`go reset`、`go exit`）、戻ったときの値（`leave to`。外側の `state` の値へ戻す `leave to 状態: 値` を含む）、アプリが終了したあとに残る `entity`（`exit keep`、`exit reset`）。`screen` で書いた画面に、画面遷移を書く
- `usecase`: `usecase`、`from`、`case`（`case` の並びが聞く分岐を通らない経路の扱いを含む）、`scenario`、`untested`、`manual`、`group`。書いた画面と `entry` の操作を、ユースケースのトリガーに選ぶ。テスト仕様書の手順がおかしいときにも読む
- `paths`: 別の画面から戻る経路と、`cancel` でキャンセルする経路のシナリオ、事前に実行する操作（`setup`、`meanwhile`）。`usecase` で書いたシナリオに足す
- `e2e`: E2Eテスト（アプリとサーバーの両方をテスト対象にするテスト）で実行するシナリオの選び方、`setup` で事前に実行する操作と、そのレコードとあとの `given` の結び方、E2Eテストで実行する経路の条件。`usecase` で `scenario` を書いたあとに読む
- `values`: `values` のブロック（`item`、テスト条件、`priority`、`after`、`assume`）。分岐のうち、値で決まるものに条件を付ける。`state` と `call` の結果を使い、`usecase` のシナリオを書いたあとに読む
- `value-types`: `values` のブロックの項目の型（一覧、文字列と `rule`、月と日と時刻と `range`、`bound`、型ごとの観点）。`values` で書いた項目に、型を足す
- `value-records`: 同じ種類の `given` が2つある操作の値と、関連端の先の値の書き方、テストデータの列、前の手順の値をつなぐ条件。`values` と `relations` のあとに読む
- `check`: `check` と `coverage` の出力の読み方、警告を意図どおりとして残す方法。書き終えて、検査を流すときに読む
- `marker`: コードとテストのマーカー、`drift` の出力の読み方。コードを書くときに読む
