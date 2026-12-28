# when: 条件の分岐と、`state` の遷移

このページは、`state` の値で条件を分ける `when` と、値を移す `move` の書き方の規則を、1つずつ並べる。規則ごとに、その規則の行だけを抜き出した例を付ける。例の全体は、ページの最後にある。

## `when`

### `state` の値で、条件を分ける

`when 名前 is 値 { … }` と書く。同じ `state` の複数の値は `|` で並べる。`|` は `is` の右側にだけ書ける。

```furumospec excerpt
when 枠.状況 is 仮押さえ | 予約済み { fail 仮押さえ不可 }
```

### 複数の `state` にまたがる条件を、`and` と `or` でつなぐ

`and` と `or` でつなぐ。`and` のほうが強く結びつく。順序を変えるときは `( )` を書く。比べるときは `is`。値を決めるとき（`move` の `to 送信失敗 { 理由 = オフライン }`）は `=` を書く。

```furumospec excerpt
when 注文.状況 is 確定 and 注文.発送 is 発送済み { result 発送済み }
```

### 続けて並べた `when` で、全部の組み合わせを処理する

続けて並べた `when` が、1つの分岐になる。重ならないこと。どれにも一致しない組み合わせがあると、furumoがエラーにする。

```furumospec excerpt
when 枠.状況 is 仮押さえ | 予約済み { fail 仮押さえ不可 }
when 枠.状況 is 空き {
  move 枠.状況: 空き to 仮押さえ
  result 仮押さえ完了
}
```

### 前の `when` に出ていない `state` で、次の分岐が始まる

前の `when` までに現れた `state` を1つも使わない `when` が来ると、そこから次の分岐が始まる。

### `when` を読み終えたら、次の文へ進む

`when` のブロックを読み終えたら、分岐の次の文へ進む。`result` か `fail` の文に着けば、そこで終わる。先へ進むだけなら、空の `{ }` を書く。

```furumospec excerpt
when 枠.状況 is 空き { result 解放済み }
```

### 入れ子の `when` は「両方」の意味

値の `{ }` の中にさらに `when` を書くと、外側と内側の両方の条件を表す。

```furumospec excerpt
when 注文.状況 is 受付 {
  when none 注文.明細.確定 is 未確定 { fail 未確定の明細なし }
  when any 注文.明細.確定 is 未確定 {
```

### 書かなかった `state` は、どの値でもよい

`when` に書かなかった `state` は、どの値でもよいものとして扱う。値の中に書いた `state` は、外側の `state` がその値でなければ存在しないので、組み合わせに数えない。

### `or` の条件は、1つのテストケースになる

`or` でつないだ条件は、1つのブロックで受け、テストケースも1件になる。テストを分けるなら、`when` を分けて書く。

## `never`

### 起きない組み合わせを、理由と一緒に書く

`when 条件 { never "理由" }` は、その組み合わせが起きないことを表す。ボタンが表示されていない、など。同じブロックに書けるのは、アノテーションだけ。furumoが導くテスト仕様書の手順は、`never` でない値から始まる。

```furumospec excerpt
when 送信状態 is 送信中 | 送信失敗 { never "送信中か失敗のときは、送信ボタンが表示されない" }
```

### `state` を変えたあとに `never` に到達すると、エラーになる

`move` や呼び出しの結果を受け取ったあとに `never` に到達すると、furumoがエラーにする。`never` は、その手前で起きないと決まっていることだけに書く。

## `move`

### `state` の値を移す

`move 名前: 遷移元 to 遷移先` と書く。遷移元は省けない。遷移元は「この時点で、この値のどれかである」という主張で、furumoが前後の文と照合し、合わなければエラーにする。

```furumospec excerpt
move 枠.状況: 空き to 仮押さえ
```

### `entity` の `state` と、画面の `state` を書き分ける

`entity` の `state` は、`given` の名前を付けて `move 枠.状況: …` と書く。画面の `state` には `given` が無いので、`move 送信状態: …` と名前だけで書く。

```furumospec excerpt
move 枠.状況: 空き to 仮押さえ
```

### 遷移元に、遷移先と同じ値を並べる

遷移元は `|` で複数並べられる。遷移先と同じ値を並べてよい。その値のときは変わらない。

```furumospec excerpt
move 枠.状況: 仮押さえ | 予約済み to 空き
```

### 中に `state` を持つ値へ入るとき、中の値を指定する

遷移先が、中に `state` を持つ値なら、`{ }` で中の値を指定できる。中の中の値は、定義と同じ入れ子で `{ 商品の有無 = あり { 注文可否 = 注文不可 } }` と書く。2つの `move` に分けると、途中の値の `show` も期待結果に出る。書かなかった `state` は初期値になる。ただし、値が変わらない `move`（遷移元に遷移先と同じ値を並べ、その値だったとき）では、書かなかった中の `state` はそのまま残る。初期値に戻したいなら、`{ }` に初期値を書く。

```furumospec excerpt
move 送信状態: 送信中 to 送信失敗 { 理由 = オフライン }
```

### 遷移元の値の中の値で、移るかを絞る

遷移元の値のあとに `{ 中の名前 is 値 }` を書くと、中がその値のときだけ、その遷移元から移る。`move 読み込み状態: 読み込み前 | 読み込み済み { 取消状態 is 取消中 } to 読み込み中` は、読み込み前 か、読み込み済み で取り消している途中のときに移る。条件なので `is` で書き、値は `|` で並べられる。遷移先の `{ 中 = 値 }` は値を決めるので `=`。条件に合わない値のまま `move` に来うると、furumoがエラーにする。

### 呼び出しを待つ前に、待っている間の値へ移す

呼び出しを待つ間に、ほかのトリガーが同じ `state` を変えることがある。結果を受け取ったあとの `move` の遷移元が合わなくなるとエラーになるので、待つ前に「仮押さえ」「送信中」のような値へ移し、その値を `when` で受ける。

```furumospec excerpt
when 枠.状況 is 仮押さえ | 予約済み {
  move 枠.状況: 仮押さえ | 予約済み to 空き
  result 解放完了
}
```

## 例の全体

```furumospec
actor 管理者

shape 同じプロセスの中 { }

system 予約 as 同じプロセスの中 {
  entity 枠 {
    state 状況: 空き { describe "枠が空いている" }
              | 仮押さえ { describe "枠を仮に押さえている" }
              | 予約済み { describe "枠が予約されている" }
  }

  entry 枠を仮押さえする command by 管理者 {
    given 枠: 枠 "仮押さえする枠"

    when 枠.状況 is 仮押さえ | 予約済み { fail 仮押さえ不可 }
    when 枠.状況 is 空き {
      move 枠.状況: 空き to 仮押さえ
      result 仮押さえ完了
    }
  }

  entry 予約を確定する command by 管理者 {
    given 枠: 枠 "確定する枠"

    when 枠.状況 is 空き { fail 仮押さえされていない }
    when 枠.状況 is 予約済み { result 確定済み }
    when 枠.状況 is 仮押さえ {
      move 枠.状況: 仮押さえ to 予約済み
      result 確定完了
    }
  }

  entry 枠を解放する command by 管理者 {
    given 枠: 枠 "解放する枠"

    when 枠.状況 is 空き { result 解放済み }
    when 枠.状況 is 仮押さえ | 予約済み {
      move 枠.状況: 仮押さえ | 予約済み to 空き
      result 解放完了
    }
  }
}
```

入れ子の `when` と、複数の `state` にまたがる条件の例。furumoは、「取消済み」から出る遷移が無いという警告を報告する（取り消しは `external` で、このfurumospecの外で起きるため）。

```furumospec
actor 管理者

shape 同じプロセスの中 { }

system 倉庫 as 同じプロセスの中 {
  entity 注文 {
    state 状況: 受付 { describe "注文を受け付けた" }
              | 確定 {
                  describe "注文が確定した"
                  state 発送: 未発送 { describe "まだ発送していない" }
                            | 発送済み { describe "発送した" }
                }
              | 取消済み {
                  describe "注文が取り消されている"
                  external "顧客の窓口の仕組みが、いつでも取り消す。このfurumospecには書かない"
                }

    many 明細 {
      state 確定: 未確定 {
                  describe "未確定の明細"
                  external "利用者のアプリが、明細を足す。このfurumospecには書かない"
                }
                | 確定済み { describe "確定した明細" }
    }
  }

  entry 注文を確定する command by 管理者 {
    given 注文: 注文 "確定する注文"

    when 注文.状況 is 確定 | 取消済み { fail 確定不可 }
    when 注文.状況 is 受付 {
      when none 注文.明細.確定 is 未確定 { fail 未確定の明細なし }
      when any 注文.明細.確定 is 未確定 {
        move all 注文.明細.確定: 未確定 to 確定済み
        move 注文.状況: 受付 to 確定
        result 確定完了
      }
    }

    invariant 注文.状況 is 確定 implies none 注文.明細.確定 is 未確定
  }

  entry 注文を発送する command by 管理者 {
    given 注文: 注文 "発送する注文"

    when 注文.状況 is 受付 | 取消済み { fail 発送不可 }
    when 注文.状況 is 確定 and 注文.発送 is 発送済み { result 発送済み }
    when 注文.状況 is 確定 and 注文.発送 is 未発送 {
      move 注文.発送: 未発送 to 発送済み
      result 発送完了
    }
  }
}
```

`never` と、中に `state` を持つ値への `move` の例。furumoは、「送信失敗」と、中の「オフライン」から出る遷移が無いという警告を報告する（どちらも、利用者がその画面で止まる終端のため）。

```furumospec
actor 利用者

shape 端末の中 { }

system 支払い as 端末の中 {
  on 起動する by 利用者 { go replace 支払い画面 }

  screen 支払い画面 {
    state 送信状態: 入力中 { show "入力の画面が表示される" }
                  | 送信中 { show "送信中と表示される" }
                  | 送信失敗 {
                      state 理由: オフライン { show "オフラインと表示される" }
                    }

    on 送信ボタンを押す by 利用者 {
      when 送信状態 is 入力中 { move 送信状態: 入力中 to 送信中 }
      when 送信状態 is 送信中 | 送信失敗 { never "送信中か失敗のときは、送信ボタンが表示されない" }
    }

    on 切断する by 利用者 {
      when 送信状態 is 送信中 {
        move 送信状態: 送信中 to 送信失敗 { 理由 = オフライン }
      }
      when 送信状態 is 入力中 | 送信失敗 { never "送信中でなければ切断できない" }
    }

    on 閉じるボタンを押す by 利用者 { go exit }
  }
}
```
