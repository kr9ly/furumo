# 回帰テストの題材

このディレクトリの題材は、furumoの出力が変わったことを見つけるためにある。書き方を学ぶための見本ではない。見本は `samples/` にある。

## 書き方の手本にしない

題材のfurumospecは、furumoを試した利用者とエージェントが書いたものを、そのまま置いている。整った書き方とは限らない。`mutations/` には、わざと誤りを入れたfurumospecもある。

見本に無い書き方を含む題材を選んだ。`fresh`、`rule`、文字列の項目、`range`、時刻の項目、入力欄、いくつもの `decision`、`tx` が、その例である。

## 題材

| ディレクトリ | 題材 | 固定する出力 |
|---|---|---|
| `expense/spec` | 経費の申請 | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ、`src` と `test` と `testlib` に対する `drift` の報告 |
| `bike-rental/spec` | レンタサイクル | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `bike-rental/spec-initial` | レンタサイクルの初めの版 | `check`、`coverage` |
| `bike-rental/repro-exit-data` | 応答を待たずに終了する手順の再現 | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `bike-rental/mutations/*` | レンタサイクルに誤りを1つずつ入れた版 | `check`、`coverage` |
| `qr-payment/spec` | コード決済 | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `input-field/spec` | 入力欄の手順の再現 | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `photo-upload/spec` | 写真の保存（`tx` を使う） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `member-merge/spec` | 会員の統合（同じ種類の `entity` の `given` を2つ持つ `entry` と、それを `setup` で行うシナリオ） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/after-enum` | `entry` の結果に付く値を、`after` の `項目 is 値 when 条件` に列挙の値で書く | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/after-int` | `entry` の結果に付く値を、`after` の `項目 is 値 when 条件` に整数で書く | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/app-call` | アプリの画面が、結果に付く値のある `entry` を呼ぶ（範囲ごとの置き場） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/no-difference` | どの分岐先でも期待結果と事後条件が同じ判断（テスト設計仕様書の表の下と `coverage` で知らせる） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/case-order` | `no-difference` の `case` の順を入れ替えたもの（分岐先の期待結果は、集合として比べる） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/repeated-dest` | 同じ分岐先の条件の行が2つあり、テストケースが通る分岐先は1つの判断（知らせない） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/expect-post-pairs` | 期待結果の集合が同じで、期待結果と事後条件の組が違う判断（同値分割に出す） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/merge` | 会員の統合（`references` と `inverse`、関係で決まる `given`、`setup` で準備する関連端） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/merge-twice` | 会員の統合を2回 `setup` する（`as` と結ぶ行と `new`） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/nested-setup` | `setup` で指したシナリオが `setup` を持つ（内側の `setup` を外側の手順に展開する） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/key` | 店の端末と認証キー（関連端を付け替える操作） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/key-setup` | 関係で決まる `given`（`given 端末: キー.端末`）を持つトリガーの前に、同じ `entry` のシナリオを `setup` で行う（`setup` がエラーで終わる組を外す） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/slice-reference` | 状態のグラフで、スライスの外のstateを読むトリガー（画面が呼んで待つ `entry`）のあとも、関連端の値を組み合わせに残す（残さないと、ログインしているのに会員を指さない組み合わせができ、`never` のエラーが誤って出る） | `check`、`coverage` |
| `relations/group` | 会員とグループ（多重度 `*` の `add` と `remove`、右側を書かない `none` と `any`） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relations/membership` | 会員とグループを結ぶだけの所属（作ったかを `state` で書く） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/key` | `relations/key` に値の条件を足した題材（関係をたどった項目、結果に付く値） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/group` | `relations/group` に値の条件を足した題材（多重度 `*` の件数と合計、`add` のあとの件数） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/count` | 1つの経路で、`add` と `remove` の前と後の両方で件数を読む | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/nested` | 入れ子の `setup` で、前の手順の値をつなぐ | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/remove` | `remove` の前と後の両方で、件数と `any` を読む | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/add` | `add` の前と後の両方で、件数と `any` を読む | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/count-calc` | `add` の前と後の両方で、件数を足した数を読む | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/sum` | `add` の前と後の両方で、要素の合計を読む | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `relation-values/sum-remove` | `remove` の前と後の両方で、要素の合計を読む | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/after-state` | 結果に付く値が `state` で決まる（休館中は空の一覧）。`state` をデータ項目に対応づけて、`after` の条件に書く | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `same-result/after-state-cond` | 結果に付く値が `state` で決まる。`after` の条件に `state` の値を直接書く | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/lifecycle` | 会員の登録と退会、お気に入り、まとめて出荷（`create`、`delete`、`unique`、条件で選ぶ `given`、集合の `given`） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/delete-all` | `delete all` で関連端の指すレコードを消す | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/others` | 関連端の `move` の遷移元の `others` | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/member-cart` | 会員とカートの生成と削除（`0..1` の関連端の先を読む `given`） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/favorite` | 条件で選ぶ `given` でお気に入りを登録し解除する | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/unique` | `unique` を宣言した `entity` の登録と解除（`external` のレコードを指す） | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/set-bulk` | 集合の `given` のレコードをまとめて変える | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `records/move-all-ref` | 集合の `given` のレコードの関連端を `move all` で外してから消す | `check`、`coverage`、`views` の全部の種類、`drift` のハッシュ |
| `wait-order/third-while-two` | 2つの `entry` が待つあいだに、呼び出し元が待つのをやめた3つ目の `entry` の処理が終わる | `check`、`coverage` |
| `wait-order/two-waiting` | 2つの `entry` が同時にほかの `system` を待つ順番（片方が書いた途中の値を、もう片方の `move` が読む） | `check`、`coverage` |
| `wait-order/free-read` | 別の `entry` が決まった順番でしか書かない `state` を読んで分かれる（起きない順番のエラーを出さない） | `check`、`coverage` |
| `wait-order/unrelated-waits` | 読み書きする `state` が重ならない2つの `entry` の待ちが、3つ目の `entry` を通して結果を変える | `check`、`coverage` |
| `wait-order/chained-waits` | 3つの `entry` の待ちが順に重なる（同時に待つのは2つまで） | `check`、`coverage` |
| `wait-order/app-reads-state` | 画面がサーバーの `state` を `when` で直接読む | `check`、`coverage` |
| `wait-order/app-invariant` | 画面の `invariant` が、画面の `state` とサーバーの `state` の両方を読む | `check`、`coverage` |
| `never-values/*` | 判断の結果の `when` に書いた `never` を値の条件で解く検査の再現（`assume`、`after`、列挙、`priority`、`rule`、ほかの `system` の `entry` の結果） | `check`、`coverage` |

期待値は `expected/` にある。`views` は、範囲を付けない仕様書と、`system` ごとの仕様書の両方を置く。

呼び出し元の画面を書かないサーバーだけの仕様は、`testdata/large-shop` のサーバーの部分と `testdata/server-only` から組み立てる。`serveronly_test.go` の `TestServerOnlyOutput` が、`check` と `coverage` の出力を固定する。出し直しは `TestCorpus` と同じ環境変数を使う。

## 期待値の出し直し

テストは `cmd/furumo/corpus_test.go` の `TestCorpus` にある。`internal/model` の `TestCorpusVerified` は、題材を検証のモード（使い回した結果を求め直して比べる）で組み立てる。furumoを変えると、出力が期待値と違うことがある。意図した変更なら、`cmd/furumo` で次のコマンドを実行して期待値を出し直す。

```sh
FURUMO_REGEN_CORPUS=1 go test -run TestCorpus .
```

出し直したあとは、期待値の差分を読んでからコミットする。差分に意図しない変化があれば、furumoの側を直す。
