# system: システムと、そのあいだのやりとり

## 宣言の骨組み

トップレベルに書くのは、`actor`、`shape`、`system`、`usecase` の4つ。

- `actor 名前`: furumospecの外にいて、操作を起こす人。人でないもの（決済、データベース、端末、外のスケジューラ）は `system` として書く
- `shape 名前 { fail 名前 … }`: `system` を呼び出すときに起きうる `fail` を並べたもの
- `system 名前 as shape { … }`: 1つのシステム。`shape` は必ず書く。中に `entity`、`entry`、`operation`、`screen`、`process`、`policy`、`on`、`do` を並べる
- `actor` と `system` に、同じ名前は付けられない

```furumospec
actor 利用者

shape ネットワーク越し {
  fail 通信できない not applied
  fail 成否が分からない maybe applied
}

shape 端末の中 { }

system 決済 as ネットワーク越し {
  describe "決済のサービス"
  fail 成否が分からない { never "決済は必ず応答を返す。契約で確かめた" }

  operation 請求する command {
    describe "カードに代金を請求する"
    result 請求できた
    fail カードが使えない
  }
}

system 注文サーバー as ネットワーク越し {
  describe "注文のサーバー"

  entity 注文 {
    state 状況: 受付済み | 請求中 | 支払い済み
  }

  entry 支払う command by 利用者 {
    describe "注文の代金を支払う"
    given 注文: 注文 "支払う注文"

    when 注文.状況 is 支払い済み { result 支払い済みだった }
    when 注文.状況 is 請求中 { fail 支払いの途中 }
    when 注文.状況 is 受付済み {
      move 注文.状況: 受付済み to 請求中
      call 決済.請求する() {
        when result 請求できた { }
        when fail カードが使えない {
          move 注文.状況: 請求中 to 受付済み
          fail カードが使えない
        }
        when fail 通信できない {
          move 注文.状況: 請求中 to 受付済み
          fail 一時的に利用できない
        }
      }
      move 注文.状況: 請求中 to 支払い済み
      result 支払えた
    }
  }
}
```

この例では、`furumo check` が、「支払い済み」から出る遷移が無いという指摘を2つ報告する。取り消しを書いていないため。そのままにするかは人に確かめ、人がそのままにすると決めたら、値のブロックにアノテーションで理由を書く（`furumo guide check`）。

## `entry` と `operation`

- `entry 名前 command by 発生元 { … }` か `entry 名前 query by 発生元 { … }`: 自分たちのシステムの、外から呼び出される処理。本体まで書く。全部の経路を `result 名前` か `fail 名前` で終える。成功にも名前を付ける
- `entry` にも、名前のすぐあとに `command` か `query` を必ず書く。意味は `operation` と同じ。データを変えるなら、そのデータを `state` として書いていなくても `command`（数を変える、住所を直す）。`query` の `entry` には、`move` も、`command` の呼び出しも、`idempotent` も書けない
- `by` には、呼び出す `actor` か `system` を書く。サーバーだけを書くときも、呼び出すアプリを、中身の無い `system アプリ as 端末の中 { }` として書いて `by アプリ` にしてよい
- `operation 名前 command { result … fail … }` か `operation 名前 query { … }`: 本体を書かない呼び出し先（他社のサービス、データベース、端末）。返しうる `result` と `fail` だけを並べる
- 名前のすぐあとに、`command` か `query` を必ず書く。`command` は、呼び出すと相手の中の何かが変わるもの（請求する、返金する、出荷を頼む、記録を書く、知らせる）。`query` は、読むだけのもの（探す、調べる、確かめる）。書いていなければ、furumoがエラーにする
- エージェントが `command` と書いた呼び出しは、furumoが、テスト仕様書の事後条件に「決済のサービスの『払われた代金を返金する』を呼び出してある」の形で載せる。テストは、頼んだことを確かめる。`query` の呼び出しは、返す結果を事前条件として用意するだけで、事後条件には載らない
- `query` の `operation` の `result` に、`move` は書けない。`command` の `operation` には、`move` が無くてよい（相手の中身を書かなくてよい）
- `result 名前 { move … }` と書くと、その結果のときに呼び出し先で起きる変化になる。変化が無ければ `{ }` を書かない
- 1つの `entry` の中で、`result` と `fail` に同じ名前を使わない
- 引数で対象の `entity` を受け取るときは、`operation 鍵を消す command(鍵: 端末の鍵)`。呼び出し元は `given` の名前を渡す。引数が無ければ `( )` は書かない

## `shape` と、`system` の直下の `fail`

- `shape` に並べた `fail` は、その `shape` の `system` の、全部の `entry` と `operation` で起きうる `fail` になる。呼び出し元は全部を受け取る（`furumo guide call`）
- `not applied` は「呼び出し先は処理を実行していない」、`maybe applied` は「呼び出し先は、いつか1回処理を実行するかもしれない」
- `not applied` / `maybe applied` を書くのは、その `shape` の `system` のどれかに、`state` を変える `entry` か `operation`（`move` を持つものと、`command` と書いた `operation`）があるとき。そのときは、全部の `fail` に書く。1つも無ければ、書かない。書くべきときに書かなくても、書かないときに書いても、furumoがエラーにする
- 呼び出しを待つ間に、同じ `entry` がもう1度呼ばれることがある。呼び出す前に「請求中」のような値へ `move` し、その値の `when` で受ける。書かないと、遷移元の不整合のエラーになる
- 上の例は、注文サーバーが `move` を持つので、`ネットワーク越し` の `fail` に書いている
- 画面だけを書くときは、サーバーを `operation` だけで書く。中の処理も `entity` も書かない。下の例のように、`query` の `operation` だけなら、`shape` の `fail` に `applied` を書かない。`command` の `operation`（支払う、など）があれば書く

```furumospec
actor 利用者

shape ネットワーク越し { fail 通信できない }
shape 端末の中 { }

system 注文サーバー as ネットワーク越し {
  operation 注文を読む query { result 読めた }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 注文 }

  screen 注文 {
    state 読み込み: まだ { show "読み込み中と表示される" }
                  | 読み込み中 { show "読み込み中と表示される" }
                  | 済み { show "注文が表示される" }
                  | 失敗 { show "読み込めなかったと表示される" }

    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call 注文サーバー.注文を読む() {
        when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 通信できない { move 読み込み: 読み込み中 to 失敗 }
      }
    }

    on 閉じる by 利用者 { go exit }
  }
}
```

この例では、furumoが、「済み」と「失敗」から出る遷移が無いという指摘を報告する。表示されたときに読み込む形は、初期値の「まだ」から、最初の文で「読み込み中」へ移す（`furumo guide screen`）。
- その `system` では起きない `fail` は、`system` の直下に `fail 名前 { never "理由" }` と書く。黙って省けない

## ほかのシステムの `entity`

- `entity` は、それが置かれている `system` のブロックに書く。`state` を変えられるのは、その `system` の中の宣言だけ。ほかの `system` の `entity` を変えたいときは、その `system` の `entry` か `operation` を呼び出す
- ほかの `system` の `entity` を参照するときは、`given 注文: データベース.注文 "…"` と、`system` の名前を付ける
