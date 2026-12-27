# usecase: シナリオとテスト仕様書

このページは、`usecase` でシナリオをくくる書き方と、`usecase` がテスト仕様書にどう対応するかの規則を、1つずつ並べる。別の画面から戻る経路と、キャンセルする経路の書き方は `furumo guide paths` にある。

## `usecase` と `from`

### 利用者の目的の単位で `usecase` を書く

エージェントは、利用者の目的1つにつき `usecase` を1つ書く。`scenario` 1つが、テスト仕様書のテストケース（経路が複数なら枝番）になり、テスト1つにあたる。途中の遷移、終わりの `state`、見えることは書かない。furumoが手順と期待結果を導く。

```furumospec excerpt
usecase 送る by 利用者 {
```

### `usecase` に `actor` を付けて、`show` を見る人を決める

`usecase 名前 by actor` と書くと、その `actor` が、テスト仕様書で `show` を見る人になる。

### ユースケースのトリガーを `from` に書く

エージェントは、`usecase` のトリガーを `from` に書く。書けるのは `actor` の `on` と `entry`。`do` は書けない。`on` のあとに続く `do`（遷移した先の画面と、初めに選ばれているタブの `do` を含む）まで、経路は続く。

```furumospec excerpt
from アプリ.送信.送る {
```

### ユースケースのトリガーが複数あればブロックにする

ユースケースのトリガーを複数書くときは、`from トリガー { … }` と全部をブロックにする。トリガーが1つなら、`from` のあとに `case` と `scenario` を並べてよい。2つの書き方は混ぜない。

```furumospec excerpt
from アプリ.完了.閉じる
scenario 完了の画面を閉じる
```

### 入口が違えば `from` を分ける

同じ目的へ違う入口から到達できるときも、エージェントは入口ごとに別の `from` を書く。

### アプリの操作と、それを受ける `entry` の両方に `usecase` を書く

エージェントは、アプリの操作の `usecase` と、それを受けるサーバーの `entry` を `from` にした `usecase` を、両方書く。サーバーの中の分岐（注文の状況、決済の結果）は、サーバーの `usecase` で検証する。

```furumospec excerpt
from サーバー.送る {
```

## `case` で経路を分ける

### 条件の値ごとに `case` を書く

`case 条件 is 値 { … }` は「この条件がこの値の場合」。条件は、経路の中の `when` の `state` か、結果を受け取る `call` の名前（`decision` の結果は `system名.decision名`）。`case` を入れ子にする形と、兄弟に並べる形は、同じ意味。`{ }` を読み終えたら、次の文へ進む。

```furumospec excerpt
case サーバー.送る is 送れた | 受付済みだった { scenario 利用者が送る { e2e } }
```

### `and` でつないだ `when` は、`state` ごとに `case` に書く

`when 宿泊.支払い is 支払済み and 宿泊.部屋 is 用意済み` は、`case 宿泊.支払い is 支払済み` にも、その中の `case 宿泊.部屋 is 用意済み` にも入る。`or` でつないだ `when` は、`case` で分けられない。`case` に書く `state` は、1つの `state` を見る `when` を入れ子にして書く。

```furumospec
shape 中 { }
system フロント as 中 { }
system サーバー as 中 {
  entity 宿泊 {
    state 支払い: 未払い { describe "まだ払っていない" } | 支払済み { describe "払った" }
    state 部屋: 清掃中 { describe "部屋を清掃している" } | 用意済み { describe "部屋の用意ができた" }
  }
  entry チェックインする command by フロント {
    given 宿泊: 宿泊 "チェックインする宿泊"
    when 宿泊.支払い is 未払い { fail 支払いが済んでいない }
    when 宿泊.支払い is 支払済み and 宿泊.部屋 is 清掃中 { fail 部屋の用意ができていない }
    when 宿泊.支払い is 支払済み and 宿泊.部屋 is 用意済み { result チェックインした }
  }
}
usecase チェックインする {
  from サーバー.チェックインする {
    case 宿泊.支払い is 支払済み {
      case 宿泊.部屋 is 用意済み { scenario チェックインする }
      case 宿泊.部屋 is 清掃中 { scenario 部屋の用意ができるまで待ってもらう }
    }
    case 宿泊.支払い is 未払い { scenario 支払いが済むまでチェックインできない }
  }
}
```

### `case` に無い分岐先は、どこにも入らない

同じ条件の `case` を並べたものが、1つの分岐。`case` に書いた値の分岐先だけが、その `scenario` に入る。聞いた分岐で `case` に無い分岐先に入った経路は、どの `scenario` にも入らない。`furumo coverage` が報告する。

```furumospec excerpt
case 表示 is 送信中 { scenario 送信中に送るボタンを押しても何も起きない }
case 表示 is 失敗 { untested "失敗の表示では、送るボタンは押せない。もう1度試すボタンのテストで確かめる" }
```

### 値ごとに `case` を分けると、経路が分かれる

`when 表示 is 送信中 | 失敗` に対して `case 表示 is 送信中` と `case 表示 is 失敗` を別に書くと、furumoは値ごとに別の経路として扱う。

```furumospec excerpt
case 表示 is 送信中 { scenario 送信中に送るボタンを押しても何も起きない }
```

### 書かなかった条件は、経路を絞らない

書かなかった条件は、経路を絞らない。furumoは、ユースケースのトリガーを起こせる状態へ至る操作を、テスト仕様書の手順として起動から導く。

`case` の中に `scenario` を書いても、同じである。そこから先の、同じ操作の中で分かれる経路（呼び出しの結果ごと）は、全部そのシナリオのテストケースになる。別のシナリオにするなら、呼び出しの結果まで `case` を書く。`setup` で指すシナリオは、全部のテストケースが同じ値を作るように、呼び出しの結果まで `case` を書く。

操作のあとに戻った画面が読み込み直すとき、furumoは、読み込みの結果を、テストケースのデータに合うものに選んで、事前条件に書く。データで1つに決まらないとき（外部システムの結果、データを変えない操作）は、手順で読んだときと同じ結果を選ぶ。別の結果を確かめたいときは、ユースケースの `case` に、戻った画面の値を書く。

### `many` と `given` の条件を書く

`many` の条件は `case any 名前 is 値 { }` のように `none`、`any`、`all` を付ける。`given` どうしを比べる条件は、2つの名前を並べる。

```furumospec excerpt
case any 注文.明細.状態 is 仮 { scenario 仮の明細がある場合に確定する }
```

## `scenario` に名前を付ける

### 合流した経路に `scenario` で名前を付ける

`scenario 名前` は「ここまでの場合に、この名前を付ける」。1つの `scenario` に、合流した複数の経路が入ってよい。名前は、`from` のブロックが複数あっても `usecase` の中で一意にする。同じ名前を2つ書くと、furumoがエラーにする。

```furumospec excerpt
case サーバー.送る is 送れた { scenario もう1度試して送る }
```

### テストしないと人が決めた場合は `untested` に書く

`untested "理由"` は、人がシナリオテストにしないと決めた場合に書く。エージェントは、テストしないことを自分で決めず、人に確認する。理由は必ず書く。

```furumospec excerpt
case 表示 is 失敗 { untested "失敗の表示では、送るボタンは押せない。もう1度試すボタンのテストで確かめる" }
```

### 人が手で実施すると決めたテストは `manual` に書く

`scenario 名前 { manual "理由" }` は、人が手で実施すると決めたテスト。エージェントは、人に確認してから書く。furumoは、このテストのマーカーを求めない。

```furumospec excerpt
case サーバー.送る is 受付済みだった { scenario もう1度試すと受付済みだった { manual "二重送信の確認を人が行うため" } }
```

### E2Eテストに載せる `e2e` の指定を `scenario` に書く

`scenario 名前 { e2e }` は、E2Eテストの仕様書に載せるシナリオの `e2e` の指定。選び方と、実行する経路の絞り方は `furumo guide e2e` にある。

```furumospec excerpt
case サーバー.送る is 送れた | 受付済みだった { scenario 利用者が送る { e2e } }
```

### `scenario` の警告に理由を添える

`scenario` の `{ }` に `@note "…"` を書くと、`furumo check` が、同じテストケースについて報告する警告に、その文を添える。

```furumospec excerpt
case サーバー.送る is 通信できない { scenario 通信できずに送れない { @note "通信環境を再現できないため、手元では確かめにくい" } }
```

### 経路が1本も無ければエラーにする

`case` も `scenario` も、適用できる経路が1本も無ければ、furumoがエラーにする。

## `group` で仕様書を分ける

### `group` で `usecase` をまとめ、仕様書をファイルに分ける

`group` が無いと、`usecase` が多いテスト仕様書とシーケンス図は、1つの大きいファイルになり、人が読まなくなる。`group 名前 { describe "…" usecase … }` で `usecase` を囲むと、仕様書が `group` ごとのファイルに分かれる。分ける単位は、機能のまとまり（カート、返品など）で、人が1回のレビューで読む範囲にする。迷ったら、エージェントは分け方を人に確認する。ファイルの分け方とは別に決めてよい。

```furumospec excerpt
group 送信 {
```

### 1つでも `group` を書いたら、全部の `usecase` を入れる

`group` を1つでも書いたら、全部の `usecase` を、どれかの `group` に入れる。入れていない `usecase` があれば、furumoがエラーにする。同じ名前の `group` を別のファイルに書くと、1つにまとまる。仕様書の目次の `group` の並びは、ファイルの名前の順に読んで、最初に現れた順になる。

### `group` を書いたら、`views` コマンドに出力先を付ける

エージェントは、`group` を書いたら、`furumo views scenario-tests` と `furumo views sequences` に `-out <ディレクトリ>` を付けて実行する。

## 確認すること

エージェントは、`furumo coverage` で `neither` が0、「path(s) end without reaching a scenario」の行が出ないこと、`paths that no scenario covers` と `operations that no scenario performs` が出ないことを確認する。前者には、別の画面から戻る経路とキャンセルする経路についての報告も含まれる（`furumo guide paths`）。そのあと `furumo views scenario-tests` の手順を読み、そのとおりに実施できるかを確認する。テスト仕様書が作りたいものと合っているかは、人に確認する。

## 例の全体

```furumospec
actor 利用者

shape ネットワーク越し { fail 通信できない not applied }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 送る command {
    result 送れた
    result 受付済みだった
  }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 送信 }

  screen 送信 {
    describe "送信の画面"
    state 表示: 入力中 { describe "送る前"; show "送るボタンが表示される" }
              | 送信中 { describe "送っている"; show "送信中と表示される" }
              | 失敗 { describe "送れなかった"; show "送れなかったことと、もう1度試すボタンが表示される" }

    process 送信する() {
      move 表示: 入力中 | 失敗 to 送信中
      call サーバー.送る() {
        when result 送れた { }
        when result 受付済みだった { }
        when fail 通信できない { move 表示: 送信中 to 失敗 }
      }
      go replace 完了
    }

    on 送る by 利用者 {
      describe "送るボタンを押す"
      when 表示 is 入力中 { call 送信する() }
      when 表示 is 送信中 | 失敗 { ignore }
    }

    on もう1度試す by 利用者 {
      describe "もう1度試すボタンを押す"
      when 表示 is 失敗 { call 送信する() }
      when 表示 is 入力中 | 送信中 { never "ボタンは、送れなかったときだけ表示される" }
    }
  }

  screen 完了 {
    describe "完了の画面"
    show "送れたと表示される"
    on 閉じる by 利用者 { go exit }
  }
}

group 送信 {
  describe "送信の機能"

  usecase 送る by 利用者 {
    from アプリ.送信.送る {
      case 表示 is 入力中 {
        case サーバー.送る is 送れた | 受付済みだった { scenario 利用者が送る { e2e } }
        case サーバー.送る is 通信できない { scenario 通信できずに送れない { @note "通信環境を再現できないため、手元では確かめにくい" } }
      }
      case 表示 is 送信中 { scenario 送信中に送るボタンを押しても何も起きない }
      case 表示 is 失敗 { untested "失敗の表示では、送るボタンは押せない。もう1度試すボタンのテストで確かめる" }
    }

    from アプリ.送信.もう1度試す {
      case サーバー.送る is 送れた { scenario もう1度試して送る }
      case サーバー.送る is 受付済みだった { scenario もう1度試すと受付済みだった { manual "二重送信の確認を人が行うため" } }
      case サーバー.送る is 通信できない { scenario もう1度試しても送れない }
    }
  }

  usecase 閉じる by 利用者 {
    from アプリ.完了.閉じる
    scenario 完了の画面を閉じる
  }
}
```

サーバー側の `entry` だけをユースケースのトリガーにした `usecase` と、`many` の条件の例。

```furumospec
actor 利用者

shape 端末の中 { }

system アプリ as 端末の中 {
  on 送る by 利用者 {
    send サーバー.送る()
    show "送信したと表示される"
  }
}

system サーバー as 端末の中 {
  entry 送る command by アプリ {
    result 送れた
  }

  entity 注文 {
    many 明細 {
      state 状態: 仮 { describe "仮の明細"; external "明細が加わる" }
                | 確定 { describe "確定した明細" }
    }
  }

  entry 確定する command by 利用者 {
    given 注文: 注文 "確定する注文"
    when any 注文.明細.状態 is 仮 {
      move all 注文.明細.状態: 仮 to 確定
      result 確定した
    }
    when none 注文.明細.状態 is 仮 { result 確定した }
  }
}

usecase 送る by 利用者 {
  from アプリ.送る
  scenario 利用者が送る
}

usecase サーバーで受ける {
  from サーバー.送る {
    scenario サーバーで受ける
  }
}

usecase 確定する by 利用者 {
  from サーバー.確定する {
    case any 注文.明細.状態 is 仮 { scenario 仮の明細がある場合に確定する }
    case none 注文.明細.状態 is 仮 { untested "仮の明細が無い場合はテストしない" }
  }
}
```
