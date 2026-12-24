# call: 呼び出しと結果

```furumospec
actor 管理者

shape ネットワーク越し {
  fail 届かない not applied
  fail 成否が分からない maybe applied
}

system データベース as ネットワーク越し {
  entity 返金 {
    state 記録: 無い { describe "返金を記録していない" }
              | 済み { describe "返金を記録した" }
  }

  operation 返金を記録する command(対象: 返金) {
    result 記録した { move 対象.記録: 無い | 済み to 済み }
  }

  operation 注文を探す query {
    result 見つかった
    fail 注文が見つからない
  }
}

system 通知 as ネットワーク越し {
  operation 返金を知らせる command {
    result 知らせた
  }
}

system 管理API as ネットワーク越し {
  policy 一時的な失敗 {
    when fail 届かない { fail 一時的に利用できない }
    when fail 成否が分からない { fail 一時的に利用できない }
  }

  process 注文を確かめる() {
    call データベース.注文を探す() {
      policy 一時的な失敗
      when result 見つかった { result 確かめた }
      when fail 注文が見つからない { fail 注文が無い }
    }
  }

  entry 返金する command by 管理者 idempotent {
    describe "返金を記録して、知らせる"
    given 返金: データベース.返金 "返金する注文の返金"

    call 注文を確かめる() {
      when result 確かめた { }
      when fail 注文が無い { fail 注文が無い }
      when fail 一時的に利用できない { fail 一時的に利用できない }
    }
    call データベース.返金を記録する(返金) {
      policy 一時的な失敗
      when result 記録した { }
    }
    send 通知.返金を知らせる()
    result 返金した
  }
}
```

## 呼び出す

- ほかの `system` の `entry` と `operation` は `call system.名前() { … }`。自分の `system` の `process` は `call 名前() { … }`
- 引数は、`given` か引数の名前を渡す。`call データベース.返金を記録する(返金)`
- 何度実行しても同じになる書き込みは、`move 対象.記録: 無い | 済み to 済み` と、遷移元に遷移先の値も並べる。同じ `entry` が待つ間に重なっても、遷移元の不整合にならない
- この例では、furumoが、「済み」から出る遷移が無いという指摘を1つ報告する

## 結果を受け取る

- 受け取る側は `when result 名前 { … }`、`when fail 名前 { … }`。`call` のブロックの中に書く
- 呼び出し先が返す `result` と `fail` と、その `system` の `shape` の `fail` を、全部受け取る。漏れも、返さないものの受け取りも、furumoがエラーにする
- `when fail` が1つでもあれば、成功にも `when result` を書く。`fail` が無く、`result` が1つ以下の呼び出しだけは、`when` を書かずに次の文へ進める
- ブロックを読み終えたら、`call` の次の文へ進む。進むだけなら `{ }`
- `entry` と、`system` の直下の `process` の中では、全部の経路を `result 名前` か `fail 名前` の文で終える。受け取った `fail` をそのまま返すときも、名前を書く
- `screen` の `on`、`do`、`process` の中では、`result` / `fail` の文を書かない。`when fail` のブロックが終わると、トリガーが終わる（`furumo guide screen`）
- `fail` は、目的を果たせなかったこと。`result` は、目的は果たしたが結果が分かれること

## `cancel` と `when cancel`

- `cancel トリガーの名前` は、そのトリガーが呼び出しを待っていればキャンセルする。`cancel all` は、その `system` の画面とトリガーの全部。`entry` は止めない。どちらも、画面の `on`、`do`、`process` と、`system` の直下の `on`、`do` に書く
- ほかのトリガーの `cancel トリガー名` か `cancel all` でキャンセルされうる呼び出しには、`when cancel { … }` を書く。無ければ、furumoがエラーにする。メッセージに、キャンセルするトリガーの名前が出る
- 中には、`move`、`show`、`when`、`never` だけを書ける。何もしないなら `when cancel { }`
- 止まったことで確かめたいこと（続きの読み込み中の表示が消える、など）は、`show` に書く。テスト仕様書の期待結果には、書いたものだけが載る
- 中は、キャンセルしたトリガーが終わったあとに読む。そのトリガーが `state` を変えていれば、変えたあとの値から読む。`move 表示: 読み込み中 | 取り消し中 to まだ` のように、遷移元を並べる
- 画面を離れて止まった呼び出しでは、読まない。離れたときの値は、`state` の値の `leave to` に書く（`furumo guide screen`）
- キャンセルされることの無い呼び出しの `when cancel` は、furumoが指摘する
- `entry` と、`system` の直下の `process` の中の `call` には書けない。自分の `process` の `call` にも書けない。キャンセルで止まるのは、`process` の中の、ほかの `system` への `call` なので、そこに書く

## `policy`

- 典型的な `fail` の扱いに名前を付ける。`policy 名前 { when fail … }`。中に書けるのは `when fail` だけ。`system` か `screen` の中に定義する
- `call` の中に `policy 名前` と書くと、そこに書いたものとして扱う。同じ `fail` を、`policy` とじかに書いた `when` の両方で受けると、furumoがエラーにする
- `policy` の中に、呼び出し先が返さない `fail` があると、furumoがエラーにする

## `send`

- `send system.名前()` は、送るだけで結果を受け取らない。`{ }` を持たない。送った先の `fail` は、送った側に影響しない
- furumoが生成するテスト仕様書では、範囲の外への送信が、事後条件に「…に「…」を送ってある」と載る。`command` の `operation` の呼び出しは「…の「…」を呼び出してある」と載る（`furumo guide system`）

## `process` と `call self`

- `process 名前(引数: entity) { … }` は、複数のトリガーが使う処理。引数が無いときも `()` を書く
- `system` の直下の `process` は、`result` か `fail` で終える。`screen` の中の `process` は、その画面の `state` を使えて、`result` / `fail` を書かない
- `call self` は、囲む `process` を、いまの `state` で最初から再実行する。`process` のブロックの最後の文にだけ書ける

## `tx` と `idempotent`

- `tx { … }` は、トランザクションの範囲。中で `fail` が起きると、中の遷移は起きなかったことになる
- `entry 名前 by 発生元 idempotent` は、2回受けても、1回受けたときに到達できる `state` のどれかになる、という主張。検査が確かめる
