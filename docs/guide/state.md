# state: `entity`、`state`、`given`

このページは、`entity` が持つ値（`state`）と、値の説明と、トリガーに登場する `entity` に名前を付ける書き方の規則を、1つずつ並べる。規則ごとに、その規則の行だけを抜き出した例を付ける。例の全体は、ページの最後にある。

## `entity` と `state`

### `entity` に、状況を表す値を持たせる

`system` の中に `entity 名前 { state 名前: 値 | 値 | … }` と書く。`state` の名前は省けない。1つの `entity` は、1つの `state` につき、同時に1つの値だけを取る。

```furumospec excerpt
state 状況: 受付 { describe "注文を受け付けた" }
          | 確定 {
```

### `entity` と `screen` に、`state` をいくつも並べる

`entity` にも `screen` にも、`state` をいくつでも並べてよい。並べた `state` は、全部が同時にあり、それぞれが1つの値を取る。

```furumospec excerpt
state 状況: 受付 { describe "注文を受け付けた" }
state 発送: まだ { describe "まだ発送していない" }
```

### 初期値を決める

`state` に並べた値のうち、最初に書いた値が初期値になる。

```furumospec excerpt
state 状況: 受付 { describe "注文を受け付けた" }
```

### 値の中に、その値の間だけある `state` を書く

値の `{ }` の中に `state` を書くと、`entity` がその値を持っている間だけ存在する。入った時点で、中の `state` は初期値から始まる。

```furumospec excerpt
| 確定 {
    describe "注文が確定した"
    state 発送: まだ { describe "まだ発送していない" }
              | 済み { describe "発送した" }
  }
```

### 生成と削除は、値で書く

`entity` に生成と削除は無い。「無い」のような値を持たせて、`move` で出入りすることで表す。

```furumospec excerpt
move 鍵.登録: 無い to 登録済み
```

### `entity` は `system` に書く

`entity` は `system` の `{ }` の直下に書く。`system` の直下に、`entity` を介さず `state` を書くことはできない。画面の `state` は `screen` に書く（`furumo guide screen`）。

```furumospec excerpt
system 倉庫 as 同じプロセスの中 {
  entity 注文 {
```

### 画面を持つ `system` の `entity` に、閉じたあとに残るかを書く

`go exit` がある `system` では、`state` を持つ `entity` に `exit keep`（閉じたあとも値が残る）か `exit reset`（閉じると初期値に戻る）のどちらかを書く。詳しい規則は `furumo guide go` にある。

```furumospec excerpt
entity 端末 exit keep {
```

## 値の `describe`

### `describe` で、値がどういう状況かを書く

値の `{ }` の中の `describe "…"` は、その値がどういう状況かを述べる文。furumoが生成するテスト仕様書の、事前条件と事後条件の文になる。

```furumospec excerpt
state 状況: 受付 { describe "注文を受け付けた" }
```

### `case` に出る値には、`describe` を付ける

`usecase` の `case` の条件に出る値に `describe` が無いと、furumoが警告する。

### `many` の値の `describe` は、名詞で書く

`many` の値の `describe` は「仮の明細」のように名詞の形で書く。仕様書には、件数の言い方を足した文で載る。

```furumospec excerpt
describe "仮の明細"
```

## `many`

### `entity` に、同じ種類の子を複数持たせる

`entity` の中に `many 名前 { state … }` と書くと、その種類の子を複数持つ。件数は持たない。

```furumospec excerpt
many 明細 {
  state 状態: 仮 {
```

### 子の件数を、`none` ・ `any` ・ `all` で条件にする

`many` の子の `state` の値を条件にするときは、`none`（1件も無い）、`any`（1件以上ある）、`all`（全部がそう。0件のときも成り立つ）を書く。件数そのもの（「ちょうど2件」）は書けない。

```furumospec excerpt
when none 注文.明細.状態 is 仮 { fail 明細が無い }
```

### `move all` で、子を全部まとめて移す

`move all 名前: 元 to 先` は、その値を持つ子を全部、先の値へ移す。1件も無ければ、何も起きない。

```furumospec excerpt
move all 注文.明細.状態: 仮 to 済み
```

### 子ができることを、最初の値に書く

`many` の子は、最初は1件も無い。子ができることは、最初の値に `external "理由"` を書いて表す。書かなければ、その値の子はできない。

```furumospec excerpt
state 状態: 仮 {
            describe "仮の明細"
            external "利用者のアプリが、明細を足す。このfurumospecには書かない"
          }
```

## `given`

### トリガーに登場する `entity` の1件に、名前を付ける

`given 名前: entity "説明"` と書く。説明は省けない。登場するのが1件だけのときも書く。`entry`、`process`、`on` の先頭に書く。`screen` の直下に書くと、その `screen` の全部のトリガーで使える。

```furumospec excerpt
given 注文: 注文 "確定する注文"
```

### 同じ `entity` の `given` を2つ書くと、両方を探索する

同じ `entity` の `given` を2つ書くと、furumoは、同じレコードの場合と、別のレコードの場合の両方を探索する。分けるときは、どちらかの `given` の値で `when` を書く。

```furumospec excerpt
when 前の鍵 is 送られた鍵 { never "同じ鍵を引き継ぐことは無い" }
when 前の鍵 is not 送られた鍵 {
```

## `external`

### 書いていない処理で、その値になりうることを書く

値の `{ }` の中の `external "理由"` は、furumospecに書いていない処理で、いつでもその値になりうることを表す。

```furumospec excerpt
external "顧客の窓口の仕組みが、いつでも取り消す。このfurumospecには書かない"
```

### 書かないと、到達できない値として警告される

`external` を書かず、furumospecの中の誰もその値に入れなければ、furumoは、その値を到達できないものとして扱い、「入る遷移が無い」と警告する。

### `external` の値には、ほかのどの値からも移りうる

furumoは、`external` を書いた値に、同じ `state` のほかのどの値からも移りうるものとして数える。ほかの値に「出る遷移が無い」の警告は出なくなり、状態遷移グラフにも、ほかのどの値からその値へのエッジが入る。終わりの値（取り消した、など）からも移るものとして調べるので、その値から移らないなら、`external` の理由と、その値を見る `when` の書き方を見直す。

## `invariant`

### トリガーが終わった時点で成り立つ関係を書く

`invariant 条件 implies 条件` は、トリガーが終わった時点で成り立つべき関係。`entry` か `screen` の中に書く。条件は `when` の条件と同じ書き方。furumoは、破る経路を探し、見つかればエラーにする。

```furumospec excerpt
invariant 注文.状況 is 確定 implies none 注文.明細.状態 is 仮
```

## 例の全体

furumoは、「取り消し済み」と「登録済み」から出る遷移が無いという警告を報告する（どちらも、このfurumospecでは終わりの値のため）。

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

  entity 鍵 {
    state 登録: 無い { describe "鍵を登録していない" }
              | 登録済み { describe "鍵を登録した" }
  }

  entry 鍵を登録する command by 管理者 {
    given 鍵: 鍵 "登録する鍵"

    when 鍵.登録 is 登録済み { fail 登録済みだった }
    when 鍵.登録 is 無い {
      move 鍵.登録: 無い to 登録済み
      result 登録した
    }
  }

  entry 鍵を引き継ぐ command by 管理者 {
    given 前の鍵: 鍵 "古い鍵"
    given 送られた鍵: 鍵 "新しく送られた鍵"

    when 前の鍵 is 送られた鍵 { never "同じ鍵を引き継ぐことは無い" }
    when 前の鍵 is not 送られた鍵 {
      result 引き継いだ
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

画面を持つ `system` の例。`entity` に `exit keep` か `exit reset` を書く場所を示す。詳しい規則は `furumo guide go` にある。このfurumospecには `state` を動かす処理を書いていないため、furumoは、2つの `entity` のどちらの値からもどちらへも遷移が無いという警告を、複数報告する。

```furumospec
actor 利用者

shape 端末の中 { }

system アプリ as 端末の中 {
  entity 端末 exit keep {
    state 登録: 無い { describe "端末を登録していない" }
              | 登録済み { describe "端末を登録した" }
  }

  entity 下書き exit reset {
    state 状態: 無い { describe "下書きが無い" }
              | 有る { describe "下書きがある" }
  }

  on 起動する by 利用者 { go replace ホーム }

  screen ホーム {
    on 閉じる by 利用者 { go exit }
  }
}
```
