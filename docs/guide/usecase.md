# usecase: シナリオと、テスト仕様書

`usecase` は、利用者の目的の単位。起点のトリガーから始まる経路を、`case` で分けて、`scenario` に名前を付ける。`scenario` 1つが、テスト仕様書のテストケース（経路が複数なら枝番）になり、テスト1つにあたる。途中の遷移、終わりの `state`、見えることは書かない。furumoが導く。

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

usecase 送る by 利用者 {
  from アプリ.送信.送る {
    case 表示 is 入力中 {
      case サーバー.送る is 送れた | 受付済みだった { scenario 利用者が送る }
      case サーバー.送る is 通信できない { scenario 通信できずに送れない }
    }
    case 表示 is 送信中 { scenario 送信中に送るボタンを押しても何も起きない }
    case 表示 is 失敗 { untested "失敗の表示では、送るボタンは押せない。もう1度試すボタンのテストで確かめる" }
  }

  from アプリ.送信.もう1度試す {
    case サーバー.送る is 送れた { scenario もう1度試して送る }
    case サーバー.送る is 受付済みだった { scenario もう1度試すと受付済みだった }
    case サーバー.送る is 通信できない { scenario もう1度試しても送れない }
  }
}

usecase 閉じる by 利用者 {
  from アプリ.完了.閉じる
  scenario 完了の画面を閉じる
}
```

## `from`

- `from` に書けるのは、`actor` の `on` と、`entry`。`system.screen.トリガー`、`system` の直下の `on` は `system.トリガー`（`from アプリ.起動する`）、`entry` は `system.entry`。`do` は書けない。`do` は、それを始めさせる `on` を書けば、`on` のあとの `do` まで経路が続く。続く `do` には、遷移した先の画面と、初めに選ばれているタブの `do` も入る。`from アプリ.起動する` に `case サーバー.おすすめを読む is 読めた { … }` と書ける。書かなければ、furumoが、失敗の少ない結果を1つ期待結果に載せる。成功の `result` が1つだけの呼び出しは、用意しなくても返るので、事前条件に載らない
- 起点を複数書くときは、`from トリガー { … }` とブロックにする。1つなら、`from` のあとに `case` と `scenario` を並べてよい。2つの書き方は混ぜない
- 入口が違えば、別の `from` にする
- `usecase 名前 by actor` と書くと、その `actor` が、仕様書で `show` を見る人になる
- アプリの操作の `usecase` と、それを受けるサーバーの `entry` を `from` にした `usecase` を、両方書く。サーバーの中の分岐（注文の状況、決済の結果）は、サーバーの `usecase` で確かめる。通しのテスト仕様書は、アプリの `usecase` の下に、サーバーの中の経路を並べない

## `case`

- `case 条件 is 値 { … }` は「この条件がこの値の場合」。条件は、経路の中の `when` の `state` か、結果を受け取る `call` の名前（`サーバー.送る`、`process` なら `送信する`）
- 同じ条件の `case` を並べたものが、1つの分岐。`case` に書いた値の分岐先だけが、その `scenario` に入る。聞いた分岐で、`case` に無い分岐先に入った経路は、どこにも入らない（`coverage` が報告する）。先へ進むだけでも `case 条件 is 値 { }` と書く
- `when 表示 is 送信中 | 失敗` に対して `case 表示 is 送信中` と `case 表示 is 失敗` を別に書くと、値ごとに経路が分かれる
- 書かなかった条件は、経路を絞らない。起点のトリガーが1つの値でしか起きない（ほかは `never`）なら、その値の `case` は書かなくてよい。furumoは、起点のトリガーを起こせる状態へ至る操作を、テスト仕様書の手順として起動から導く
- `case` の入れ子と、兄弟に並べる形は、同じ意味。`{ }` を読み終えたら次の文へ進む
- `many` は `case any 注文.明細.状態 is 仮 { }`、`given` どうしは `case 前の鍵 is 送られた鍵 { }`

## `scenario` と `untested`

- `scenario 名前` は「ここまでの場合に、この名前を付ける」。1つの `scenario` に、合流した複数の経路が入ってよい
- `scenario` の名前は、`usecase` の中で一意にする。`from` のブロックが複数あっても同じ。2つの場合を1つのテストで確かめるなら、`case 表示 is 送信中 | 失敗 { scenario … }` と、`case` の値を `|` で並べる。同じ名前を2つ書くと、furumoがエラーにする
- `untested "理由"` は、人がシナリオテストにしないと決めた場合に書く。エージェントは、テストしないことを自分で決めずに、人に確かめる。理由は必ず書く。furumoは仕様書に載せず、`coverage` は数だけ報告する
- `scenario 名前 { manual "理由" }` は、人が手で実施すると決めたテスト。エージェントは、人に確かめてから書く。furumoは、テストのマーカーを求めない
- `scenario 名前 { e2e }` は、通しのテスト（アプリとサーバーを通して動かす）で通すシナリオ。選び方と、通す経路の絞り方は `furumo guide e2e`
- `case` も `scenario` も、適用できる経路が1本も無ければ、furumoがエラーにする

## 離れて戻る経路と、`cancel` の文の経路

- `leave to` を書いた値は、その値のまま離れて戻る経路を、`scenario` か `untested` にする。戻る操作（`go back` か `go back 画面` を書いたトリガー）を `from` にし、戻る先の画面が離れたときにどの値だったかを `case` に書く。`from アプリ.カート.戻る { case 商品一覧.表示 is 読み込み中 { scenario 読み込み中にカートを開いて戻ると読み込み直す } }`。入れ子の画面（タブ）の `state` は、その画面の名前で書く
- furumoは、その値のときに `go push` で離れる操作を、起点の操作の前の手順に入れる（「応答が届く前に、カートを開く」）。戻ったあとの期待結果には、戻った先の値の `show` と、そこから始まる `do`（読み込み直す）の結果が載る
- その画面を離れる操作が2つ以上あれば、`by` で1つを決める。`case 商品一覧.表示 is 読み込み中 by アプリ.商品一覧.カートを開く`。無ければ、furumoがエラーで聞く
- `cancel` の文で止められる呼び出しは、止められた経路を、`scenario` か `untested` にする。呼び出しを持つトリガーを `from` にし、`case サーバー.続きを読む is cancel { scenario … }` と書く。止める操作が2つ以上あれば、`by トリガー` で1つを決める
- furumoは、止める操作を、起点の操作のあとの行に入れる（「応答が届く前に、検索するボタンを押す」）。期待結果には、止める操作の結果と、`when cancel` の中の `move` の先の値の `show` が載る
- どちらも、書いていなければ、`coverage` が `paths that no scenario covers` に並べる

## `setup` と `meanwhile`

- `scenario 名前 { setup ほかのシナリオ }` は、手順の最初にそのシナリオを行う。`meanwhile ほかのシナリオ by other actor` は、起点の操作の直前に、同じ `actor` の別の人が行う。`setup` は2つ以上並べられ、書いた順に行う
- 指すシナリオは、名前だけで書く。同じ名前の `scenario` が別の `usecase` にもあるときは、`setup 会議室を予約する.社員が会議室を予約する` と、`usecase` の名前を付けて書く。名前だけで書くと、furumoが候補を並べてエラーにする。書いた場所の `usecase` のものが優先される、ということは無い
- 指したシナリオは、このシナリオが求める `entity` の `state` を作る必要がある。画面の `state` は対象にならない（手順が起動から導く）。作らなければ、furumoがエラーにする。データで用意できる事前条件には、使わない。「画面を開いたあとに、ほかの人が予約した」のように、操作でしか作れないものに使う。通しのテストで、サーバーの記録を先に行う操作で作るときは、`e2e` の中に書く（`furumo guide e2e`）

## `group`

- `usecase` が多いと、テスト仕様書とシーケンス図が1つの大きいファイルになり、人が読まなくなる。`group 名前 { describe "…" usecase … }` で `usecase` を囲むと、仕様書が `group` ごとのファイルに分かれる
- 分ける単位は、機能のまとまり（カート、注文と支払い、返品）。人が1回のレビューで読む範囲にする。迷ったら、分け方を人に確かめる。ファイルの分け方とは別に決めてよい
- 1つでも書いたら、全部の `usecase` をどれかの `group` に入れる。入れていなければ、furumoがエラーにする。同じ名前の `group` を別のファイルに書くと、1つにまとまる。仕様書の目次の `group` の並びは、ファイルの名前の順に読んで、最初に現れた順

## 確かめること

エージェントは、`furumo coverage` で `neither` が0、`paths that no scenario covers` と `operations that no scenario performs` が出ないことを確かめる。そのあと `furumo views scenario-tests` の手順を読み、そのとおりに実施できるかを確かめる。テスト仕様書が作りたいものと合っているかは、人に確かめる。
