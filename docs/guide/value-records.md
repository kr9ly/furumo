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

`add`、`remove`、`move` で関連端を変えたあとに呼んだ `decision` は、変えたあとの関連端で読む。例では、会員を入れたあとの人数で、定員を判定する。

別の `given` を通して関連端を変え、furumoが同じレコードかを決められないときは、変える前に、2つの `given` の条件を `is` か `is not` で書く。

読めないのは、1つの経路で、同じ関連端の集合を、変える前と後の両方で読む形だけ。`check` がエラーにする。

```
group.furumospec:41: "グループサーバー.定員を判定する" reads the records of a reference on a path that changes it before the call. this is not supported in this form. when the change is made through another given, write a condition with "is" or "is not" between the two givens before the change. every change must come before every read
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

集合を足し外ししたあとの条件は、文が境界の側の件数を言い、表の値は準備する件数になる。次は、下の「グループの定員」の例の行。定員が3のとき、入れる前の2件を準備すると、入れたあとが定員と同じになる。

```
| 番号 | ID | テスト条件 | 定員 | 「入れる先のグループ」の会員 |
| 2 | 2-a | 「グループに入れる会員」を入れたあとの「入れる先のグループ」の会員が定員と同じ | 3 | 2件 |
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
    state 状態: 確定 { describe "使える会員" }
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
    references グループ: グループ * "会員が入っているグループ"
  }
  entity 部屋 { @note "定員のデータソース" }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" }
    references 部屋: 部屋 1 "グループが使う部屋"
    references 会員: 会員 * inverse グループ "グループに入っている会員"
  }
  decision 定員を判定する() {
    describe "入れたあとの人数が定員を超えないかを確かめる"
    result 定員内
    fail 定員超過
  }
  entry グループに入れる command by 管理者 {
    describe "会員をグループに入れる"
    given 会員: 会員 "グループに入れる会員"
    given 先: グループ "入れる先のグループ"
    when any 会員.グループ is 先 { fail 入っている }
    when none 会員.グループ is 先 {
      add 先 to 会員.グループ
      call 定員を判定する() {
        when result 定員内 { result 入れた }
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

usecase グループに入れる by 管理者 {
  from グループサーバー.グループに入れる {
    case any 会員.グループ is 先 { scenario 入っているグループには入れられない }
    case none 会員.グループ is 先 {
      case グループサーバー.定員を判定する is 定員内 { scenario 会員をグループに入れる }
      case グループサーバー.定員を判定する is 定員超過 { scenario 定員のグループには入れられない }
    }
  }
}
```
