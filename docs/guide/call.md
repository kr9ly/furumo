# call: 呼び出しと結果

このページは、呼び出しの文（`call`）と、呼び出しの結果を受け取る書き方の規則を、1つずつ並べる。規則ごとに、その規則の行だけを抜き出した例を付ける。例の全体は、ページの最後にある。

## 呼び出す

### ほかの `system` の処理を呼び出す

エージェントは、ほかの `system` の `entry` と `operation` を、`call system名.名前() { … }` で呼び出す。

```furumospec excerpt
call 保管庫.書き込む(メモ) {
```

### 自分の `system` の `process` を呼び出す

自分の `system` の `process` は、`system` の名前を付けずに `call 名前() { … }` と書く。

```furumospec excerpt
call 持ち主を確かめる() {
```

### 自分の `system` の `decision` を呼び出す

`decision` も、`call 名前() { when result … when fail … }` で呼び、選ぶ結果を全部受け取る。待つ呼び出しではないので、`when cancel` と `policy` は書けない。`usecase` の `case` には、`case system名.decision名 is 結果` と、`system` の名前を付けて書く。宣言の書き方と例は `furumo guide system` にある。

### 引数を渡す

引数には、`given` の名前か、引数の名前を書く。

```furumospec excerpt
given メモ: 保管庫.メモ "保存するメモ"
…
call 保管庫.書き込む(メモ) {
```

## 結果を受け取る

### 結果ごとにブロックを書く

`call` のブロックの中に、`when result 名前 { … }` と `when fail 名前 { … }` を書く。ブロックを読み終えたら、furumoは `call` の次の文へ進む。進むだけなら `{ }` を書く。

```furumospec excerpt
call 持ち主を確かめる() {
  when result 確かめた { }
  when fail 持ち主がいない { fail 保存できない }
  when fail 一時的に使えない { fail 一時的に使えない }
}
```

### 返しうるものを全部受け取る

呼び出し先が返す `result` と `fail` と、呼び出し先の `shape` に並べた `fail` を、全部受け取る。漏れがあっても、呼び出し先が返さないものを受け取っても、furumoがエラーにする。下の `探す` は、`shape` の `届かない` と `成否が分からない` も返す。この例では `policy` で受けている（「`policy`」の節）。

```furumospec excerpt
operation 探す query {
  result 見つかった
  fail 見つからない
}
```

### `when` を書かずに次へ進む

`fail` が1つも無く、`result` が1つ以下の呼び出しだけは、ブロックを書かずに次の文へ進める。`shape` に `fail` が無い `system` の呼び出しが、これにあたる。

```furumospec excerpt
call 端末.震わせる()
```

### `entry` と `process` を、`result` か `fail` で終える

`entry` と、`system` の直下の `process` の中では、全部の経路を `result 名前` か `fail 名前` の文で終える。受け取った `fail` をそのまま返すときも、名前を書く。`fail` は、目的を果たせなかったこと。`result` は、目的は果たしたが結果が分かれること。

```furumospec excerpt
when result 見つかった { result 確かめた }
when fail 見つからない { fail 持ち主がいない }
```

### 画面のトリガーでは、`result` と `fail` の文を書かない

画面の `on`、`do`、`process` の中では、`result` と `fail` の文を書かない。`when fail` のブロックを読み終えると、そのトリガーは終わる。

```furumospec excerpt
when fail 届かない { move 表示: 読み込み中 to 読めない }
```

## `cancel` と `when cancel`

### 待っている呼び出しを止める

`cancel トリガー名` と書くと、そのトリガーが呼び出しを待っていれば、止める。`cancel all` は、その `system` の画面とトリガーの全部を止める。`entry` は止めない。書けるのは、画面の `on`、`do`、`process` と、`system` の直下の `on`、`do`。

```furumospec excerpt
on 止める by 利用者 {
  when 表示 is 読み込み中 { cancel 最初に読み込む }
```

### 止められうる呼び出しに `when cancel` を書く

ほかのトリガーの `cancel` で止められうる呼び出しには、`when cancel { … }` を書く。書いていなければ、furumoがエラーにする。エラーの文に、止めるトリガーの名前が出る。中に書けるのは、`move`、`show`、`when`、`never` だけ。何もしないなら `when cancel { }` と書く。止められた経路のテストの書き方は、`furumo guide paths` にある。

```furumospec excerpt
when cancel { move 表示: 読み込み中 to 止めた }
```

### `when cancel` の中を読む時点

furumoは、`when cancel` の中を、止めたトリガーが終わったあとに読む。止めたトリガーが `state` を変えていれば、変えたあとの値から読む。そのときは、遷移元に両方の値を並べる（`move 表示: 読み込み中 | 止めている to 止めた`）。

### 止まったことで見えるものは `show` に書く

止まったことで確認したいこと（読み込み中の表示が消える、など）は、値の `show` に書く。furumoが生成するテスト仕様書の期待結果には、書いた `show` だけが載る。

```furumospec excerpt
| 止めた { show "読み込みを止めたと表示される" }
```

### `when cancel` を書けない場所

`entry` と、`system` の直下の `process` の中の `call` には、書けない。自分の `process` を呼ぶ `call` にも書けない。止まるのは、`process` の中にある、ほかの `system` への `call` なので、そこに書く。止められることの無い呼び出しに書くと、furumoが警告する。画面を離れて止まった呼び出しでは、furumoは `when cancel` を読まない。離れたときの値は、`leave to` に書く（`furumo guide go`）。

## `policy`

### よくある `fail` の受け方に名前を付ける

`system` か `screen` の中に、`policy 名前 { when fail … }` と書く。中に書けるのは `when fail` だけ。

```furumospec excerpt
policy 一時的な失敗 {
  when fail 届かない { fail 一時的に使えない }
  when fail 成否が分からない { fail 一時的に使えない }
}
```

### `call` の中で `policy` を使う

`call` のブロックの中に `policy 名前` と書くと、furumoは、そこに `policy` の中身を書いたものとして読む。同じ `fail` を、`policy` とじかに書いた `when` の両方で受けると、furumoがエラーにする。`policy` の中に、呼び出し先が返さない `fail` があっても、furumoがエラーにする。

```furumospec excerpt
call 保管庫.探す() {
  policy 一時的な失敗
  when result 見つかった { result 確かめた }
  when fail 見つからない { fail 持ち主がいない }
}
```

## `send`

### 送るだけで、結果を受け取らない

`send system名.名前()` は、送るだけの文。ブロックを持たない。送った先の `fail` は、送った側に影響しない。furumoが生成するテスト仕様書では、テスト対象外への `send` が、事後条件に「…に「…」を送ってある」と載る。`command` の `operation` の呼び出しが「…の「…」を呼び出してある」と載るのと同じ（`furumo guide system`）。

```furumospec excerpt
send 通知.知らせる()
```

送った先がテスト対象でも、事後条件には、送ったことだけが出る。送った先の処理は、その `entry` のユースケースのシナリオでテストする。E2Eテストでは、文の最後に「（応答を待たない送信。処理の結果は、ここでは確かめない）」が付く。

## `process` と `call self`

### 複数のトリガーが使う処理をまとめる

`process 名前(引数: entity) { … }` と書く。引数が無いときも `()` を書く。`system` の直下の `process` は、`result` か `fail` で終える。`screen` の中の `process` は、その画面の `state` を使えて、`result` と `fail` の文を書かない。

```furumospec excerpt
process 持ち主を確かめる() {
```

### 同じ処理をやり直す

`call self` は、囲んでいる `process` を、いまの `state` で最初から実行し直す。ブロックの最後の文にだけ書ける。繰り返しが終わる条件が `state` に無いと、furumoが警告する。終わる条件が呼び出し先の中にある（続きが無くなれば終わり）なら、人に確認して、そのままにする。

```furumospec excerpt
when result 続きがある { call self }
```

## `tx` と `idempotent`

### 途中で失敗したら、中の遷移を無かったことにする

`tx { … }` は、トランザクションの範囲。中で `fail` が起きると、furumoは、中の遷移が起きなかったものとして読む。中の呼び出しを `cancel` の文で止めたときと、アプリを終了したときも、同じである。`when cancel` の遷移元は、`tx` が始まる前の値で書く。

```furumospec excerpt
tx {
  move 下書き.状態: 有る to 無い
  call 保管庫.書き込む(メモ) {
```

### 2回受けても、1回受けたときと同じになる

`entry 名前 command by 発生元 idempotent` は、2回受けても、1回受けたときに到達できる `state` のどれかになる、という主張。furumoが検査する。何度実行しても同じになる書き込みは、遷移元に遷移先の値も並べる（`無い | 済み to 済み`）。並べると、同じ `entry` が待つ間に重なっても、遷移元の不整合のエラーにならない。

```furumospec excerpt
result 書き込んだ { move 対象.保存: 無い | 済み to 済み }
…
entry 保存する command by 利用者 idempotent {
```

## 例の全体

サーバーの例。furumoは、「済み」と「無い」から出る遷移が無いという警告を報告する。

```furumospec
actor 利用者

shape ネットワーク越し {
  fail 届かない not applied
  fail 成否が分からない maybe applied
}

system 保管庫 as ネットワーク越し {
  entity メモ {
    state 保存: 無い { describe "メモを保存していない" }
              | 済み { describe "メモを保存した" }
  }

  operation 書き込む command(対象: メモ) {
    result 書き込んだ { move 対象.保存: 無い | 済み to 済み }
  }

  operation 探す query {
    result 見つかった
    fail 見つからない
  }
}

system 通知 as ネットワーク越し {
  operation 知らせる command { result 知らせた }
}

system メモサーバー as ネットワーク越し {
  entity 下書き {
    state 状態: 有る { describe "下書きがある" }
              | 無い { describe "下書きが無い" }
  }

  policy 一時的な失敗 {
    when fail 届かない { fail 一時的に使えない }
    when fail 成否が分からない { fail 一時的に使えない }
  }

  process 持ち主を確かめる() {
    call 保管庫.探す() {
      policy 一時的な失敗
      when result 見つかった { result 確かめた }
      when fail 見つからない { fail 持ち主がいない }
    }
  }

  entry 保存する command by 利用者 idempotent {
    given メモ: 保管庫.メモ "保存するメモ"
    given 下書き: 下書き "そのメモの下書き"

    call 持ち主を確かめる() {
      when result 確かめた { }
      when fail 持ち主がいない { fail 保存できない }
      when fail 一時的に使えない { fail 一時的に使えない }
    }
    when 下書き.状態 is 無い { result 保存済みだった }
    when 下書き.状態 is 有る {
      tx {
        move 下書き.状態: 有る to 無い
        call 保管庫.書き込む(メモ) {
          when result 書き込んだ { }
          when fail 届かない { fail 書き込めない }
          when fail 成否が分からない { fail 書き込めたか分からない }
        }
      }
      send 通知.知らせる()
      result 保存した
    }
  }
}
```

アプリの例。furumoは、「止めた」から出る遷移が無いという警告と、`call self` の繰り返しが終わる条件がfurumospecから決まらないという警告を報告する。

```furumospec
actor 利用者

shape ネットワーク越し { fail 届かない }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 一覧を読む query {
    result 続きがある
    result 終わり
  }
}

system 端末 as 端末の中 {
  operation 震わせる command { result 震えた }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }

  screen 一覧 {
    state 表示: まだ { show "読み込み中と表示される" }
              | 読み込み中 { show "読み込み中と表示される" }
              | 済み { show "メモの一覧が表示される" }
              | 読めない { show "読み込めなかったと表示される" }
              | 止めた { show "読み込みを止めたと表示される" }

    process 読み込む() {
      call サーバー.一覧を読む() {
        when result 続きがある { call self }
        when result 終わり {
          move 表示: 読み込み中 to 済み
          call 端末.震わせる()
        }
        when fail 届かない { move 表示: 読み込み中 to 読めない }
        when cancel { move 表示: 読み込み中 to 止めた }
      }
    }

    do 最初に読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call 読み込む()
    }

    on 止める by 利用者 {
      when 表示 is 読み込み中 { cancel 最初に読み込む }
      when 表示 is まだ | 済み | 読めない | 止めた { never "止めるボタンは、読み込み中だけ表示される" }
    }

    on 閉じる by 利用者 { go exit }
  }
}
```
