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
state 発送: 未発送 { describe "まだ発送していない" }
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
    state 発送: 未発送 { describe "まだ発送していない" }
              | 発送済み { describe "発送した" }
  }
```

### 増えも減りもしないレコードの扱いは、値で書く

レコードが増えも減りもせず、扱いが変わるものは、「未登録」のような値を持たせて、`move` で出入りすることで表す。レコードを作る、消すは `furumo guide records`、ほかのレコードを指す関係は `furumo guide relations`。

```furumospec excerpt
move 鍵.登録: 未登録 to 登録済み
```

### `entity` は `system` に書く

`entity` は `system` の `{ }` の直下に書く。`system` の直下に、`entity` を介さず `state` を書くことはできない。画面の `state` は `screen` に書く（`furumo guide screen`）。

```furumospec excerpt
system 倉庫 as 同じプロセスの中 {
  entity 注文 {
```

### 画面を持つ `system` の `entity` に、閉じたあとに残るかを書く

`go exit` か起動の操作がある `system` では、`state` を持つ `entity` に `exit keep`（アプリが終了したあとも値が残る）か `exit reset`（終了すると初期値に戻る）のどちらかを書く。詳しい規則は `furumo guide go` にある。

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

`many` の値の `describe` は「未確定の明細」のように名詞の形で書く。仕様書には、件数の言い方を足した文で載る。

```furumospec excerpt
describe "未確定の明細"
```

## `many`

### `entity` に、同じ種類の子を複数持たせる

`entity` の中に `many 名前 { state … }` と書くと、その種類の子を複数持つ。件数は持たない。

```furumospec excerpt
many 明細 {
  state 確定: 未確定 {
```

### 子の件数を、`none` ・ `any` ・ `all` で条件にする

`many` の子の `state` の値を条件にするときは、`none`（1件も無い）、`any`（1件以上ある）、`all`（全部がそう。0件のときも成り立つ）を書く。件数そのもの（「ちょうど2件」）は書けない。

```furumospec excerpt
when none 注文.明細.確定 is 未確定 { fail 未確定の明細なし }
```

### `move all` で、子を全部まとめて移す

`move all 名前: 元 to 先` は、その値を持つ子を全部、先の値へ移す。1件も無ければ、何も起きない。

```furumospec excerpt
move all 注文.明細.確定: 未確定 to 確定済み
```

### 子ができることを、最初の値に書く

`many` の子は、最初は1件も無い。子ができることは、最初の値に `external "理由"` を書いて表す。書かなければ、その値の子はできない。

```furumospec excerpt
state 確定: 未確定 {
            describe "未確定の明細"
            external "利用者のアプリが、明細を足す。このfurumospecには書かない"
          }
```

## `given`

### トリガーに登場する `entity` の1件に、名前を付ける

`given 名前: entity "説明"` と書く。登場するのが1件だけのときも書く。説明を省けるのは、条件で選ぶ `given`、関係で決める `given`、集合の `given` だけである（`furumo guide records`、`relations`）。`entry`、`process`、`on` の先頭に書く。`screen` の直下に書くと、その `screen` の全部のトリガーで使える。

```furumospec excerpt
given 注文: 注文 "確定する注文"
```

### 同じ `entity` の `given` を2つ書くと、両方を探索する

同じ `entity` の `given` を2つ書くと、furumoは、同じレコードの場合と、別のレコードの場合の両方を探索する。分けるときは、どちらかの `given` の値で `when` を書く。 アプリ（画面を持つ `system`）の中の同じ種類の `entity` は、端末に1件として読む。1つの画面が、同じ種類の `entity` を、`given` や画面の引数で2件以上持つと、`check` が警告し、テスト仕様書は2件を区別しない。

```furumospec excerpt
when 前の鍵 is 送られた鍵 { never "同じ鍵を引き継ぐことは無い" }
when 前の鍵 is not 送られた鍵 {
```

### 説明は、`given` ごとに別の文にする

同じ操作の同じ `entity` の `given` に、同じ説明を書くと、仕様書が2件を区別できないので、`check` がエラーにする。同じ関連端で決める `given` を2つ書くのもエラーで、1つにする。1本の経路で呼ぶ `entry` どうしの `given` が同じレコードで、説明が違うときは、仕様書は、経路で先に読んだ `entry` の説明で呼ぶ。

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

## `transient`

### 呼び出しの前に移す値に、`transient` を書く

値の `{ }` の中の `transient` は、その値のまま止まっていてはいけないことを表す。furumospecに書いた処理が、その値から出す。呼び出しの前に移す値（送信中、外し中、読み込み中）に書く。理由は書かない。何が進んでいる値かは、`describe` で書く。

```furumospec excerpt
state 読み込み状態: 読み込み中 { describe "アプリがホームを読み込んでいる"; show "読み込み中"; transient }
                  | 読み込み済み { describe "アプリがホームを読み込んだ"; show "ホーム" }
```

この例では、画面が自分で始める処理（`do ホームを読み込む while 読み込み状態 is 読み込み中`）が、読み込み中から出す。

### 止まりうれば、警告される

furumoは、その値のまま、待っている呼び出しが無く、画面が自分で始める処理（`do`）も、呼び出し先があとで実行する処理も、`external` も、その値から出さない状態を探す。利用者の操作は数えない。見つかれば、その値の箇所に警告し、そこへ至る経路を付ける。経路の最後の行が、値が残った分岐を言う。よくあるのは、`when fail` の中で値を戻し忘れたもの。利用者から見ると、ボタンが押せないまま画面に残る。その分岐で値を戻す。

その値から出る遷移が1つも無ければ、エラーになる。

### 外の知らせを待つ値には、書かない

呼び出し元がfurumospecの中に無い `entry`（外部システムからの知らせ、期限）は、利用者の操作と同じく数えない。支払い待ち、集荷待ちのような、外の知らせを待って長く止まってよい値には、`transient` を書かない。

### サーバーの処理の途中の値にも書ける

サーバーの `entry` が中の呼び出しを待つ途中の値（確定中、など）にも書ける。アプリが待つのをやめても（画面を離れる、アプリが終了する）、furumoは、`entry` が残りの処理を最後まで実行したものとして読む。その値のまま止まる経路は、`entry` の中の分岐で値を戻し忘れたときにだけ出る。

## `invariant`

### トリガーが終わった時点で成り立つ関係を書く

`invariant 条件 implies 条件` は、トリガーが終わった時点で成り立つべき関係。`entry` か `screen` の中に書く。条件は `when` の条件と同じ書き方。furumoは、破る経路を探し、見つかればエラーにする。

```furumospec excerpt
invariant 注文.状況 is 確定 implies none 注文.明細.確定 is 未確定
```

## 例の全体

furumoは、「発送済み」と「取消済み」と「登録済み」から出る遷移が無いという警告と、そこから続くトリガーが無いノードがあるという警告を報告する（どれも、このfurumospecでは終わりの値のため）。

```furumospec
actor 管理者

shape 同じプロセスの中 { }

system 倉庫 as 同じプロセスの中 {
  entity 注文 {
    state 状況: 受付 { describe "注文を受け付けた" }
              | 確定 {
                  describe "注文が確定した"
                  state 発送: 未発送 { describe "まだ発送していない" }
                            | 発送済み { describe "発送した" }
                }
              | 取消済み {
                  describe "注文が取り消されている"
                  external "顧客の窓口の仕組みが、いつでも取り消す。このfurumospecには書かない"
                }

    many 明細 {
      state 確定: 未確定 {
                  describe "未確定の明細"
                  external "利用者のアプリが、明細を足す。このfurumospecには書かない"
                }
                | 確定済み { describe "確定した明細" }
    }
  }

  entity 鍵 {
    external "このfurumospecの操作では作らない"
    state 登録: 未登録 { describe "鍵を登録していない" }
              | 登録済み { describe "鍵を登録した" }
  }

  entry 鍵を登録する command by 管理者 {
    given 鍵: 鍵 "登録する鍵"

    when 鍵.登録 is 登録済み { fail 登録済み }
    when 鍵.登録 is 未登録 {
      move 鍵.登録: 未登録 to 登録済み
      result 登録完了
    }
  }

  entry 鍵を引き継ぐ command by 管理者 {
    given 前の鍵: 鍵 "古い鍵"
    given 送られた鍵: 鍵 "新しく送られた鍵"

    when 前の鍵 is 送られた鍵 { never "同じ鍵を引き継ぐことは無い" }
    when 前の鍵 is not 送られた鍵 {
      result 引き継ぎ完了
    }
  }

  entry 注文を確定する command by 管理者 {
    given 注文: 注文 "確定する注文"

    when 注文.状況 is 確定 | 取消済み { fail 確定不可 }
    when 注文.状況 is 受付 {
      when none 注文.明細.確定 is 未確定 { fail 未確定の明細なし }
      when any 注文.明細.確定 is 未確定 {
        move all 注文.明細.確定: 未確定 to 確定済み
        move 注文.状況: 受付 to 確定
        result 確定完了
      }
    }

    invariant 注文.状況 is 確定 implies none 注文.明細.確定 is 未確定
  }

  entry 注文を発送する command by 管理者 {
    given 注文: 注文 "発送する注文"

    when 注文.状況 is 受付 | 取消済み { fail 発送不可 }
    when 注文.状況 is 確定 and 注文.発送 is 発送済み { result 発送済み }
    when 注文.状況 is 確定 and 注文.発送 is 未発送 {
      move 注文.発送: 未発送 to 発送済み
      result 発送完了
    }
  }
}
```

画面を持つ `system` の例。`entity` に `exit keep` か `exit reset` を書く場所と、`transient` を示す。詳しい規則は `furumo guide go` にある。このfurumospecには `entity` の `state` を動かす処理を書いていないため、furumoは、2つの `entity` の「登録」と「有無」の、どちらの値からもどちらへも遷移が無いという警告を、複数報告する。ホームの「読み込み済み」から出る遷移が無いという警告も報告する（読み込んだあとは変わらない）。

```furumospec
actor 利用者

shape 端末の中 { }

system アプリ as 端末の中 {
  entity 端末 exit keep {
    state 登録: 未登録 { describe "端末を登録していない" }
              | 登録済み { describe "端末を登録した" }
  }

  entity 下書き exit reset {
    state 有無: なし { describe "下書きが無い" }
              | あり { describe "下書きがある" }
  }

  on 起動する by 利用者 { go replace ホーム }

  screen ホーム {
    state 読み込み状態: 読み込み中 { describe "アプリがホームを読み込んでいる"; show "読み込み中"; transient }
                      | 読み込み済み { describe "アプリがホームを読み込んだ"; show "ホーム" }

    do ホームを読み込む while 読み込み状態 is 読み込み中 { describe "ホームを読み込む"; move 読み込み状態: 読み込み中 to 読み込み済み }
    on 閉じるボタンを押す by 利用者 { go exit }
  }
}
```
