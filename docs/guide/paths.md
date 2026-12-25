# paths: 別の画面から戻る経路と、キャンセルする経路

このページは、別の画面から戻る経路、`cancel` の文でキャンセルする経路、ほかのシナリオを事前に実行する `setup` と `meanwhile` の規則を、1つずつ並べる。`usecase`、`from`、`case`、`scenario` の基本の書き方は `furumo guide usecase` にある。

## 別の画面から戻る経路

### `leave to` を書いた値の経路を `scenario` にする

`leave to` を書いた値のまま別の画面から戻る経路は、エージェントが `scenario` か `untested` にする。戻る操作（`go back` を書いたトリガー）を `from` にし、離れたときの画面がどの値だったかを `case 画面.state is 値 { … }` に書く。入れ子の画面（タブ）の `state` は、その画面の名前で書く。下の例では、「読み込み中」に `leave to` があり、通知の画面の「戻る」を `from` にする。`case` の行は、次の規則の例にある。

```furumospec excerpt
| 読み込み中 { describe "読み込んでいる"; show "読み込み中と表示される"; leave to まだ }
…
from アプリ.通知.戻る {
```

### 離れる操作を、ユースケースのトリガーの前の手順に入れる

furumoは、その値のときに `go push` で離れる操作を、ユースケースのトリガーの前の手順に入れる。戻ったあとの期待結果には、戻った先の値の `show` と、そこから始まる `do` の結果が載る。

### 離れる操作が2つ以上あれば、`by` で1つを決める

その画面を離れる操作が2つ以上あれば、エージェントは `by` で1つを決める。決めなければ、furumoがエラーで聞く。

```furumospec excerpt
case 一覧.表示 is 読み込み中 by アプリ.一覧.通知を開く { scenario 読み込み中に通知を開いて戻ると読み込み直す }
```

`by` には、トリガーを `system.画面.トリガー` の形で書く（`system` の直下のトリガーは `system.トリガー`）。候補は、その値のまま、戻る先の画面を `from` の画面へ離れる操作。隣のタブのトリガーは、候補に入らない。

### どの画面から来ても同じ受け方なら、代表の経路を書いて、残りを `case leave rest` にまとめる

ログインし直す画面のように、どの画面からでも `go push` で来て `go back` で戻る画面では、戻る経路が、戻る先の画面と値の数だけある。`policy` の中の `go push` も、離れる操作に数える。エージェントは、代表の経路の1件を `case` に書いてシナリオにし、残りを `case leave rest { untested "…" }` で受ける。`case leave rest` は、同じ位置の別の画面から戻る経路の `case` が取らない、`leave to` のある値で戻る経路を全部取る。中には `untested` だけを書く。テストしたい経路は、`case` に出す。`leave to` の無い値で戻る経路は、別の画面から戻る経路の `case` に入らず、あとの文へ進む。`furumo coverage` が、`case leave rest` の取った画面と値を並べる。

```furumospec excerpt
case 一覧.表示 is 読み込み中 { scenario ログインし直すと一覧を読み込み直す }
case leave rest { untested "どの画面から来ても同じ受け方。一覧で確かめる" }
scenario ログインし直して前の画面へ戻る
```

## `cancel` の文でキャンセルする経路

### `cancel` の文で止められた経路を `case` で書く

`cancel` の文で止められうる呼び出しが止められた経路は、エージェントが `scenario` か `untested` にする。呼び出しを持つトリガーを `from` にし、`case 呼び出し is cancel { … }` と書く。

```furumospec excerpt
case サーバー.一覧を読む is cancel { scenario 読み込み中に止める }
```

### 画面が自分で始める処理の呼び出しは、その処理へ続く `on` を `from` にする

`from` には `do` を書けない。表示されたときに読み込む `do` の呼び出しをキャンセルする経路は、エージェントが、その `do` へ続く `on`（起動する、など）を `from` にして、`case 呼び出し is cancel` を書く。`untested` も、同じ場所に書ける。離れて戻った画面で始まり直す `do` の呼び出しをキャンセルする経路は、戻る操作を `from` にし、離れたときの値の `case` の中に `case 呼び出し is cancel` を書く。

```furumospec excerpt
from アプリ.起動する {
…
case サーバー.一覧を読む is cancel { scenario 読み込みを止める }
```

### キャンセルする操作を、ユースケースのトリガーのあとの手順に入れる

furumoは、キャンセルする操作を、ユースケースのトリガーのあとの行に手順として入れる。期待結果には、キャンセルする操作の結果と、`when cancel` の中の `move` の先の値の `show` が載る。キャンセルする操作が2つ以上あれば、`case 呼び出し is cancel by トリガー { … }` と、`by` で1つを決める。

## 書いていなければ `coverage` が報告する

別の画面から戻る経路も、`cancel` の文でキャンセルする経路も、`scenario` も `untested` も書いていなければ、`furumo coverage` が `paths that no scenario covers` に並べる。

## ほかのシナリオを事前に実行する

### 操作でしか準備できない事前条件は `setup` で事前に実行する

`scenario 名前 { setup ほかのシナリオ }` は、手順の最初にそのシナリオを行う。エージェントは、データでは準備できない事前条件（この質問にはすでに回答されている、など）に使う。`setup` は2つ以上並べられ、書いた順に行う。

```furumospec excerpt
scenario 回答を直す {
  setup 回答する.回答する
```

### 名前が重なるときは `usecase` の名前を付ける

指すシナリオは、名前だけで書く。同じ名前の `scenario` が別の `usecase` にもあるときは、エージェントが `usecase名.シナリオ名` と `usecase` の名前を付けて書く。名前だけで書いて候補が決まらないと、furumoがエラーで候補を並べる。書いた場所の `usecase` のものが優先される、ということは無い。

```furumospec excerpt
setup 回答する.回答する
```

### 指すシナリオが求める `state` を作らなければエラーにする

指したシナリオが、このシナリオが求める `entity` の `state` を作らなければ、furumoがエラーにする。画面の `state` は対象にならない。データで準備できる事前条件には使わない。E2Eテストで、サーバーのデータを事前に実行する操作で準備するときは、`e2e` の中に書く（`furumo guide e2e`）。

## 別の人が同時に行う

### `meanwhile` で、同じ `actor` の別の人が直前に行う

`scenario 名前 { meanwhile ほかのシナリオ by other actor }` は、ユースケースのトリガーの直前に、同じ `actor` の別の人がそのシナリオを行う。指し方は `setup` と同じ。

```furumospec excerpt
meanwhile 回答する.回答する by other 利用者
```

## 例の全体

アプリの例。`通知を開く` か `通知メニューを開く` で `一覧` の読み込み中に離れて戻ると、読み込みが `まだ` からやり直される。`止める` は、読み込み中の呼び出しを止める。

```furumospec
actor 利用者

shape ネットワーク越し { fail 届かない }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 一覧を読む query { result 読めた }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }

  screen 一覧 {
    state 表示: まだ { describe "読み込む前"; show "読み込むボタンが表示される" }
              | 読み込み中 { describe "読み込んでいる"; show "読み込み中と表示される"; leave to まだ }
              | 済み { describe "読み込んだ"; show "一覧が表示される" }
              | 読めない { describe "読み込めなかった"; show "読み込めなかったと表示される" }
              | 止めた { describe "止めた"; show "読み込みを止めたと表示される" }

    process 読み込む() {
      call サーバー.一覧を読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to 読めない }
        when cancel { move 表示: 読み込み中 to 止めた }
      }
    }

    on 読み込む by 利用者 {
      when 表示 is まだ | 読めない | 止めた {
        move 表示: まだ | 読めない | 止めた to 読み込み中
        call 読み込む()
      }
      when 表示 is 読み込み中 | 済み { ignore }
    }

    on 止める by 利用者 {
      when 表示 is 読み込み中 { cancel 読み込む; show "読み込みを止めたと表示される" }
      when 表示 is まだ | 済み | 読めない | 止めた { never "止めるボタンは、読み込み中だけ表示される" }
    }

    on 通知を開く by 利用者 { go push 通知 }
    on 通知メニューを開く by 利用者 { go push 通知 }
  }

  screen 通知 {
    show "通知の一覧が表示される"
    on 戻る by 利用者 { go back }
  }
}

usecase 読み込む by 利用者 {
  from アプリ.一覧.読み込む {
    case 表示 is まだ | 読めない | 止めた {
      case サーバー.一覧を読む is 読めた { scenario 読み込む }
      case サーバー.一覧を読む is 届かない { scenario 読み込めない }
      case サーバー.一覧を読む is cancel { scenario 読み込み中に止める }
    }
    case 表示 is 読み込み中 | 済み { scenario 読み込んでいる間にもう一度読み込むボタンを押しても何も起きない }
  }
}

usecase 止める by 利用者 {
  from アプリ.一覧.止める {
    case 表示 is 読み込み中 { scenario 止める }
  }
}

usecase 通知を開く by 利用者 {
  from アプリ.一覧.通知を開く
  scenario 通知を開く
}

usecase 戻る by 利用者 {
  from アプリ.通知.戻る {
    case 一覧.表示 is 読み込み中 by アプリ.一覧.通知を開く { scenario 読み込み中に通知を開いて戻ると読み込み直す }
  }
}
```

表示されたときに読み込む例。起動すると一覧へ行き、`読み込む` の `do` が読み込みを始める。`止める` が、その呼び出しを止める。furumoは、「止めた」から出る遷移が無いことと、一覧から出る `go` が無いことを警告する。

```furumospec
actor 利用者

shape ネットワーク越し { fail 届かない }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 一覧を読む query { result 読めた }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }

  screen 一覧 {
    state 表示: まだ { show "読み込み中と表示される" }
              | 読み込み中 { show "読み込み中と、止めるボタンが表示される" }
              | 済み { show "一覧が表示される" }
              | 読めない { show "読み込めなかったと表示される" }
              | 止めた { show "読み込みを止めたと表示される" }

    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.一覧を読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to 読めない }
        when cancel { move 表示: 読み込み中 to 止めた }
      }
    }

    on 止める by 利用者 {
      when 表示 is 読み込み中 { cancel 読み込む }
      when 表示 is まだ | 済み | 読めない | 止めた { never "止めるボタンは、読み込み中だけ表示される" }
    }
  }
}

usecase 一覧を見る by 利用者 {
  from アプリ.起動する {
    case サーバー.一覧を読む is 読めた { scenario 起動して一覧を見る }
    case サーバー.一覧を読む is 届かない { scenario 起動して読み込めない }
    case サーバー.一覧を読む is cancel { scenario 読み込みを止める }
  }
}
```

どの画面から来ても同じ受け方の例。一覧の画面と履歴の画面は、読み込みでログインが切れると、`policy` の `go push` でログインし直す画面へ行く。ログインし直すと戻って、読み込み直す。代表の経路は一覧の画面で、履歴の画面から戻る経路は `case leave rest` にまとめる。

```furumospec
actor 利用者

shape ネットワーク越し { fail 届かない; fail 切れた }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 一覧を読む query { result 読めた }
  operation 履歴を読む query { result 読めた }
}

system アプリ as 端末の中 {
  policy ログインし直す {
    when fail 切れた { go push ログインし直す }
  }

  on 起動する by 利用者 { go replace 一覧 }

  screen 一覧 {
    state 表示: まだ { describe "読み込む前"; show "読み込み中と表示される" }
              | 読み込み中 { describe "読み込んでいる"; show "読み込み中と表示される"; leave to まだ }
              | 済み { describe "読み込んだ"; show "一覧が表示される" }
              | 読めない { describe "読み込めなかった"; show "読み込めなかったと表示される" }

    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.一覧を読む() {
        policy ログインし直す
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to 読めない }
      }
    }

    on 履歴へ進む by 利用者 {
      when 表示 is 済み { go push 履歴 }
      when 表示 is まだ | 読み込み中 | 読めない { ignore }
    }
  }

  screen 履歴 {
    state 表示: まだ { describe "読み込む前"; show "読み込み中と表示される" }
              | 読み込み中 { describe "読み込んでいる"; show "読み込み中と表示される"; leave to まだ }
              | 済み { describe "読み込んだ"; show "履歴が表示される" }
              | 読めない { describe "読み込めなかった"; show "読み込めなかったと表示される" }

    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.履歴を読む() {
        policy ログインし直す
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to 読めない }
      }
    }

    on 戻る by 利用者 { go back }
  }

  screen ログインし直す {
    show "ログインが切れたと表示される"
    on ログインし直す by 利用者 { go back }
  }
}

usecase ログインし直す by 利用者 {
  from アプリ.ログインし直す.ログインし直す {
    case 一覧.表示 is 読み込み中 { scenario ログインし直すと一覧を読み込み直す }
    case leave rest { untested "どの画面から来ても同じ受け方。一覧で確かめる" }
    scenario ログインし直して前の画面へ戻る
  }
}
```

サーバーの例。`回答を直す` は、`回答する` が済んでいないと準備できない事前条件なので `setup` で事前に実行する。`meanwhile` は、回答している間にほかの利用者が同じ質問に回答しようとする場合。「回答済み」は終わりの値で、そこから出る遷移を書いていない。furumoは、出る遷移が無いことと、そこから続くトリガーが無いノードがあることを警告する。

```furumospec
actor 利用者

shape ネットワーク越し { fail 通信できない not applied }

system サーバー as ネットワーク越し {
  entity 質問 {
    state 状態: 未回答 { describe "まだ回答されていない" }
              | 回答済み { describe "回答された" }
  }

  entry 回答する command by 利用者 {
    given 質問: 質問 "回答する質問"
    when 質問.状態 is 未回答 {
      move 質問.状態: 未回答 to 回答済み
      result 回答した
    }
    when 質問.状態 is 回答済み { fail 既に回答済み }
  }

  entry 回答を直す command by 利用者 {
    given 質問: 質問 "直す回答のある質問"
    when 質問.状態 is 回答済み { result 直した }
    when 質問.状態 is 未回答 { fail まだ回答されていない }
  }
}

usecase 回答する by 利用者 {
  from サーバー.回答する {
    case 質問.状態 is 未回答 { scenario 回答する }
    case 質問.状態 is 回答済み { untested "二重に回答することはテストしない" }
  }
}

usecase 回答を直す by 利用者 {
  from サーバー.回答を直す
  scenario 回答を直す {
    setup 回答する.回答する
    meanwhile 回答する.回答する by other 利用者
  }
}
```
