# relations: レコードのあいだの関係（`references`）

このページは、レコードがほかのレコードを指す関係の書き方の規則を、1つずつ並べる。規則ごとに、その規則の行だけを抜き出した例を付ける。例の全体は、ページの最後にある。

## いつ使うか

### `given` の説明に、ほかのレコードとの関係を書きたくなったら `references` を書く

`given` の説明の文字列（「認証キーから決まる端末」「注文の届け先」）は、furumoが読まない。どのレコードの話かは検査されず、テスト仕様書にも出ない。エージェントは、関係を `references` で宣言し、`given` を関係で決める。furumoは、指す先が無い場合の分岐と、結ぶ前に読む経路を検査する。テスト仕様書には、「「会員証の会員」の統合先」のように、どのレコードの話かが出る。

```furumospec excerpt
    references 統合先: 会員 [0..1] "統合先の会員"
```

## 関連端を宣言する

### `entity` の中に `references` を書く

`references 名前: 種類 多重度 "説明"` は、この `entity` のレコードが、種類の `entity` のレコードを指す関連端。同じ種類も指せる。

```furumospec excerpt
    references 統合先: 会員 [0..1] "統合先の会員"
```

### 多重度を書く

多重度は `1`（読む時点で、必ず1件を指している）、`0..1`（0件か1件）、`*`（何件でも）のどれか。省けない。

```furumospec excerpt
    references グループ: グループ [*] "会員を追加したグループ"
```

### 逆方向に名前を付ける

`references 名前: 種類 多重度 inverse もとの名前 "説明"` は、もとの関連端を逆にたどる名前。値はもとの方向から決まる。逆方向の値は変えられない。

```furumospec excerpt
    references 統合元: 会員 [*] inverse 統合先 "この会員に統合した会員"
```

### 名前は「の」に続けて読める語にする

テスト仕様書は「「会員証の会員」の統合先」と、`given` の説明に「の」と関連端の名前を続けて書く。エージェントは、関連端の名前を、そう読める名詞にする。説明は、その業務の用語で書く。

## `given` を関係で決める

### たどった先のレコードに名前を付ける

`given 名前: given名.関連端` は、たどった先の1件に名前を付ける。どの1件かは関係が決める。テスト仕様書の主語は、書いた説明か、説明が無ければ「「会員証の会員」の統合先」になる。

```furumospec excerpt
    given 先: 会員.統合先
```

## 関係についての条件

### 指す先が無いか、どのレコードを指すかで分ける

`is null`、`is not null` は、指す先が無いか、あるか。`is 名前` は、その `given` と同じレコードを指すか。多重度 `1` の関連端には `is null` を書けない（読む時点で必ず指しているため）。

```furumospec excerpt
    when 会員.統合先 is null { result 統合していない }
```

### 指す先が無い場合も分岐として書く

指す先が無い経路は、`when … is null { }` の分岐として書く。書かなければ、どの `when` にも当たらない組み合わせとして、`check` がエラーにする。

どのレコードを指していても付け替える `move` は、遷移元に `others`（並べたもののほかの、どのレコードでも）を書く。指していないことは含まないので、`null` は並べて書く（`move セッション.会員: null | others to 会員`）。`state` の `move` には書けない。

### 多重度 `*` と逆方向は `any`、`none`、`all` で読む

先頭に `any`（1件以上）、`none`（1件も無い）、`all`（全部）を付ける。右側を書かない `any 消す.会員` と `none 消す.会員` は、集合が空でないか、空か。`any 会員.グループ is 先` は、その1件が集合に含まれるか。

```furumospec excerpt
    when any 会員.統合元.状態 is 統合済み { result いる }
```

## 関係を変える

### 条件に合うレコードの集合は `given 名前: 種類 [*] { 条件 }` で受け取る

どのレコードが入るかは、トリガーの始めで決まる。あとで条件に合わなくなっても入ったままで、`state` と項目は読む時点の値を読む。変えたあとに条件に合うレコードが残っているかは、この集合では読めない。同じ操作の `create` で作るレコードは、始めには無いので、集合に入らない。作ったあとに読んでも、件数は始めのままである。

### `move` で、変える前の値と後の値を書く

`state` を変える `move` と同じ形。変える前の値が合わない経路は、`move` の遷移元と同じ検査の対象になる。多重度 `1` の関連端の `null` は、最初に結ぶ `move` の遷移元にだけ書ける。

```furumospec excerpt
          move 統合元.統合先: null to 統合先
```

### 多重度 `*` は `add` と `remove` で1件ずつ変える

`add 1件 to 名前.関連端` と `remove 1件 from 名前.関連端`。変える前の値は書かない。`add` の前はその1件が含まれない、`remove` の前は含まれる。テスト仕様書は、`add` を「追加される」、`remove` を「削除される」と書く。そうでない経路は、`move` の遷移元と同じ検査の対象になる。

```furumospec excerpt
      when none 会員.グループ is 先 { add 先 to 会員.グループ; result 追加した }
```

### あとの呼び出しは、呼び出しの時点の値を読む

関連端を変えたあとに呼ぶ `entry` と判断は、変えたあとの値を読む。2つの `given` が同じレコードかを furumoが決められないとき（変えた先と、あとで読む先）は、エージェントが `is` か `is not` の条件を書いて分ける。

## 関連端の指す先を、ほかの関連端の中に限る

`references 代表者: 会員 [0..1] subsets 会員 "代表の会員"` は、代表者が所属する会員の1件であることを宣言する。

- `subsets` の相手は、同じ `entity` の、同じ種類を指す `[*]` の関連端
- 操作が終わった時点で相手に無いレコードを指す経路は、エラー。furumoは自動で外さないので、相手から外す操作で、こちらも外す

## 結ぶだけのレコード

### 作ったかを表す `state` を書く

2つのレコードを結ぶだけの `entity`（会員とグループを結ぶ所属）にも、作ったかを表す `state` を書く。作る操作は未作成を、読む操作は作成済みを条件にする。書かないと、まだ結んでいないレコードを読む経路を `check` が報告する。furumoのレコードは、初期値の `state` で最初から在るためである。

```furumospec excerpt
    when 所.状態 is 未作成 {
```

## `setup` と関係

### `setup` が結んだ関連端は、準備したものになる

`setup` で行ったシナリオが結んだ関連端は、あとのシナリオの事前条件として準備したものになり、事前条件の欄から消える。関係で決まる `given` は、`setup` の結び方（`furumo guide e2e`）の名前の規則に当たらず、関係から決まる。テスト仕様書には、`setup` のどのレコードかが「「会員証の会員」の統合先: 1の「統合先の会員」」と出る。

```furumospec excerpt
  case any 会員.統合元.状態 is 統合済み { scenario 統合元がいる { setup 会員を統合する; given 会員 is 統合先 } }
```

## 値の層とのつながり

### 値の項目も、関係を通して書ける

`values` のブロックでは、次のものを書ける。書き方は `furumo guide values` を見る。

- `given` の名前を付けた項目（`統合先.会員番号`）
- 関係をたどった項目（`キー.端末.端末番号`）
- 多重度 `*` の先のレコードの項目を、一覧と同じに `any`、`all`、`count`、`sum` で読む
- 値が一意な項目の `unique`

## 例の全体

会員の統合（多重度 `0..1`、`inverse`、関係で決める `given`、`null`、`setup`）。

```furumospec
actor 管理者
shape ネットワーク越し { fail 届かない not applied }
system 会員サーバー as ネットワーク越し {
  entity 会員 {
    state 状態: 確定 { describe "確定の会員" } | 統合済み { describe "統合済みの会員" }
    references 統合先: 会員 [0..1] "統合先の会員"
    references 統合元: 会員 [*] inverse 統合先 "この会員に統合した会員"
  }
  entry 統合する command by 管理者 {
    describe "2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み { fail 統合済み }
      when 統合元.状態 is 確定 {
        when 統合元.統合先 is not null { never "確定の会員は、統合先を持たない" }
        when 統合元.統合先 is null {
          move 統合元.状態: 確定 to 統合済み
          move 統合元.統合先: null to 統合先
          result 統合完了
        }
      }
    }
  }
  entry 統合元を数える query by 管理者 {
    describe "この会員に統合した会員がいるかを返す"
    given 会員: 会員 "数える会員"
    when any 会員.統合元.状態 is 統合済み { result いる }
    when none 会員.統合元.状態 is 統合済み { result いない }
  }
  entry 統合先を調べる query by 管理者 {
    describe "統合先が、さらに統合先を持つかを返す"
    given 会員: 会員 "会員証の会員"
    given 先: 会員.統合先
    when 会員.統合先 is null { result 統合していない }
    when 会員.統合先 is not null {
      when 先.統合先 is null { result 統合先で終わる }
      when 先.統合先 is not null { result 統合先も統合した }
    }
  }
}
usecase 統合元を数える by 管理者 { from 会員サーバー.統合元を数える {
  case any 会員.統合元.状態 is 統合済み { scenario 統合元がいる { setup 会員を統合する; given 会員 is 統合先 } }
  case none 会員.統合元.状態 is 統合済み { scenario 統合元がいない }
} }
usecase 会員を統合する by 管理者 { from 会員サーバー.統合する {
  case 統合元 is 統合先 { scenario 同じ会員は統合できない }
  case 統合元 is not 統合先 {
    case 統合元.状態 is 統合済み { scenario 統合済みの会員は統合できない }
    case 統合元.状態 is 確定 { scenario 会員を統合する }
  }
} }
usecase 統合先を調べる by 管理者 { from 会員サーバー.統合先を調べる {
  case 会員.統合先 is null { scenario 統合していない }
  case 会員.統合先 is not null {
    case 先.統合先 is null { scenario 統合先で終わる { setup 会員を統合する; given 会員 is 統合元 } }
    case 先.統合先 is not null {
      scenario 統合先も統合した {
        setup 会員を統合する as 一回目
        setup 会員を統合する as 二回目 { given 統合元 is 一回目.統合先; new 統合先 }
        given 会員 is 一回目.統合元
      }
    }
  }
} }
```

会員とグループ（多重度 `*`、`add`、`remove`、右側を書かない `any` と `none`）。

```furumospec
actor 管理者
actor 店の端末
shape ネットワーク越し { fail 届かない not applied }

system グループサーバー as ネットワーク越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  entry グループに追加する command by 管理者 {
    describe "会員をグループに追加する"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    when 先.状態 is 削除済み { fail 削除済みのグループ }
    when 先.状態 is 有効 {
      when any 会員.グループ is 先 { fail 追加済み }
      when none 会員.グループ is 先 { add 先 to 会員.グループ; result 追加した }
    }
  }
  entry グループから削除する command by 管理者 {
    describe "会員をグループから削除する"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 追加されていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 削除した }
  }
  entry 会員がいないグループを消す command by 管理者 {
    describe "会員のいないグループを消す"
    given 消す: グループ "消すグループ"
    when 消す.状態 is 削除済み { fail 削除済みのグループ }
    when 消す.状態 is 有効 {
      when any 消す.会員 { fail 会員がいる }
      when none 消す.会員 { move 消す.状態: 有効 to 削除済み; result 消した }
    }
  }
}
usecase グループに追加する by 管理者 {
  from グループサーバー.グループに追加する {
    case 先.状態 is 削除済み { scenario 削除済みのグループには追加できない }
    case 先.状態 is 有効 {
      case any 会員.グループ is 先 { scenario 追加済みのグループには追加できない }
      case none 会員.グループ is 先 { scenario 会員をグループに追加する }
    }
  }
}
usecase グループから削除する by 管理者 {
  from グループサーバー.グループから削除する {
    case none 会員.グループ is 元 { scenario 追加していないグループからは削除できない }
    case any 会員.グループ is 元 { scenario 会員をグループから削除する }
  }
}
usecase 会員がいないグループを消す by 管理者 {
  from グループサーバー.会員がいないグループを消す {
    case 消す.状態 is 削除済み { scenario 削除済みのグループは消せない }
    case 消す.状態 is 有効 {
      case any 消す.会員 { scenario 会員がいるグループは消せない }
      case none 消す.会員 { scenario 会員のいないグループを消す }
    }
  }
}
```

所属（結ぶだけのレコードと、作ったかの `state`）。

```furumospec
actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system 所属サーバー as ネットワーク越し {
  describe "会員とグループの所属を管理するサーバー"
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
  }
  entity 所属 {
    state 状態: 未作成 { describe "未作成の所属" } | 作成済み { describe "作成済みの所属" }
    references 会員: 会員 [1] "所属する会員"
    references グループ: グループ [1] "所属先のグループ"
  }
  entry 所属させる command by 管理者 {
    describe "会員をグループに所属させる"
    given 所: 所属 "作る所属"
    given 会員: 会員 "所属させる会員"
    given 先: グループ "所属先のグループ"
    when 所.状態 is 作成済み { fail 作成済み }
    when 所.状態 is 未作成 {
      move 所.状態: 未作成 to 作成済み
      move 所.会員: null to 会員
      move 所.グループ: null to 先
      result 所属させた
    }
  }
  entry 所属の会員を取得する query by 管理者 {
    describe "所属の会員とグループを返す"
    given 所: 所属 "読む所属"
    given 員: 所.会員
    given 先: 所.グループ
    when 所.状態 is 未作成 { fail 無い所属 }
    when 所.状態 is 作成済み {
      when 員.状態 is 有効 {
        when 先.状態 is 有効 { result 取得完了 }
        when 先.状態 is 削除済み { fail 削除済みのグループ }
      }
      when 員.状態 is 退会済み { fail 退会済みの会員 }
    }
  }
}

usecase 所属させる by 管理者 { from 所属サーバー.所属させる {
  case 所.状態 is 作成済み { scenario 作った所属には所属させられない }
  case 所.状態 is 未作成 { scenario 会員をグループに所属させる }
} }

usecase 所属の会員を取得する by 管理者 { from 所属サーバー.所属の会員を取得する {
  case 所.状態 is 未作成 { scenario 無い所属は取得できない }
  case 所.状態 is 作成済み {
    case 員.状態 is 有効 {
      case 先.状態 is 有効 { scenario 所属の会員を取得する { setup 会員をグループに所属させる } }
      case 先.状態 is 削除済み { scenario 削除済みのグループの所属は取得できない }
    }
    case 員.状態 is 退会済み { scenario 退会済みの会員の所属は取得できない }
  }
} }
```
