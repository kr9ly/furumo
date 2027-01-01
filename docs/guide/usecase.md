# usecase: シナリオとテスト仕様書

このページは、`usecase` でシナリオをくくる書き方と、`usecase` がテスト仕様書にどう対応するかの規則を、1つずつ並べる。別の画面から戻る経路と、キャンセルする経路の書き方は `furumo guide paths` にある。

## `usecase` と `from`

### 利用者の目的の単位で `usecase` を書く

エージェントは、利用者の目的1つにつき `usecase` を1つ書く。`scenario` 1つが、テスト仕様書のテストケース（経路が複数なら枝番）になり、テスト1つにあたる。途中の遷移、終わりの `state`、見えることは書かない。furumoが手順と期待結果を導く。

```furumospec excerpt
usecase 問い合わせを送信する by 利用者 {
```

### `usecase` に `actor` を付けて、`show` を見る人を決める

`usecase 名前 by actor` と書くと、その `actor` が、テスト仕様書で `show` を見る人になる。

### ユースケースのトリガーを `from` に書く

エージェントは、`usecase` のトリガーを `from` に書く。書けるのは `actor` の `on`、`system` が起こす `on`（時計、外部からの通知）、`entry`。`do` は書けない。`system` が起こす `on` の手順の行は、テストする人の操作ではないので、頭に「（テスト環境で発生させる）」が付く。`on` のあとに続く `do`（遷移した先の画面と、初めに選ばれているタブの `do` を含む）まで、経路は続く。

```furumospec excerpt
from アプリ.問い合わせの送信.送信ボタンを押す {
```

### ユースケースのトリガーが複数あればブロックにする

ユースケースのトリガーを複数書くときは、`from トリガー { … }` と全部をブロックにする。トリガーが1つなら、`from` のあとに `case` と `scenario` を並べてよい。2つの書き方は混ぜない。

```furumospec excerpt
from アプリ.完了.閉じるボタンを押す
scenario 完了の画面を閉じる
```

### 入口が違えば `from` を分ける

同じ目的へ違う入口から到達できるときも、エージェントは入口ごとに別の `from` を書く。

### アプリの操作と、それを受ける `entry` の両方に `usecase` を書く

エージェントは、アプリの操作の `usecase` と、それを受けるサーバーの `entry` を `from` にした `usecase` を、両方書く。サーバーの中の分岐（注文の状況、決済の結果）は、サーバーの `usecase` で検証する。

```furumospec excerpt
from サーバー.問い合わせを受け付ける {
```

## `case` で経路を分ける

### 条件の値ごとに `case` を書く

`case 条件 is 値 { … }` は「この条件がこの値の場合」。条件は、経路の中の `when` の `state` か、結果を受け取る `call` の名前（`decision` の結果は `system名.decision名`）。`case` を入れ子にする形と、兄弟に並べる形は、同じ意味。`{ }` を読み終えたら、次の文へ進む。

```furumospec excerpt
case サーバー.問い合わせを送信する is 送信完了 | 受付済み { scenario 利用者が送る { e2e } }
```

### `and` でつないだ `when` は、`state` ごとに `case` に書く

`when 宿泊.支払い is 支払い済み and 宿泊.部屋 is 用意済み` は、`case 宿泊.支払い is 支払い済み` にも、その中の `case 宿泊.部屋 is 用意済み` にも入る。`or` でつないだ `when` は、`case` で分けられない。`case` に書く `state` は、1つの `state` を見る `when` を入れ子にして書く。

```furumospec
shape 中 { }
system フロント as 中 { }
system サーバー as 中 {
  entity 宿泊 {
    external "このfurumospecの操作では作らない"
    state 支払い: 未払い { describe "まだ払っていない" } | 支払い済み { describe "払った" }
    state 部屋: 清掃中 { describe "部屋を清掃している" } | 用意済み { describe "部屋の用意ができた" }
  }
  entry チェックインする command by フロント {
    given 宿泊: 宿泊 "チェックインする宿泊"
    when 宿泊.支払い is 未払い { fail 未払い }
    when 宿泊.支払い is 支払い済み and 宿泊.部屋 is 清掃中 { fail 部屋が清掃中 }
    when 宿泊.支払い is 支払い済み and 宿泊.部屋 is 用意済み { result チェックイン完了 }
  }
}
usecase チェックインする {
  from サーバー.チェックインする {
    case 宿泊.支払い is 支払い済み {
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
case 送信状態 is 送信中 { scenario 送信中に送信ボタンを押しても何も起きない }
case 送信状態 is 送信失敗 { untested "失敗の表示では、送信ボタンは押せない。再送信ボタンのテストで確かめる" }
```

### 分岐を通らない経路は、`case` の並びを素通りする

`case` の並びが聞く分岐を通らない経路は、並びを素通りして、次の文へ進む。違う `state` を聞く `case` を、1つの並びに書ける。`case 注文の状況 is 支払い待ち | 発送前 { … }` のあとに `case 取消状態 is 取消確認中 | 取消中 { … }` を並べると、取消確認中 の経路は、注文の状況 の分岐を通らずに、2つ目の `case` に入る。

並びのあとに書いた `scenario` には、並びの分岐を通らない経路が入る。値の中の `state` は、外側の `state` がその値の経路にしか無い。`case 取消状態 is 取消中 { … }` と `case 取消状態 is 取消なし | 取消確認中 { }` のあとに `scenario 注文の画面から戻る` を書くと、取消状態 を中に持つ値の外にいる経路（読み込み前 など）は、`scenario 注文の画面から戻る` に入る。

素通りは、経路が分岐を通る順で決まる。経路が、あとの並びの分岐を先に通り、その値の `case` が無ければ、`case` に無い分岐先に入ったものとして読む。同じ `state` の `case` を、ほかの `state` の `case` をはさんで2か所に書くと、あとの `case` には入らない。並びのあとの `scenario` に入る経路の数は、`furumo coverage` で見る。

### 値ごとに `case` を分けると、経路が分かれる

`when 送信状態 is 送信中 | 送信失敗` に対して `case 送信状態 is 送信中` と `case 送信状態 is 送信失敗` を別に書くと、furumoは値ごとに別の経路として扱う。

```furumospec excerpt
case 送信状態 is 送信中 { scenario 送信中に送信ボタンを押しても何も起きない }
```

### 書かなかった条件は、経路を絞らない

書かなかった条件は、経路を絞らない。furumoは、ユースケースのトリガーを起こせる状態へ至る操作を、テスト仕様書の手順として起動から導く。

`case` の中に `scenario` を書いても、同じである。そこから先の、同じ操作の中で分かれる経路（呼び出しの結果ごと）は、全部そのシナリオのテストケースになる。別のシナリオにするなら、呼び出しの結果まで `case` を書く。`setup` で指すシナリオは、全部のテストケースが同じ値を作るように、呼び出しの結果まで `case` を書く。

### 関連端とレコードの有無の条件も、`when` と同じ形で書く

`case 会員.統合先 is null`、`case 所 is not null`、`case any 会員.グループ is 先` のように書く（`furumo guide relations`、`records`）。

### 戻った画面が読み込み直す結果を、`case` で決める

操作のあとに戻った画面が読み込み直すとき、furumoは、読み込みの結果を、テストケースのデータに合うものに選んで、事前条件に書く。データで1つに決まらないとき（外部システムの結果、データを変えない操作）は、手順で読んだときと同じ結果を選ぶ。手順で読んでいない呼び出しは、失敗の少ない結果のうち、`operation` に最初に書いたものを選ぶ。選んだ結果で手順が終わらない（ログインの期限切れで、同じ画面へまた移る）ときや、別の結果を確かめたいときは、ユースケースの `case` に、戻った画面の値か、呼び出しの結果を書く。選んだ結果でトリガーを受けた画面へまた移るテストケースは、`furumo check` が警告する。

読み込み直しの前にレコードを消した経路は、集合が残るか空になるかで準備する件数が違うので、furumoがテストケースを枝番に分け、空になる側の事前条件を「n件だけある」と書く。片方の結果だけを確かめるシナリオは、読み込み直しの結果を `case` に書くと、枝番に分かれず、その結果の行だけになる。

### `many` と `given` の条件を書く

`many` の条件は `case any 名前 is 値 { }` のように `none`、`any`、`all` を付ける。`given` どうしを比べる条件は、2つの名前を並べる。

```furumospec excerpt
case any 注文.明細.確定 is 未確定 { scenario 未確定の明細がある場合に確定する }
```

## `scenario` に名前を付ける

### 合流した経路に `scenario` で名前を付ける

`scenario 名前` は「ここまでの場合に、この名前を付ける」。1つの `scenario` に、合流した複数の経路が入ってよい。名前は、`from` のブロックが複数あっても `usecase` の中で一意にする。同じ名前を2つ書くと、furumoがエラーにする。

```furumospec excerpt
case サーバー.問い合わせを送信する is 送信完了 { scenario もう1度試して送る }
```

### テストしないと人が決めた場合は `untested` に書く

`untested "理由"` は、人がシナリオテストにしないと決めた場合に書く。エージェントは、テストしないことを自分で決めず、人に確認する。理由は必ず書く。

```furumospec excerpt
case 送信状態 is 送信失敗 { untested "失敗の表示では、送信ボタンは押せない。再送信ボタンのテストで確かめる" }
```

同じ `entry` か `operation` に別の操作から着くとき、ほかの操作で確かめた結果は、その結果の `case` に `untested` と理由を書く。呼び出しの結果で `case` を分けると、furumoは、その呼び出しのほかの結果も分岐として数える。受け取る結果を全部、`scenario` か `untested` にする。

```furumospec excerpt
case サーバー.問い合わせを送信する is 通信エラー { untested "通信できないときの動きは、送信ボタンで送るときと同じ。送信ボタンのテストで確かめる" }
```

### 人が手で実施すると決めたテストは `manual` に書く

`scenario 名前 { manual "理由" }` は、人が手で実施すると決めたテスト。エージェントは、人に確認してから書く。furumoは、このテストのマーカーを求めない。

```furumospec excerpt
case サーバー.問い合わせを送信する is 受付済み { scenario もう1度試すと受付済みだった { manual "二重送信の確認を人が行うため" } }
```

### E2Eテストに載せる `e2e` の指定を `scenario` に書く

`scenario 名前 { e2e }` は、E2Eテスト仕様書に載せるシナリオの `e2e` の指定。選び方と、実行する経路の絞り方は `furumo guide e2e` にある。

```furumospec excerpt
case サーバー.問い合わせを送信する is 送信完了 | 受付済み { scenario 利用者が送る { e2e } }
```

### `scenario` の警告に理由を添える

`scenario` の `{ }` に `@note "…"` を書くと、`furumo check` が、同じテストケースについて報告する警告に、その文を添える。

```furumospec excerpt
case サーバー.問い合わせを送信する is 通信エラー { scenario 通信できずに送れない { @note "通信環境を再現できないため、手元では確かめにくい" } }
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

shape ネットワーク越し { fail 通信エラー not applied }
shape 端末の中 { }

system サーバー as ネットワーク越し {
  operation 問い合わせを送信する command {
    result 送信完了
    result 受付済み
  }
}

system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 問い合わせの送信 }

  screen 問い合わせの送信 {
    describe "送信の画面"
    state 送信状態: 入力中 { describe "利用者が送る前"; show "送信ボタンが表示される" }
                  | 送信中 { describe "アプリが送っている"; show "送信中と表示される" }
                  | 送信失敗 { describe "アプリが送れなかった"; show "送れなかったことと、再送信ボタンが表示される" }

    process 問い合わせを送信する() {
      move 送信状態: 入力中 | 送信失敗 to 送信中
      call サーバー.問い合わせを送信する() {
        when result 送信完了 { }
        when result 受付済み { }
        when fail 通信エラー { move 送信状態: 送信中 to 送信失敗 }
      }
      go replace 完了
    }

    on 送信ボタンを押す by 利用者 {
      when 送信状態 is 入力中 { call 問い合わせを送信する() }
      when 送信状態 is 送信中 | 送信失敗 { ignore }
    }

    on 再送信ボタンを押す by 利用者 {
      when 送信状態 is 送信失敗 { call 問い合わせを送信する() }
      when 送信状態 is 入力中 | 送信中 { never "ボタンは、送れなかったときだけ表示される" }
    }
  }

  screen 完了 {
    describe "完了の画面"
    show "送れたと表示される"
    on 閉じるボタンを押す by 利用者 { go exit }
  }
}

group 送信 {
  describe "送信の機能"

  usecase 問い合わせを送信する by 利用者 {
    from アプリ.問い合わせの送信.送信ボタンを押す {
      case 送信状態 is 入力中 {
        case サーバー.問い合わせを送信する is 送信完了 | 受付済み { scenario 利用者が送る { e2e } }
        case サーバー.問い合わせを送信する is 通信エラー { scenario 通信できずに送れない { @note "通信環境を再現できないため、手元では確かめにくい" } }
      }
      case 送信状態 is 送信中 { scenario 送信中に送信ボタンを押しても何も起きない }
      case 送信状態 is 送信失敗 { untested "失敗の表示では、送信ボタンは押せない。再送信ボタンのテストで確かめる" }
    }

    from アプリ.問い合わせの送信.再送信ボタンを押す {
      case サーバー.問い合わせを送信する is 送信完了 { scenario もう1度試して送る }
      case サーバー.問い合わせを送信する is 受付済み { scenario もう1度試すと受付済みだった { manual "二重送信の確認を人が行うため" } }
      case サーバー.問い合わせを送信する is 通信エラー { untested "通信できないときの動きは、送信ボタンで送るときと同じ。送信ボタンのテストで確かめる" }
    }
  }

  usecase 完了の画面を閉じる by 利用者 {
    from アプリ.完了.閉じるボタンを押す
    scenario 完了の画面を閉じる
  }
}
```

サーバー側の `entry` だけをユースケースのトリガーにした `usecase` と、`many` の条件の例。

```furumospec
actor 利用者

shape 端末の中 { }

system アプリ as 端末の中 {
  on 送信ボタンを押す by 利用者 {
    send サーバー.問い合わせを受け付ける()
    show "送信したと表示される"
  }

}

system サーバー as 端末の中 {
  entry 問い合わせを受け付ける command by アプリ {
    result 受付完了
  }

  entity 注文 {
    many 明細 {
      state 確定: 未確定 { describe "未確定の明細"; external "明細が加わる" }
                | 確定済み { describe "確定した明細" }
    }
  }

  entry 注文を確定する command by 利用者 {
    given 注文: 注文 "確定する注文"
    when any 注文.明細.確定 is 未確定 {
      move all 注文.明細.確定: 未確定 to 確定済み
      result 確定完了
    }
    when none 注文.明細.確定 is 未確定 { result 確定完了 }
  }
}

usecase 問い合わせを送信する by 利用者 {
  from アプリ.送信ボタンを押す
  scenario 利用者が送る
}

usecase サーバーで受ける {
  from サーバー.問い合わせを受け付ける {
    scenario サーバーで受ける
  }
}

usecase 注文を確定する by 利用者 {
  from サーバー.注文を確定する {
    case any 注文.明細.確定 is 未確定 { scenario 未確定の明細がある場合に確定する }
    case none 注文.明細.確定 is 未確定 { untested "未確定の明細が無い場合はテストしない" }
  }
}
```
