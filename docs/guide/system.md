# system: システムと、そのあいだのやりとり

このページは、`actor`、`shape`、`system`、`entry`、`operation` の規則を、1つずつ並べる。ほかの全部の話題は、この骨組みの中に書く。

## 宣言の骨組み

### `on`、`do`、`entry` を、まとめてトリガーと呼ぶ

エージェントが、利用者の操作（`on`）、画面が自分で始める処理（`do`）、外から呼び出される処理（`entry`）を指すとき、まとめてトリガーと呼ぶ。

### トップレベルに書ける5つ

トップレベルに書くのは、`actor`、`shape`、`system`、`usecase`、`group` の5つ。

### 人は `actor`、それ以外は `system`

`actor 名前` は、furumospecの外にいて、操作を起こす人。人でないもの（決済、データベース、端末、外のスケジューラ）は、`system` として書く。

```furumospec excerpt
actor 利用者
```

### `shape` に、起きうる `fail` を並べる

`shape 名前 { fail 名前 … }` で、`system` を呼び出すときに起きうる `fail` を並べる。中身は空でもよい。

```furumospec excerpt
shape 端末の中 { }
```

### `system` に `shape` を添える

`system 名前 as shape名 { … }` で、1つのシステムを書く。`as` は必ず書く。中に `entity`、`entry`、`operation`、`screen`、`process`、`policy`、`on`、`do` を並べる。

```furumospec excerpt
system 決済 as ネットワーク越し {
```

### `actor` と `system` の名前は重ねない

`actor` と `system` に、同じ名前は付けられない。furumoがエラーにする。

## `entry` と `operation`

### `entry` は、外から呼ばれる処理を本体まで書く

`entry 名前 command by 発生元 { … }` か `entry 名前 query by 発生元 { … }` で、自分たちのシステムの、外から呼び出される処理を書く。本体まで書き、全部の経路を `result 名前` か `fail 名前` で終える。成功にも名前を付ける。

```furumospec excerpt
entry 延滞金を払う command by 利用者 {
```

### `command` か `query` を必ず書く

`entry` にも `operation` にも、名前のすぐあとに `command` か `query` を必ず書く。書いていなければ、furumoがエラーにする。

```furumospec excerpt
operation 延滞金を請求する command {
```

```furumospec excerpt
operation 蔵書を検索する query { result 取得完了 }
```

### `state` に書いていないデータを変えても `command`

データを変える処理は、そのデータを `state` として書いていなくても `command` にする（数を変える、連絡先を直す）。読むだけの処理は `query`。

```furumospec excerpt
entry 連絡先を変更する command by 利用者 {
```

### `query` の `entry` に書けないもの

`query` の `entry` には、`move` も、`command` の呼び出しも、`idempotent` も書けない。`query` の `operation` の `result` には、`move` を書けない。

### `command` の呼び出しだけが、事後条件に残る

furumoは、`command` と書いた呼び出しを、生成するテスト仕様書の事後条件に「決済の『延滞金を請求する』を呼び出してある」の形で載せる。テストは、頼んだことを検証する。`query` の呼び出しは、返す結果を事前条件に準備するだけで、事後条件には載らない。

### `by` に、呼び出す側を書く

`by` には、呼び出す `actor` か `system` を書く。サーバーだけを書くときは、呼び出すアプリを、外部システムとして書いて、`by` に書く。

```furumospec excerpt
system アプリ as 端末の中 { }
```

### `operation` は、本体を書かない呼び出し先

`operation 名前 command { result … fail … }` か `operation 名前 query { … }` は、本体を書かない呼び出し先（他社のサービス、データベース、端末）。返しうる `result` と `fail` だけを並べる。

```furumospec excerpt
operation 延滞金を請求する command {
  describe "延滞金をカードに請求する"
  result 請求完了
  fail カードが利用不可
}
```

### `result` の `{ }` に、起きる変化を書く

`result 名前 { move … }` と書くと、その結果のときに、呼び出し先で起きる変化になる。変化が無ければ `{ }` を書かない。`command` の `operation` は、`move` が無くてもよい（相手の中身を書かなくてよい）。1つの `entry` や `operation` の中で、`result` と `fail` に同じ名前を使わない。

```furumospec excerpt
result 確定完了 { move 貸出.状況: 請求中 to 延滞 }
```

### 対象の `entity` は、引数で受け取る

`operation 延滞を確定する command(貸出: 貸出)` のように、対象の `entity` を引数で受け取る。呼び出し元は `given` の名前を渡す。引数が無ければ `( )` は書かない。呼び出し元が渡した `given` と、`entry` の引数は、同じレコードとして読む。

```furumospec excerpt
operation 延滞を確定する command(貸出: 貸出) {
```

## `decision`

### 値で結果が決まる判断を、`decision` に書く

自分の `system` の中で、数や区分を見て結果を選ぶ判断（会員の期限と時間帯で、入館できるかを決める、など）は、`decision 名前() { … }` に書く。`describe` と、選ぶ結果の `result` と `fail` を2つ以上並べる。呼ぶ側は、`process` と同じく `call 名前() { … }` で、全部の結果を受ける（`furumo guide call`）。

```furumospec excerpt
decision 入館可否を判定する() {
  describe "会員の期限と、いまの時間帯から、入館できるかを確かめる"
  result 入館可
  fail 会員の期限切れ
  fail 営業時間外
}
```

### `decision` には、選ぶ結果だけを並べる

`decision` の中には、`when`、`call`、`move` などの手順を書けない。書くと、furumoがエラーにする。手順を書くなら `process` にする。`( )` は必ず書き、引数は書けない。判断に使う値は、値のブロックの項目に書く。

### どの結果になるかは、値のブロックに書く

`system名.decision名 is 結果 when 条件` を、結果ごとに書く。条件の無い結果があると、furumoがエラーにする。項目と条件の書き方は `furumo guide values` にある。

```furumospec excerpt
ジムサーバー.入館可否を判定する is 入館可 when 会員の期限 is 期限内 and 時間帯 is 営業時間
```

### テスト仕様書には、判断の結果でなく、テスト条件が出る

`decision` の呼び出しは、テスト仕様書の手順にも、シーケンス図の矢印にも出ない。シーケンス図には、その結果になる条件が、箱で描かれる。テストが準備するのは、判断の結果ではなく、その結果になる値なので、事前条件にテスト条件が出る。下の例の、`-system ジムサーバー` のテスト仕様書。

```
| 1 | 入館する | - 館の外にいる会員<br>- 会員の期限が期限内<br>- 時間帯が営業時間 | 1. 受付が入館する | 「入館完了」を返す | 館の中にいる会員 |
| 2 | 期限が切れていて入館できない | - 館の外にいる会員<br>- 会員の期限が期限切れ | 1. 受付が入館する | エラー「会員の期限切れ」を返す | 変わらない |
```

```furumospec
shape 館の中 { }

system 受付 as 館の中 { }

system ジムサーバー as 館の中 {
  entity 会員 { external "このfurumospecの操作では作らない"
    state 所在: 館外 { describe "館の外にいる会員" } | 館内 { describe "館の中にいる会員" }
  }

  decision 入館可否を判定する() {
    describe "会員の期限と、いまの時間帯から、入館できるかを確かめる"
    result 入館可
    fail 会員の期限切れ
    fail 営業時間外
  }

  entry 入館する command by 受付 {
    given 会員: 会員 "入館する会員"
    when 会員.所在 is 館内 { fail 入館済み }
    when 会員.所在 is 館外 {
      call 入館可否を判定する() {
        when result 入館可 { move 会員.所在: 館外 to 館内; result 入館完了 }
        when fail 会員の期限切れ { fail 会員の期限切れ }
        when fail 営業時間外 { fail 営業時間外 }
      }
    }
  }
}

values 入館 {
  item 会員の期限: 期限内 | 期限切れ of ジムサーバー.会員
  item 時間帯: 営業時間 | 営業時間外 of environment
  ジムサーバー.入館可否を判定する is 入館可 when 会員の期限 is 期限内 and 時間帯 is 営業時間
  ジムサーバー.入館可否を判定する is 会員の期限切れ when 会員の期限 is 期限切れ
  ジムサーバー.入館可否を判定する is 営業時間外 when 会員の期限 is 期限内 and 時間帯 is 営業時間外
}

usecase 入館する {
  from ジムサーバー.入館する {
    case 会員.所在 is 館外 {
      case ジムサーバー.入館可否を判定する is 入館可 { scenario 入館する }
      case ジムサーバー.入館可否を判定する is 会員の期限切れ { scenario 期限が切れていて入館できない }
      case ジムサーバー.入館可否を判定する is 営業時間外 { scenario 営業時間外には入館できない }
    }
    case 会員.所在 is 館内 { scenario 入館済みなら入館できない }
  }
}
```

## `shape` と `fail`

### `shape` の `fail` は、全部の `entry` と `operation` で起きうる

`shape` に並べた `fail` は、その `shape` の `system` の、全部の `entry` と `operation` で起きうる `fail` になる。呼び出し元は全部を受け取る（`furumo guide call`）。呼ぶ側の `system` に `call` を書いていなければ、`fail` は仕様書にもマーカーにも出ない。書いておくと、呼ぶ側を足したときに、`check` が `when fail` の書き忘れを見つける。

```furumospec excerpt
shape ネットワーク越し {
  fail 通信エラー not applied
  fail 結果不明 maybe applied
}
```

### `not applied` と `maybe applied` の意味

`not applied` は「呼び出し先は処理を実行していない」。`maybe applied` は「呼び出し先は、いつか1回処理を実行するかもしれない」。書くのは、その `shape` の `system` のどれかに、`state` を変える `entry` か `operation`（`move` を持つものと、`command` と書いた `operation`）があるときだけ。そのときは、全部の `fail` に書く。書くべきときに書かなくても、書かないときに書いても、furumoがエラーにする。`entry` が、自分で `state` やレコードを変えたあとで、`shape` に `not applied` と書いた名前の `fail` を返すと、エラーになる。`fail` を変更の前に書くか、`shape` に無い名前の `fail` にする。

```furumospec excerpt
fail 結果不明 maybe applied
```

### 待っている間に、同じ `entry` がもう1度呼ばれる

呼び出しを待つ間に、同じ `entry` がもう1度呼ばれることがある。呼び出す前に「請求中」のような値へ `move` し、その値の `when` で受ける。書かないと、遷移元の不整合のエラーになる。

```furumospec excerpt
move 貸出.状況: 延滞 to 請求中
```

### サーバーだけを書くときは、`operation` だけにする

画面だけを書くときは、サーバーを `operation` だけで書く。中の処理も `entity` も書かない。`query` の `operation` だけなら、`shape` の `fail` に `applied` を書かない。`command` の `operation` があれば書く。

```furumospec excerpt
operation 蔵書を検索する query { result 取得完了 }
```

### その `system` では起きない `fail` は、`never` で書く

その `system` では起きない `fail` は、`system` の直下に `fail 名前 { never "理由" }` と書く。黙って省けない。

```furumospec excerpt
fail 結果不明 { never "決済は必ず応答を返す。契約で確かめた" }
```

## ほかの `system` の `entity`

### `entity` は、持ち主の `system` でしか変えない

`entity` は、それを置く `system` のブロックに書く。`state` を変えられるのは、その `system` の中の宣言だけ。ほかの `system` の `entity` を変えたいときは、その `system` の `entry` か `operation` を呼び出す。

### ほかの `system` の `entity` は、`system` 名を付けて参照する

ほかの `system` の `entity` を参照するときは、`given 名前: system名.entity名 "説明"` と、`system` の名前を付ける。

```furumospec excerpt
given 貸出: 図書館サーバー.貸出 "確認する貸出"
```

## 例の全体

```furumospec
actor 利用者

shape ネットワーク越し {
  fail 通信エラー not applied
  fail 結果不明 maybe applied
}

shape 端末の中 { }

system 決済 as ネットワーク越し {
  describe "延滞金の決済サービス"
  fail 結果不明 { never "決済は必ず応答を返す。契約で確かめた" }

  operation 延滞金を請求する command {
    describe "延滞金をカードに請求する"
    result 請求完了
    fail カードが利用不可
  }
}

system アプリ as 端末の中 { }

system 図書館サーバー as ネットワーク越し {
  describe "図書館のサーバー"

  entity 貸出 { external "このfurumospecの操作では作らない"
    state 状況: 延滞 | 請求中 | 精算済み
  }

  operation 延滞を確定する command(貸出: 貸出) {
    result 確定完了 { move 貸出.状況: 請求中 to 延滞 }
  }

  entry 延滞金を払う command by 利用者 {
    describe "延滞した本の延滞金を払う"
    given 貸出: 貸出 "払う対象の貸出"

    when 貸出.状況 is 精算済み { result 精算済み }
    when 貸出.状況 is 請求中 { fail 支払い処理中 }
    when 貸出.状況 is 延滞 {
      move 貸出.状況: 延滞 to 請求中
      call 決済.延滞金を請求する() {
        when result 請求完了 { }
        when fail カードが利用不可 {
          move 貸出.状況: 請求中 to 延滞
          fail カードが利用不可
        }
        when fail 通信エラー {
          move 貸出.状況: 請求中 to 延滞
          fail 一時的に利用不可
        }
      }
      move 貸出.状況: 請求中 to 精算済み
      result 精算完了
    }
  }

  entry 連絡先を変更する command by 利用者 {
    describe "利用者の連絡先を直す"
    result 変更完了
  }
}

system 会員証 as 端末の中 {
  entry 有効性を確認する query by 利用者 {
    describe "会員証が有効か確かめる"
    given 貸出: 図書館サーバー.貸出 "確認する貸出"

    when 貸出.状況 is 精算済み { result 有効 }
    when 貸出.状況 is 延滞 | 請求中 { result 無効 }
  }
}
```

この例では、furumoが、「精算済み」から出る遷移が無いという警告を報告する。取り消しを書いていないため。そのままにするかは人に確認し、人がそのままにすると決めたら、値のブロックにアノテーションで理由を書く（`furumo guide check`）。

サーバーだけを書くときの、小さい例。

```furumospec
shape ネットワーク越し { }

system 蔵書サーバー as ネットワーク越し {
  operation 蔵書を検索する query { result 取得完了 }
}
```
