# value-records: どのレコードの値かを書く

このページは、値の条件と `after` で、項目がどのレコードの値かを書く規則を並べる。`values` のブロックの書き方は `furumo guide values`、関連端（`references`）の宣言と `move`、`add`、`remove` は `furumo guide relations` にある。

## いつ使うか

値を持つレコードが、操作の中に2件以上ありうるときに使う。当てはまるのは、次の2つ。

- 同じ種類の `entity` の `given` が2つある操作で、値がどちらのレコードの値かを書くとき
- 関連端の先のレコードの値を、条件に書くとき

名前を付けずに書くと、`check` がエラーにする。

```
merge.furumospec:50: after "会員サーバー.統合する" is "統合完了" is reached on a path where "会員" has two givens ("統合元", "統合先"), so the values cannot tell which one "ポイント" belongs to. write the given name before the item, as "統合元.ポイント"
```

## 書き方

### `given` の名前を、項目の前に書く

`統合元.ポイント` は、`given 統合元` のレコードのポイント。条件の行にも、`after` の両側にも書ける。`after` の右側は、呼び出しの前の値。

```furumospec excerpt
会員サーバー.合算の可否を判定する is 上限内 when 統合元.ポイント + 統合先.ポイント <= 100000
統合先.ポイント to 統合先.ポイント + 統合元.ポイント
統合元.ポイント to 0
```

### 関連端の先の値は、`given` の名前から `.` でたどる

`先.部屋.定員` は、`given 先` のレコードが指す部屋の定員。

```furumospec excerpt
グループサーバー.定員を判定する is 定員内 when count 先.会員 <= 先.部屋.定員
```

### 多重度 `*` の先は、`any`、`all`、`count`、`sum` で読む

多重度 `*` の関連端と、その逆方向の先は、レコードの集合。一覧（`many`）と同じに読む。`count 先.会員` は件数、`sum 先.会員.ポイント` は全部の件の合計、`any` と `all` はどれかと全部。

### 呼び出しは、呼び出しの時点の値で読む

`add`、`remove`、`move` で関連端を変えたあとに呼んだ `decision` は、変えたあとの関連端で読む。例では、会員を追加した後の人数で、定員を判定する。

別の `given` を通して関連端を変え、furumoが同じレコードかを決められないときは、変える前に、2つの `given` の条件を `is` か `is not` で書く。

### 集合は、変える前と後の両方で読める

1つの経路で、同じ集合を変える前の分岐と、変えた後の分岐の両方が読んでよい。テスト条件の文は、前の分岐が読む集合を「追加前の」「削除前の」、後の分岐が読む集合を「追加後の」「削除後の」と書く。表の件数は、テストで準備する件数。

```
| 3 | 3-a | 「追加する会員」の追加前に、ポイントが500の「追加先のグループ」の会員がある。「追加する会員」の追加前の「追加先のグループ」の会員が3件 | 100 | (500) (500) (500) |
```

| 読み方 | 前と後の両方で読める条件 |
|---|---|
| `count` | いつでも。件数を足し引きや定数倍に使うときは、1つの計算に1つの集合まで |
| `any`、`all` | 同じ集合の変化が `add` だけか、`remove` だけ |
| `sum 端.項目` | 比べるだけか、定数の足し引き。集合の変化は2件まで |

読めない形は `check` がエラーにする。条件を書き直すか、全部の変化の後だけで読む。次は、`add` と `remove` の両方がある経路で、追加の前に `any` を読んだときのエラー。

```
g.furumospec:44: "グループサーバー.追加前" reads the records of a reference with any or all before an add on the same path. the records before an add cannot be read, only their count. read them after the change, or use count
```

### 別のレコードの値が必ず違う項目には、`unique` を付ける

`unique` を付けた項目は、同じ経路に出るどの2件も別の値になる。付けないと、番号を入れ替える操作で2件が同じ値になり、テストで入れ替わりを確かめられない。重複したときのエラーは生まないので、操作の側に `fail` で書く。

```furumospec excerpt
item 会員番号: int 1..99999999 of 会員サーバー.会員 { describe "会員番号"; example 1001; unique }
```

## テストデータにどう出るか

同じ種類の `given` が2つある操作では、列の見出しが「（`given` の説明）」の（項目の名前）になる。次は、下の「会員の統合」の例の行。

```
| 番号 | ID | テスト条件 | 「統合元の会員」のポイント | 「統合先の会員」のポイント |
| 5 | 5-a | 「統合元の会員」のポイントに「統合先の会員」のポイントを足した数が100001 | 500 | 99501 |
```

集合に追加、削除した後の条件は、文が境界の側の件数を言い、表の値は準備する件数になる。次は、下の「グループの定員」の例の行。定員が3のとき、追加前の2件を準備すると、追加後が定員と同じになる。

```
| 番号 | ID | テスト条件 | 定員 | 「追加先のグループ」の会員 |
| 2 | 2-a | 「追加する会員」の追加後の「追加先のグループ」の会員が定員と同じ | 3 | 2件 |
```

## 前の手順の値をつなぐ

`setup` が書いた値は、あとの手順の `given` が同じレコードだと分かるときだけつながる。同じレコードは、`setup` の結ぶ行（`given 統合元 is 付与.会員`。`furumo guide e2e`）で決まる。つなぐと、表の見出しが「手順1のあと: 「統合元の会員」のポイント」になる。つながない値は、表の下の文が理由を言う。主な理由は次の3つ。

- 手順で使うレコードが1件に決まらない
- 一覧の値
- 文字列を、書き換える前にも読む

## 例: 会員の統合

```furumospec
actor 管理者

shape ネットワーク越し { }

system 会員サーバー as ネットワーク越し {
  entity 会員 {
    state 状態: 確定 { describe "確定の会員" }
              | 統合済み { describe "統合済みの会員"; @note "統合した会員は、あとで使わない" }
  }
  decision 合算の可否を判定する() {
    describe "合算したポイントが上限を超えるかを確かめる"
    result 上限内
    fail 上限超え
  }
  entry 入会特典を付ける command by 管理者 {
    describe "会員に入会特典のポイントを付ける"
    given 会員: 会員 "特典を付ける会員"
    when 会員.状態 is 統合済み { fail 確定でない }
    when 会員.状態 is 確定 { result 付与完了 }
  }
  entry 統合する command by 管理者 {
    describe "同じ人の2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み { fail 確定でない }
      when 統合元.状態 is 確定 {
        when 統合先.状態 is 統合済み { fail 確定でない }
        when 統合先.状態 is 確定 {
          call 合算の可否を判定する() {
            when result 上限内 { move 統合元.状態: 確定 to 統合済み; result 統合完了 }
            when fail 上限超え { fail 上限超え }
          }
        }
      }
    }
  }
}

values ポイント {
  describe "会員の番号とポイント"
  item 会員番号: int 1..99999999 of 会員サーバー.会員 { describe "会員番号"; example 1001; unique }
  item ポイント: int 0..100000 of 会員サーバー.会員 { describe "会員のポイント"; example 500 }

  会員サーバー.合算の可否を判定する is 上限内 when 統合元.ポイント + 統合先.ポイント <= 100000
  会員サーバー.合算の可否を判定する is 上限超え when 統合元.ポイント + 統合先.ポイント > 100000

  after 会員サーバー.入会特典を付ける is 付与完了 { 会員.ポイント to 100 }
  after 会員サーバー.統合する is 統合完了 {
    統合先.ポイント to 統合先.ポイント + 統合元.ポイント
    統合元.ポイント to 0
  }
}

usecase 入会特典を付ける by 管理者 {
  from 会員サーバー.入会特典を付ける {
    case 会員.状態 is 統合済み { scenario 統合済みの会員には付けない }
    case 会員.状態 is 確定 { scenario 特典を付ける }
  }
}

usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 {
      case 統合元.状態 is 統合済み { scenario 統合元が確定でないと統合できない }
      case 統合元.状態 is 確定 {
        case 統合先.状態 is 統合済み { scenario 統合先が確定でないと統合できない }
        case 統合先.状態 is 確定 {
          case 会員サーバー.合算の可否を判定する is 上限内 { scenario 会員を統合する {
            setup 特典を付ける as 付与
            given 統合元 is 付与.会員
            new 統合先
          } }
          case 会員サーバー.合算の可否を判定する is 上限超え { scenario ポイントが上限を超えると統合できない }
        }
      }
    }
  }
}
```

## 例: グループの定員

```furumospec
actor 管理者

shape ネットワーク越し { }

system グループサーバー as ネットワーク越し {
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" }
    references グループ: グループ * "会員を追加したグループ"
  }
  entity 部屋 { @note "定員のデータソース" }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" }
    references 部屋: 部屋 1 "グループが使う部屋"
    references 会員: 会員 * inverse グループ "グループに追加した会員"
  }
  decision 定員を判定する() {
    describe "追加後の人数が定員以内かを確かめる"
    result 定員内
    fail 定員超過
  }
  entry グループに追加する command by 管理者 {
    describe "会員をグループに追加する"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    when any 会員.グループ is 先 { fail 追加済み }
    when none 会員.グループ is 先 {
      add 先 to 会員.グループ
      call 定員を判定する() {
        when result 定員内 { result 追加した }
        when fail 定員超過 { fail 定員超過 }
      }
    }
  }
}

values 定員 {
  describe "グループの定員"
  item 定員: int 1..5 of グループサーバー.部屋 { describe "部屋の定員"; example 3 }

  グループサーバー.定員を判定する is 定員内 when count 先.会員 <= 先.部屋.定員
  グループサーバー.定員を判定する is 定員超過 when count 先.会員 > 先.部屋.定員
}

usecase グループに追加する by 管理者 {
  from グループサーバー.グループに追加する {
    case any 会員.グループ is 先 { scenario 追加済みのグループには追加できない }
    case none 会員.グループ is 先 {
      case グループサーバー.定員を判定する is 定員内 { scenario 会員をグループに追加する }
      case グループサーバー.定員を判定する is 定員超過 { scenario 定員のグループには追加できない }
    }
  }
}
```
