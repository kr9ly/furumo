# state: `entity`、`state`、`given`

## `state`

```furumospec
actor 管理者

shape 同じプロセスの中 { }

system 倉庫 as 同じプロセスの中 {
  entity 注文 {
    state 状況: 受付 { describe "注文を受け付けた" }
              | 確定 {
                  describe "注文が確定した"
                  state 発送: まだ { describe "まだ発送していない" }
                            | 済み { describe "発送した" }
                }
              | 取り消し済み {
                  describe "注文が取り消されている"
                  external "顧客の窓口の仕組みが、いつでも取り消す。このfurumospecには書かない"
                }

    many 明細 {
      state 状態: 仮 {
                  describe "仮の明細"
                  external "利用者のアプリが、明細を足す。このfurumospecには書かない"
                }
                | 済み { describe "確定した明細" }
    }
  }

  entry 確定する command by 管理者 {
    given 注文: 注文 "確定する注文"

    when 注文.状況 is 確定 | 取り消し済み { fail 確定できない }
    when 注文.状況 is 受付 {
      when none 注文.明細.状態 is 仮 { fail 明細が無い }
      when any 注文.明細.状態 is 仮 {
        move all 注文.明細.状態: 仮 to 済み
        move 注文.状況: 受付 to 確定
        result 確定した
      }
    }

    invariant 注文.状況 is 確定 implies none 注文.明細.状態 is 仮
  }

  entry 発送する command by 管理者 {
    given 注文: 注文 "発送する注文"

    when 注文.状況 is 受付 | 取り消し済み { fail 発送できない }
    when 注文.状況 is 確定 and 注文.発送 is 済み { result 発送済みだった }
    when 注文.状況 is 確定 and 注文.発送 is まだ {
      move 注文.発送: まだ to 済み
      result 発送した
    }
  }
}
```

- `state 名前: 値 | 値 | …` と書く。名前は省けない。1つだけのときも付ける。同時に1つの値だけを取る
- `entity` にも `screen` にも、`state` をいくつでも並べてよい。並べた `state` は、全部が同時にあり、それぞれが1つの値を取る（商品の画面に、表示の `state` と、お気に入りの `state`）
- 最初に書いた値が、初期値
- 値に `{ }` を付けると、その値の間だけ存在する `state` を中に書ける（上の「発送」）。中に並べた `state` は、全部が同時に存在する。その値に入ると、中の `state` は初期値になる
- 生成と削除は、「無い」のような値を持たせて書く。生成は `move 鍵.登録: 無い to 登録済み`
- `entity` は、`state` を持つもの。`system` のブロックに書く。`system` の直下に `state` は書けない。画面の `state` は `screen` に書く（`furumo guide screen`）

## 値の `describe`

- 値の `{ }` の中の `describe "…"` は、その値がどういう状況かの文。furumoが生成するテスト仕様書の、事前条件と事後条件の文になる。`注文.状況 is 受付` は「注文を受け付けた」と載る
- `usecase` の `case` の条件に出る値に `describe` が無いと、furumoが指摘する。仕様書に、`state` の名前と値の名前がそのまま出る
- `many` の値の `describe` は、名詞の形で書く。「出庫済みの商品」。仕様書は「出庫済みの商品が、1件以上ある」のように、件数の言い方を足す
- `show`（利用者に見えるもの）とは別。画面の値には、両方を書いてよい

## `many`

- `entity` の中に `many 名前 { state … }` と書くと、その種類の子を複数持つ
- 条件は `none`（1件も無い）、`any`（1件以上ある）、`all`（全部がそう。0件のときも成り立つ）。`when none 注文.明細.状態 is 仮`
- `move all 注文.明細.状態: 仮 to 済み` は、その値のものを全部移す。1件も無ければ、何も起きない
- 件数は持たない。「ちょうど2件」は書けない
- 子は、最初は1件も無い。子ができることは、最初の値に `external "理由"` を書いて表す（上の例では、明細の「仮」に書いている）。書かなければ、その値の子はできない

## `given`

- トリガーに登場する `entity` の1件に、`given 名前: entity "説明"` で名前を付ける。説明は省けない。1件しか登場しないときも書く
- `entry`、`process`、`on` の先頭に書く。`screen` の直下に書くと、その `screen` の全部のトリガーで使える
- `state` は `注文.状況` のように、`given` の名前と `.` でつないで参照する。`many` の子は `注文.明細.状態`
- ほかの `system` の `entity` は、`given 注文: データベース.注文 "…"`
- 同じ `entity` の `given` を2つ書くと、furumoは、同じ1件の場合と別の1件の場合の両方を探索する。分けるときは `when 前の鍵 is 送られた鍵 { … }` と `when 前の鍵 is not 送られた鍵 { … }` を並べる。同じ1件にならないなら `when 前の鍵 is 送られた鍵 { never "理由" }`

## `external`

- 値の `{ }` の中の `external "理由"` は、furumospecに書いていない処理で、いつでもその値になりうることを表す。検査は、なる場合とならない場合の両方を探索する
- 書かないと、furumospecの中の誰もその値に入れない場合、furumoは、その値を到達できないものとして扱い、「入る遷移が無い」と指摘する

## `invariant`

- `invariant 条件 implies 条件` は、トリガーが終わった時点で成り立つべき関係。`entry` か `screen` の中に書く。途中では破れていてよい
- 式は `when` の条件と同じ（`is`、`|`、`and`、`or`、`( )`、`none` / `any` / `all`）に、`implies` を足したもの
- furumoは、破る経路を探し、見つかればエラーにする
