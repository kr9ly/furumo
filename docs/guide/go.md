# go: 画面の遷移

このページは、画面の遷移（`go`）と、戻ったときの値と、アプリを閉じたときの値の規則を、1つずつ並べる。規則ごとに、その規則の行だけを抜き出した例を付ける。例の全体は、ページの最後にある。画面とトリガー、見えるものは `furumo guide screen` にある。呼び出しを待っている間に画面を離れたときの `cancel` と `when cancel` は `furumo guide call` にある。

## 画面を切り替える

### ほかの画面へ行き、離れた画面を残すか無くすかを書く

トップレベルの画面へ行く `go` には、`push`（離れた画面を残し、`go back` でそこへ戻れる）か `replace`（離れた画面を無くす）のどちらかを必ず書く。`go replace` が無くすのは、いまの画面だけで、その下に積んだ画面は残る。`go 画面` とだけ書くと、furumoがエラーにする。

```furumospec excerpt
go push 詳細
```

### アプリの起動は `go replace` で書く

アプリの起動（`system` の直下の `on`)は `go replace` で書く。通知を開く操作は、開く前の画面へ戻れるなら `go push`、戻れないなら `go replace` で書く。

```furumospec excerpt
on 起動する by 利用者 {
  go replace 一覧
}
```

起動の操作が2つ以上あるときは、ふつうの起動を先に書く。furumoは、操作の数が同じなら、先に書いた起動の操作を、テスト仕様書の手順に使う。

### 前の画面へ戻る

`go back` は、前の画面へ戻る。`go replace` で入った画面の `go back` は、無くした画面の1つ下へ戻る。戻る先が1度も無い `go back` は、furumoがエラーにする。

```furumospec excerpt
go back
```

### 指定した画面まで戻る、積んだ画面を全部開き直す

`go back 画面` は、下にあるその画面まで、上の画面を全部閉じる。戻った画面の値は、`go back` と同じ。`go reset 画面` は、積んだ画面を全部無くしてから、その画面を開き直す。値は初期値になる。戻る先の画面が1度も無い `go back 画面` は、furumoがエラーにする。

```furumospec excerpt
go back 一覧
```

```furumospec excerpt
go reset 一覧
```

### 遷移した時点で見えるものの順

遷移先の `state` は初期値になる。遷移した時点で見えるものは、遷移の文の `show`、画面の直下の `show`、初期値の `show` の順。

### 離れた画面の呼び出しは止まる

表示されていない画面のトリガーは起きない。`go push` で離れた画面と、タブで隠れた入れ子の画面は、隠れている（値は残り、戻ったときにその値から始まる）。`go replace`、`go back`、`go reset`、`go exit` で離れた画面は無くなる。どちらでも、その画面で呼び出しを待っているトリガーは止まり、呼び出しの続きは実行されない。呼び出し先の `entry` は、残りの処理を最後まで実行したものとして読む。隠れても続けたい処理は、`system` の直下か `process` に書き、結果を `entity` に入れる。

### アプリを閉じる

`go exit` は、アプリを閉じる。閉じたあとは、`system` の直下の `on`（起動する）で、また起動できる。furumoは、書いていない閉じる操作を、手順に足さない。書いた操作だけでは、ユースケースのトリガーの前の状態を準備できないときだけ、テスト仕様書の手順に「アプリを強制終了する」の行を足す。アプリは、どの状態からでも終了しうるため。

```furumospec excerpt
on 閉じるボタンを押す by 利用者 {
  go exit
}
```

## 閉じても残る値

### `entity` に、閉じたあとに残るかを書く

`go exit` か起動の操作がある `system` では、`state` を持つ `entity` の名前のあとに、アプリが終了したあとに `state` が残るか（`exit keep`)、初期値に戻るか（`exit reset`)を必ず書く。書いていなければ、furumoがエラーにする。アプリは、`go exit` を書いた操作を通らずに終了することもある（利用者の強制終了、OSがプロセスを止める）。アプリは、どの状態からでも終了しうる。起動の操作は、終了のあとに起きる。画面の `state` は、閉じると画面ごと無くなるので、書かない。

```furumospec excerpt
entity 端末 exit keep {
```

```furumospec excerpt
entity 下書き exit reset {
```

## 戻ったときの値

### 戻った画面の値は、離れたときのまま

`go back` で戻った画面の `state` は、離れたときの値のまま。初期値を条件にした `do` は、戻っても、もう1度は起きない。

### 違う値で戻るなら `leave to` を書く

離れたときと違う値で戻るなら、その値に `leave to 値` を書く。その値のまま `go push` で離れると、`state` は戻ったときにその値になる。`leave to` の分岐先は、同じ `state` の値で、`leave to` を持たない値にする。値の中の `state` の値で、外側の `state` の値へ戻すときは、`leave to 読み込み状態: 読み込み前` と `state` の名前を付ける。その中の値のときだけ、戻ったときに読み込み直す、と書ける。外側の値にも `leave to` を書くと、エラーになる。

```furumospec excerpt
| 読み込み中 { show "読み込み中と表示される"; leave to 読み込み前 }
```

### 待っている呼び出しのある値に `leave to` が無いと、furumoがエラーにする

呼び出しを待っているあいだの値のまま `go push` で離れられるのに、その値に `leave to` が無いと、furumoがエラーにする。画面を離れると呼び出しは止まるので、戻ったときにどの値になるかを書く必要がある。入れ子の画面がタブで隠れるときも同じ。待っているあいだの値は、呼び出しの前に `move` で入れて、結果を受け取るブロックで出る値（読み込み中、送信中）と、`do` の `while` で待つ値である。結果を受け取るブロックが変える兄弟の値（次ページあり）は、待っているあいだの値ではないので、`leave to` が無ければ、離れたときのまま残る。

### 離れたときの値を書かないと決める

このfurumospecでは、離れたときの値を決めないと人が決めたら、`system` に `leave { untested "理由" }` を書く。書くと、furumoは `leave to` の書き落としを報告しなくなる。これを書く前に、人に確認する。

```furumospec excerpt
leave { untested "離れたときの値は、このfurumospecでは決めない" }
```

### いつも読み込み直したいなら、離れる前に初期値へ移す

いつも読み込み直したい画面は、離れる `go` の前に、`state` を初期値へ移しておいてもよい。

```furumospec excerpt
move 読み込み状態: 読み込み済み to 読み込み前
go push 詳細
```

## 例の全体

メモ帳アプリの、画面を行き来する例。一覧から詳細へ、詳細から編集へ進み、保存すると一覧まで戻る。設定からはログアウトで一覧へ開き直せる。

```furumospec
actor 利用者

shape 端末の中 { }

system アプリ as 端末の中 {
  on 起動する by 利用者 {
    describe "アプリを起動する"
    go replace 一覧
  }

  screen 一覧 {
    describe "メモの一覧の画面"
    show "メモの一覧が表示される"

    on メモを選ぶ by 利用者 {
      go push 詳細
    }

    on 設定ボタンを押す by 利用者 {
      go push 設定
    }
  }

  screen 詳細 {
    describe "メモの詳細の画面"
    show "メモの本文が表示される"

    on 編集ボタンを押す by 利用者 {
      go push 編集
    }

    on 戻るボタンを押す by 利用者 {
      go back
    }
  }

  screen 編集 {
    describe "メモの編集の画面"
    show "メモの編集画面が表示される"

    on 保存ボタンを押す by 利用者 {
      go back 一覧
    }
  }

  screen 設定 {
    describe "設定の画面"
    show "設定が表示される"

    on ログアウトボタンを押す by 利用者 {
      go reset 一覧
    }

    on 戻るボタンを押す by 利用者 {
      go back
    }

    on 閉じるボタンを押す by 利用者 {
      go exit
    }
  }
}
```

同じメモ帳アプリの、閉じても残る値がある例。一覧の読み込みは、設定へ寄り道しても止まらずに戻せる。ログインの状態は閉じても残るが、下書きは閉じると消える。`端末` と `下書き` は、`exit keep` と `exit reset` の書き方を見せるためだけに置き、遷移は書いていない。furumoは、この2つの `entity` に遷移が無いという警告を報告する。

```furumospec
actor 利用者

shape ネットワーク越し { fail 通信エラー }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 新着を取得する query { result 取得完了 }
}

system アプリ as 端末の中 {
  entity 端末 exit keep {
    state ログイン: 未ログイン | ログイン中
  }
  entity 下書き exit reset {
    state 入力状態: 未入力 | 入力中
  }

  leave { untested "離れたときの値は、このfurumospecでは決めない" }

  on 起動する by 利用者 {
    describe "アプリを起動する"
    go replace 一覧
  }

  screen 一覧 {
    describe "メモの一覧の画面"
    state 読み込み状態: 読み込み前 { show "読み込み中と表示される" }
                      | 読み込み中 { show "読み込み中と表示される"; leave to 読み込み前 }
                      | 読み込み済み { show "メモの一覧が表示される" }

    do 最初に読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.新着を取得する() {
        when result 取得完了 { move 読み込み状態: 読み込み中 to 読み込み済み }
        when fail 通信エラー { move 読み込み状態: 読み込み中 to 読み込み前 }
      }
    }

    on 設定ボタンを押す by 利用者 {
      go push 設定
    }

    on メモを選ぶ by 利用者 {
      when 読み込み状態 is 読み込み済み {
        move 読み込み状態: 読み込み済み to 読み込み前
        go push 詳細
      }
      when 読み込み状態 is 読み込み前 | 読み込み中 { never "メモは、読み込めたときだけ表示される" }
    }

    on 閉じるボタンを押す by 利用者 {
      go exit
    }
  }

  screen 設定 {
    describe "設定の画面"
    show "設定が表示される"
    on 戻るボタンを押す by 利用者 {
      go back
    }
  }

  screen 詳細 {
    describe "メモの詳細の画面"
    show "メモの本文が表示される"
    on 戻るボタンを押す by 利用者 {
      go back
    }
  }
}
```
