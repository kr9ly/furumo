# call: 呼び出しと結果

このページは、呼び出しの文（`call`）と、呼び出しの結果を受け取る書き方の規則を、1つずつ並べる。規則ごとに、その規則の行だけを抜き出した例を付ける。例の全体は、ページの最後にある。

## 呼び出す

### ほかの `system` の処理を呼び出す

エージェントは、ほかの `system` の `entry` と `operation` を、`call system名.名前() { … }` で呼び出す。

```furumospec excerpt
call 保管庫.メモを書き込む(メモ) {
```

### 自分の `system` の `process` を呼び出す

自分の `system` の `process` は、`system` の名前を付けずに `call 名前() { … }` と書く。

```furumospec excerpt
call 持ち主を確認する() {
```

### 自分の `system` の `decision` を呼び出す

`decision` も、`call 名前() { when result … when fail … }` で呼び、選ぶ結果を全部受け取る。待つ呼び出しではないので、`when cancel` と `policy` は書けない。`usecase` の `case` には、`case system名.decision名 is 結果` と、`system` の名前を付けて書く。宣言の書き方と例は `furumo guide system` にある。

### 引数を渡す

引数には、`given` の名前か、引数の名前を書く。

```furumospec excerpt
given メモ: 保管庫.メモ "保存するメモ"
…
call 保管庫.メモを書き込む(メモ) {
```

### 呼び出しごとに新しいレコードにするときは `fresh` を書く

アプリが操作のたびに新しい受付番号を付けるときは、画面の `given` を引数で渡し、新しい番号を付ける所に `fresh given名` を書く。`fresh` は、その `given` を、まだ何もしていない別のレコードに付け替える。結果が分からなかったときにもう1度試す操作は、`fresh` を書かないので、前と同じレコードを送る。呼ばれる `entry` はそのレコードを `given` ではなく引数で受ける。呼び出し元が渡した `given` と `entry` の引数は、同じレコードとして読む。引数でない `entry` の `given` は、1本の経路で呼ぶほかの `entry` の同じ名前の `given` と同じレコードで、呼び出し元の同じ名前の `given` と、同じ `entry` の2回目の呼び出しとは、別のレコードになる。

```
entry チャージする command(チャージ: チャージ) by アプリ { … }
when チャージ状態 is 入力中 { fresh チャージ; move チャージ状態: 入力中 to 送信中; call 頼む() }
```

`fresh` で付け替えたレコードは、まだ何もしていない。そのため、前に済んでいたときの結果（チャージ済み）は返らない。新しい番号で送る操作の `case` にその結果を書くと、furumoが `no path matches this case` のエラーにする。その結果はもう1度試す操作の `case` に書く。

## 結果を受け取る

### 結果ごとにブロックを書く

`call` のブロックの中に、`when result 名前 { … }` と `when fail 名前 { … }` を書く。ブロックを読み終えたら、furumoは `call` の次の文へ進む。進むだけなら `{ }` を書く。

```furumospec excerpt
call 持ち主を確認する() {
  when result 確認完了 { }
  when fail 持ち主がいない { fail 持ち主がいない }
  when fail 一時的に利用不可 { fail 一時的に利用不可 }
}
```

### 返しうるものを全部受け取る

呼び出し先が返す `result` と `fail` と、呼び出し先の `shape` に並べた `fail` を、全部受け取る。漏れがあっても、呼び出し先が返さないものを受け取っても、furumoがエラーにする。下の `持ち主を検索する` は、`shape` の `通信エラー` と `結果不明` も返す。この例では `policy` で受けている（「`policy`」の節）。

```furumospec excerpt
operation 持ち主を検索する query {
  result 持ち主がいる
  fail 持ち主がいない
}
```

### `when` を書かずに次へ進む

`fail` が1つも無く、`result` が1つ以下の呼び出しだけは、ブロックを書かずに次の文へ進める。`shape` に `fail` が無い `system` の呼び出しが、これにあたる。

```furumospec excerpt
call 端末.振動させる()
```

### `entry` と `process` を、`result` か `fail` で終える

`entry` と、`system` の直下の `process` の中では、全部の経路を `result 名前` か `fail 名前` の文で終える。受け取った `fail` をそのまま返すときも、名前を書く。`fail` は、目的を果たせなかったこと。`result` は、目的は果たしたが結果が分かれること。

```furumospec excerpt
when result 持ち主がいる { result 確認完了 }
when fail 持ち主がいない { fail 持ち主がいない }
```

### 画面のトリガーでは、`result` と `fail` の文を書かない

画面の `on`、`do`、`process` の中では、`result` と `fail` の文を書かない。`when fail` のブロックを読み終えると、そのトリガーは終わる。

```furumospec excerpt
when fail 通信エラー { move 読み込み状態: 読み込み中 to 読み込み失敗 }
```

## `cancel` と `when cancel`

### 待っている呼び出しを止める

`cancel トリガー名` と書くと、そのトリガーが呼び出しを待っていれば、止める。`cancel all` は、その `system` の画面とトリガーの全部を止める。`entry` は止めない。書けるのは、画面の `on`、`do`、`process` と、`system` の直下の `on`、`do`。

```furumospec excerpt
on 止めるボタンを押す by 利用者 {
  when 読み込み状態 is 読み込み中 { cancel 最初に読み込む }
```

### 止められうる呼び出しに `when cancel` を書く

ほかのトリガーの `cancel` で止められうる呼び出しには、`when cancel { … }` を書く。書いていなければ、furumoがエラーにする。エラーの文に、止めるトリガーの名前が出る。中に書けるのは、`move`、`show`、`when`、`never` だけ。何もしないなら `when cancel { }` と書く。止められた経路のテストの書き方は、`furumo guide paths` にある。

```furumospec excerpt
when cancel { move 読み込み状態: 読み込み中 to 読み込み中止 }
```

### `when cancel` の中を読む時点

furumoは、`when cancel` の中を、止めたトリガーが終わったあとに読む。止めたトリガーが `state` を変えていれば、変えたあとの値から読む。そのときは、遷移元に両方の値を並べる（`move 読み込み状態: 読み込み中 | 中止処理中 to 読み込み中止`）。

### 止まったことで見えるものは `show` に書く

止まったことで確認したいこと（読み込み中の表示が消える、など）は、値の `show` に書く。furumoが生成するテスト仕様書の期待結果には、書いた `show` だけが載る。

```furumospec excerpt
| 読み込み中止 { show "読み込みを止めたと表示される" }
```

### `when cancel` を書けない場所

`entry` と、`system` の直下の `process` の中の `call` には、書けない。自分の `process` を呼ぶ `call` にも書けない。止まるのは、`process` の中にある、ほかの `system` への `call` なので、そこに書く。止められることの無い呼び出しに書くと、furumoが警告する。画面を離れて止まった呼び出しでは、furumoは `when cancel` を読まない。離れたときの値は、`leave to` に書く（`furumo guide go`）。

## `policy`

### よくある `fail` の受け方に名前を付ける

`system` か `screen` の中に、`policy 名前 { when fail … }` と書く。中に書けるのは `when fail` だけ。

```furumospec excerpt
policy 一時的な失敗 {
  when fail 通信エラー { fail 一時的に利用不可 }
  when fail 結果不明 { fail 一時的に利用不可 }
}
```

### `call` の中で `policy` を使う

`call` のブロックの中に `policy 名前` と書くと、furumoは、そこに `policy` の中身を書いたものとして読む。同じ `fail` を、`policy` とじかに書いた `when` の両方で受けると、furumoがエラーにする。`policy` の中に、呼び出し先が返さない `fail` があっても、furumoがエラーにする。

```furumospec excerpt
call 保管庫.持ち主を検索する() {
  policy 一時的な失敗
  when result 持ち主がいる { result 確認完了 }
  when fail 持ち主がいない { fail 持ち主がいない }
}
```

## `send`

### 送るだけで、結果を受け取らない

`send system名.名前()` は、送るだけの文。ブロックを持たない。送った先の `fail` は、送った側に影響しない。furumoが生成するテスト仕様書では、テスト対象外への `send` が、事後条件に「…に「…」を送ってある」と載る。`command` の `operation` の呼び出しが「…の「…」を呼び出してある」と載るのと同じ（`furumo guide system`）。

```furumospec excerpt
send 通知.保存を知らせる()
```

送った先がテスト対象でも、事後条件には、送ったことだけが出る。送った先の処理は、その `entry` のユースケースのシナリオでテストする。E2Eテストでは、文の最後に「（応答を待たない送信。処理の結果は、ここでは確かめない）」が付く。

## `process` と `call self`

### 複数のトリガーが使う処理をまとめる

`process 名前(引数: entity) { … }` と書く。引数が無いときも `()` を書く。`system` の直下の `process` は、`result` か `fail` で終える。`screen` の中の `process` は、その画面の `state` を使えて、`result` と `fail` の文を書かない。

```furumospec excerpt
process 持ち主を確認する() {
```

### 同じ処理をやり直す

`call self` は、囲んでいる `process` を、いまの `state` で最初から実行し直す。ブロックの最後の文にだけ書ける。繰り返しが終わる条件が `state` に無いと、furumoが警告する。終わる条件が呼び出し先の中にある（次ページが無くなれば終わり）なら、人に確認して、そのままにする。

```furumospec excerpt
when result 次ページあり { call self }
```

## `tx` と `idempotent`

### 途中で失敗したら、中の遷移を無かったことにする

`tx { … }` は、トランザクションの範囲。中で `fail` が起きると、furumoは、中の遷移が起きなかったものとして読む。中の呼び出しを `cancel` の文で止めたときと、アプリを終了したときも、同じである。`when cancel` の遷移元は、`tx` が始まる前の値で書く。

```furumospec excerpt
tx {
  move 下書き.有無: あり to なし
  call 保管庫.メモを書き込む(メモ) {
```

### 2回受けても、1回受けたときと同じになる

`entry 名前 command by 発生元 idempotent` は、2回受けても、1回受けたときに到達できる `state` のどれかになる、という主張。furumoが検査する。何度実行しても同じになる書き込みは、遷移元に遷移先の値も並べる（`未保存 | 保存済み to 保存済み`）。並べると、同じ `entry` が待つ間に重なっても、遷移元の不整合のエラーにならない。

```furumospec excerpt
result 書き込み完了 { move 対象.保存: 未保存 | 保存済み to 保存済み }
…
entry メモを保存する command by 利用者 idempotent {
```

## 例の全体

サーバーの例。furumoは、「保存済み」と「なし」から出る遷移が無いという警告を報告する。

```furumospec
actor 利用者

shape ネットワーク越し {
  fail 通信エラー not applied
  fail 結果不明 maybe applied
}

system 保管庫 as ネットワーク越し {
  entity メモ {
    state 保存: 未保存 { describe "メモを保存していない" }
              | 保存済み { describe "メモを保存した" }
  }

  operation メモを書き込む command(対象: メモ) {
    result 書き込み完了 { move 対象.保存: 未保存 | 保存済み to 保存済み }
  }

  operation 持ち主を検索する query {
    result 持ち主がいる
    fail 持ち主がいない
  }
}

system 通知 as ネットワーク越し {
  operation 保存を知らせる command { result 送信完了 }
}

system メモサーバー as ネットワーク越し {
  entity 下書き {
    external "このfurumospecの操作では作らない"
    state 有無: あり { describe "下書きがある" }
              | なし { describe "下書きが無い" }
  }

  policy 一時的な失敗 {
    when fail 通信エラー { fail 一時的に利用不可 }
    when fail 結果不明 { fail 一時的に利用不可 }
  }

  process 持ち主を確認する() {
    call 保管庫.持ち主を検索する() {
      policy 一時的な失敗
      when result 持ち主がいる { result 確認完了 }
      when fail 持ち主がいない { fail 持ち主がいない }
    }
  }

  entry メモを保存する command by 利用者 idempotent {
    given メモ: 保管庫.メモ "保存するメモ"
    given 下書き: 下書き "そのメモの下書き"

    call 持ち主を確認する() {
      when result 確認完了 { }
      when fail 持ち主がいない { fail 持ち主がいない }
      when fail 一時的に利用不可 { fail 一時的に利用不可 }
    }
    when 下書き.有無 is なし { result 保存済み }
    when 下書き.有無 is あり {
      tx {
        move 下書き.有無: あり to なし
        call 保管庫.メモを書き込む(メモ) {
          when result 書き込み完了 { }
          when fail 通信エラー { fail 書き込み失敗 }
          when fail 結果不明 { fail 書き込みの結果が不明 }
        }
      }
      send 通知.保存を知らせる()
      result 保存完了
    }
  }
}
```

アプリの例。furumoは、「読み込み中止」から出る遷移が無いという警告と、「読み込み中」に戻る `call self` の繰り返しが終わる条件がfurumospecから決まらないという警告を報告する。

```furumospec
actor 利用者

shape ネットワーク越し { fail 通信エラー }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 一覧を取得する query {
    result 次ページあり
    result 次ページなし
  }
}

system 端末 as 端末の中 {
  operation 振動させる command { result 振動完了 }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }

  screen 一覧 {
    state 読み込み状態: 読み込み前 { show "読み込み中と表示される" }
                      | 読み込み中 { show "読み込み中と表示される" }
                      | 読み込み済み { show "メモの一覧が表示される" }
                      | 読み込み失敗 { show "読み込めなかったと表示される" }
                      | 読み込み中止 { show "読み込みを止めたと表示される" }

    process 一覧を読み込む() {
      call サーバー.一覧を取得する() {
        when result 次ページあり { call self }
        when result 次ページなし {
          move 読み込み状態: 読み込み中 to 読み込み済み
          call 端末.振動させる()
        }
        when fail 通信エラー { move 読み込み状態: 読み込み中 to 読み込み失敗 }
        when cancel { move 読み込み状態: 読み込み中 to 読み込み中止 }
      }
    }

    do 最初に読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call 一覧を読み込む()
    }

    on 止めるボタンを押す by 利用者 {
      when 読み込み状態 is 読み込み中 { cancel 最初に読み込む }
      when 読み込み状態 is 読み込み前 | 読み込み済み | 読み込み失敗 | 読み込み中止 { never "止めるボタンは、読み込み中だけ表示される" }
    }

    on 閉じるボタンを押す by 利用者 { go exit }
  }
}
```
