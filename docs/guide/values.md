# values: 分岐に、値の条件を付ける

このページは、振る舞いの層の分岐のうち、値で決まるものに条件を付ける書き方（値の層）の規則を、1つずつ並べる。題材は、図書館の貸し出しのサーバー。整数と列挙の項目で、書き始めから `check` が通るまでを1周する。一覧、文字列、日付、`range`、`rule` は `furumo guide value-types` にある。例の全体は、ページの最後にある。

## 値のブロックを書く場面

### 振る舞いの層の分岐のうち、値で決まるものに、値のブロックで条件を付ける

呼び出しの結果や `state` の値が、数や区分で決まるなら、`values 名前 { … }` を書いて、行き先ごとに条件を付ける。例では、記録の「貸し出しを確かめる」が、借りている冊数と、延滞している冊数で、どの結果を返すかが決まる。条件を書かなければ、furumoは、その分岐をどの値でも入れる分岐として扱う。

```furumospec excerpt
values 貸し出し {
  describe "本を借りるときの冊数"
…
  記録.貸し出しを確かめる is 貸せる when 借りている冊数 + 1 <= 貸し出しの上限 and 延滞している冊数 is 0
  記録.貸し出しを確かめる is 上限に達している when 借りている冊数 + 1 > 貸し出しの上限
```

### 値のブロックは、振る舞いの層に何も足さない

`entry`、`call`、`when`、`usecase` は、値のブロックがあってもなくても同じに書く。値のブロックを消しても、振る舞いの層の検査は同じに通る。値のブロックは、どの値のときにどの行き先へ進むかだけを足す。

### 値のブロックは、テスト仕様書の事前条件と、テストで使う値の一覧を変える

値の条件を付けた呼び出しは、テスト仕様書の事前条件が「…の呼び出しが…を返す」から、値の条件の文に変わる。`furumo views value-tests` は、テストケースごとに、境界の値と範囲の端の値を並べた一覧を出す。どちらも、`views` に `-system` を付けたときは、その `system` のテストで用意する値だけを書く。

```
| 2 | 上限を超えて借りられない | - 借りている冊数に1を足した数が、貸し出しの上限より大きい<br>- 延滞している冊数が1より小さい | 1. 本を借りる | エラー「上限に達している」を返す | 変わらない |

| 番号 | 行 | 値の条件 | 貸し出しの上限 | 借りている冊数 | 延滞している冊数 | 結果のあと: 借りている冊数 |
| 1 | 1-a | 借りている冊数に1を足した数が、貸し出しの上限と同じ。延滞している冊数が0 | 10 | 9 | 0 | 10 |
| 2 | 2-a | 借りている冊数に1を足した数が、貸し出しの上限より1大きい | 10 | 10 | 0 | - |
```

## 項目と出どころ

### 項目には、型と、値がどこから来るかを書く

`item 名前: 型 of 持つもの` と書く。整数は `int 下..上`（上が無ければ `int 下..`）、列挙は `値 | 値`。`entity` が持つ値は、`of system.entity` と書く。

```furumospec excerpt
item 借りている冊数: int 0..貸し出しの上限 of 図書館.会員 { describe "会員がいま借りている冊数"; example 2 }
```

### 利用者や呼び出し元が入れる値は、`by` で入れる人を書く

操作で入れる値は、`of` の代わりに `by` に `actor` か `system` を書く。furumoは、入れる値が範囲の外になる場合を受ける分岐があるかを調べる（下の「`check` が言ってくること」）。

```furumospec excerpt
item 延ばす日数: int 1..14 by 利用者 {
```

### 呼び出しの結果に入っている値は、`of` に呼び出しを書く

呼び出し先が返す値は、`of system.呼び出し` と書く。`after` で結果に付く値を書く項目も、同じ形にする（下の「結果のあとの値」）。実施する環境で決まる値（今日の日付など）は `of environment` と書く。日付の書き方は `furumo guide value-types` にある。

```furumospec excerpt
item 返却までの日数: int 1..30 of 図書館.借りる { describe "借りた本を返すまでの日数" }
```

### 項目には、代表の値を `example` で、説明を `describe` で書く

`example 値` は、境界から離れた、ふつうの値。値の一覧で、境界の行のほかの項目と、値の条件の無いテストケースの行が、この値を使う。`describe` は、値の一覧の項目の表に出る。テスト仕様書の条件の文は、`describe` でなく項目の名前で書くので、名前を、仕様書を読む人の言葉にする。

```furumospec excerpt
describe "返却の期限を延ばす日数"
example 7
```

## 分岐の条件

### 分岐の行き先ごとに、`when` で条件を書く

`呼び出し is 行き先 when 条件` を、行き先ごとに1行書く。行き先は、`result` か `fail` の名前。比べる語は `is`、`is not`、`<`、`<=`、`>`、`>=`。足し引きできるのは定数だけで、2つの項目の和は比べられない（`借りている冊数 + 1` は書けるが、`借りている冊数 + 借りる冊数` は書けない）。

```furumospec excerpt
記録.延長を確かめる is 予約がある when 予約の数 >= 1
記録.延長を確かめる is 回数を超えた when 延長した回数 is 2
```

### `state` の値も、値の条件で決まるなら同じ形で書く

`entity.state is 値 when 条件` と書く。例では、延滞している冊数が1以上なら、会員の「延滞」が「有る」になる。

```furumospec excerpt
会員.延滞 is 有る when 延滞している冊数 >= 1
会員.延滞 is 無い when 延滞している冊数 is 0
```

### 条件は、`and`、`or`、`not` でつなぐ

`and` のほうが強く結びつく。順序を変えるときは `( )` で囲む。列挙は `会員の種類 is 学生` のように `is` で比べ、値を `|` で並べられる。

```furumospec excerpt
記録.延長を確かめる is 延長できる when 予約の数 is 0 and 延長した回数 < 2 and 延ばす日数 <= 延ばせる日数
```

### 1つの分岐点は、1つのブロックにだけ書く

同じ呼び出しや `state` の行き先を、2つのブロックに分けて書くと、`check` がエラーにする。行き先の全部を、1つのブロックに書く。

```
library.furumospec:117: "会員.延滞" is also written in values "貸し出し". a branch is written in one values block only
```

## `check` が言ってくることと、直し方

### 条件が全部の値を受けていなければ、受けない値の例を添えてエラーにする

行き先の条件のどれにも入らない値の組があると、その例が出る。例では、「貸せる」を `<` で書いて、借りている冊数が9（上限より1小さい）のときが抜けた。境目を `<=` に直す。起きない組なら、`assume` に書く（下の「項目のあいだに成り立つ関係」）。

```
library.furumospec:90: the conditions of "記録.貸し出しを確かめる" do not cover every value, for example when "貸し出しの上限" is 10 and "借りている冊数" is 9 and "延滞している冊数" is 0. write a condition that receives it, or an assume that rules it out
```

### 条件が重なれば、重なる値の例を添えてエラーにする

2つの行き先の条件に、同時に入る値の組があると、その例が出る。片方の条件を狭めるか、どちらを先に返すかを `priority` に書く（次の節）。

```
library.furumospec:90: the conditions of "上限に達している" and "延滞がある" of "記録.貸し出しを確かめる" overlap, for example when "貸し出しの上限" is 10 and "借りている冊数" is 10 and "延滞している冊数" is 1. write priority for "記録.貸し出しを確かめる", or narrow the conditions
```

### 入れる値が範囲の外になりうるのに、受ける分岐が無ければ、エラーにする

`by` の項目は、範囲の1つ外の値（下の端より1小さい値、上の端より1大きい値）を、ほかの値とは別に受ける分岐が要る。入れる画面が範囲の外を入れさせないなら、`untested under` か `untested over` に理由を書く（下の「テストしないもの」）。

```
library.furumospec:108: item "延ばす日数" is entered by "利用者" and can be 0, outside 1..14, but no branch receives it. add a branch that receives it, or write untested under / over with a reason
```

### どの値でも通れないシナリオは、両立しない条件を添えてエラーにする

シナリオの経路が通る分岐の条件が、どの値の組でも同時に成り立たなければ、エラーになる。例では、借りている冊数の範囲を `0..貸し出しの上限 - 1` と書いたので、上限に達する値が無くなった。範囲か条件の誤りを直す。シナリオが要らないなら、`case` を見直す。

```
library.furumospec:61: scenario "上限を超えて借りられない" has no values that reach it: "記録.貸し出しを確かめる" returns 上限に達している cannot happen together under values "貸し出し"
```

### 例の値がどの経路の結果にも着かなければ、エラーにする

ブロックの例の値の組が、どの成功の経路の条件も満たさなければ、エラーになる。例では、延滞している冊数の例を1にしたので、「貸せる」に入れなかった。成功の経路に入る値に、`example` を直す。

```
library.furumospec:84: the examples of values "貸し出し" do not reach a result on any path. on the path from "図書館.借りる", with the examples, "記録.貸し出しを確かめる" returns 貸せる cannot happen. change an example
```

## 重なり、結果のあと、仮定

### 2つの誤りの条件が重なるなら、`priority` で先に返すほうを書く

`priority 呼び出し: 行き先, 行き先` と書くと、前に書いた行き先を先に返す。テスト仕様書は、後ろの行き先の条件に、前の行き先の条件の否定を足して書く。値の一覧には、2つの条件を両方満たす行が出る。

```furumospec excerpt
priority 記録.貸し出しを確かめる: 延滞がある, 上限に達している
```

### どちらを返すかを呼び出し先が決めるなら、`priority … external` と書く

範囲の外の `system` が、重なったときにどちらを返すかを決めていて、furumospecに書けないときは、`priority 呼び出し: external "理由"` と書く。重なりのエラーは出なくなる。

```furumospec excerpt
priority 記録.延長を確かめる: external "どちらを返すかは、記録の仕組みが決める"
```

### 結果のあとの値は、`after` に `項目 to 式` で書く

`after 呼び出し is 結果 { 項目 to 式 }` は、その結果に着いた直後の値。furumoは、着く経路の条件のもとで、式が項目の範囲を出るかを調べ、出るならエラーにする。値の一覧の「結果のあと:」の列は、この値。

```furumospec excerpt
after 図書館.借りる is 借りた {
  借りている冊数 to 借りている冊数 + 1
```

### 結果に付く値は、`after` に `項目 is 値 when 条件` で書く

結果と一緒に決まる値は、条件ごとに1行書く。同じ項目の行どうしの条件は、重なりと漏れを調べる。例では、返却までの日数が、会員の種類で決まる。

```furumospec excerpt
返却までの日数 is 21 when 会員の種類 is 学生
返却までの日数 is 14 when 会員の種類 is 一般
```

### 項目のあいだに成り立つ関係は、`assume` に書く

`assume 条件` は、どの値の組でも成り立つと、書く側が決めたこと。furumoは、確かめずに、全部の検査と値の一覧で使う。書かないと、成り立たない値の組（借りている冊数より延滞している冊数が多い会員）が、漏れの例や値の一覧に出る。

```furumospec excerpt
assume 延滞している冊数 <= 借りている冊数
```

## 値で決まらないもの、テストしないもの

### 値によらずその行き先になりうるなら、`external` に理由を書く

`呼び出し is 行き先 external "理由"` は、値の条件のほかに、その行き先になる場合があること。テスト仕様書は、その行き先を「…の呼び出しが…を返す」のまま書く。値の一覧のその行は、値の条件が空。

```furumospec excerpt
記録.貸し出しを確かめる is 貸せない external "司書が、本の傷みを見て貸し出しを止める"
```

### テストしない観点は、項目の `untested` に理由を書く

`untested 観点 "理由"` を項目の `{ }` に書くと、その観点の値を、値の一覧に出さず、受ける分岐が無いことを `check` が言わない。整数の観点は `min`（下の端）、`max`（上の端）、`under`（下の端の1つ外）、`over`（上の端の1つ外）。ほかの型の観点は `furumo guide value-types` にある。

```furumospec excerpt
untested under "窓口の画面は、1から14までしか入れられない"
untested over "窓口の画面は、1から14までしか入れられない"
```

## 項目をブロックの外に置く

### 2つのブロックが同じ値を使うなら、項目をトップレベルに1つ書く

`item`、`bound`、`assume` は、`values` の外（ファイルの直下）にも書ける。例では、「貸し出し」と「延長」の2つのブロックが、延滞している冊数を使う。ブロックの中の項目は、そのブロックだけのもの。同じ名前と出どころの項目を2つのブロックに書き、同じ経路で両方を読むと、`check` が、2つの別の項目だと指摘する。どのブロックも使わないトップレベルの宣言も、指摘する。

```furumospec excerpt
item 延滞している冊数: int 0.. of 図書館.会員 { describe "返却の期限を過ぎた本の冊数"; example 0 }
```

## 例の全体

図書館のサーバーの例。furumoは、「延滞」と「貸し出し」から出る遷移が無いという指摘と、「有る」に入る遷移が無いという指摘を報告する。値の層は、エラーも指摘も報告しない。

```furumospec
actor 利用者

shape 図書館の中 { }

system 記録 as 図書館の中 {
  operation 貸し出しを確かめる query {
    describe "会員が、その冊数を借りられるかを確かめる"
    result 貸せる
    fail 上限に達している
    fail 延滞がある
    fail 貸せない
  }
  operation 延長を確かめる query {
    describe "借りている本の返却の期限を、延ばせるかを確かめる"
    result 延長できる
    fail 予約がある
    fail 回数を超えた
    fail 日数が長すぎる
  }
}

system 図書館 as 図書館の中 {
  entity 会員 {
    state 延滞: 無い { describe "返却の期限を過ぎた本が無い" }
              | 有る { describe "返却の期限を過ぎた本がある" }
  }
  entity 本 {
    state 貸し出し: 貸し出し中 { describe "貸し出している本" }
  }

  entry 借りる command by 利用者 {
    describe "本を借りる"
    given 会員: 会員 "借りる会員"
    call 記録.貸し出しを確かめる() {
      when result 貸せる { result 借りた }
      when fail 上限に達している { fail 上限に達している }
      when fail 延滞がある { fail 延滞がある }
      when fail 貸せない { fail 貸せない }
    }
  }

  entry 延長する command by 利用者 {
    describe "借りている本の返却の期限を延ばす"
    given 会員: 会員 "延長する会員"
    given 本: 本 "延長する本"
    when 会員.延滞 is 有る { fail 延滞がある }
    when 会員.延滞 is 無い {
      call 記録.延長を確かめる() {
        when result 延長できる { result 延長した }
        when fail 予約がある { fail 予約がある }
        when fail 回数を超えた { fail 回数を超えた }
        when fail 日数が長すぎる { fail 日数が長すぎる }
      }
    }
  }
}

usecase 本を借りる {
  from 図書館.借りる {
    case 記録.貸し出しを確かめる is 貸せる { scenario 本を借りる }
    case 記録.貸し出しを確かめる is 上限に達している { scenario 上限を超えて借りられない }
    case 記録.貸し出しを確かめる is 延滞がある { scenario 延滞があると借りられない }
    case 記録.貸し出しを確かめる is 貸せない { scenario 司書が止めると借りられない }
  }
}

usecase 返却の期限を延ばす {
  from 図書館.延長する {
    case 会員.延滞 is 有る { scenario 延滞があると延ばせない }
    case 会員.延滞 is 無い {
      case 記録.延長を確かめる is 延長できる { scenario 期限を延ばす }
      case 記録.延長を確かめる is 予約がある { scenario 予約があると延ばせない }
      case 記録.延長を確かめる is 回数を超えた { scenario 回数を超えると延ばせない }
      case 記録.延長を確かめる is 日数が長すぎる { scenario 長すぎる日数には延ばせない }
    }
  }
}

bound 貸し出しの上限: int of 図書館 { describe "1人が同時に借りられる冊数"; example 10 }
item 借りている冊数: int 0..貸し出しの上限 of 図書館.会員 { describe "会員がいま借りている冊数"; example 2 }
item 延滞している冊数: int 0.. of 図書館.会員 { describe "返却の期限を過ぎた本の冊数"; example 0 }
assume 延滞している冊数 <= 借りている冊数

values 貸し出し {
  describe "本を借りるときの冊数"

  item 会員の種類: 一般 | 学生 of 図書館.会員 { describe "会員の区分" }
  item 返却までの日数: int 1..30 of 図書館.借りる { describe "借りた本を返すまでの日数" }

  記録.貸し出しを確かめる is 貸せる when 借りている冊数 + 1 <= 貸し出しの上限 and 延滞している冊数 is 0
  記録.貸し出しを確かめる is 上限に達している when 借りている冊数 + 1 > 貸し出しの上限
  記録.貸し出しを確かめる is 延滞がある when 延滞している冊数 >= 1
  記録.貸し出しを確かめる is 貸せない external "司書が、本の傷みを見て貸し出しを止める"
  priority 記録.貸し出しを確かめる: 延滞がある, 上限に達している

  after 図書館.借りる is 借りた {
    借りている冊数 to 借りている冊数 + 1
    返却までの日数 is 21 when 会員の種類 is 学生
    返却までの日数 is 14 when 会員の種類 is 一般
  }
}

values 延長 {
  describe "返却の期限を延ばすときの、予約と回数"

  item 予約の数: int 0.. of 図書館.本 { describe "その本を待っている予約の数"; example 0 }
  item 延長した回数: int 0..2 of 図書館.本 { describe "その本の返却の期限を延ばした回数"; example 0 }
  item 延ばす日数: int 1..14 by 利用者 {
    describe "返却の期限を延ばす日数"
    untested under "窓口の画面は、1から14までしか入れられない"
    untested over "窓口の画面は、1から14までしか入れられない"
    example 7
  }
  bound 延ばせる日数: int of 図書館 { describe "1回に延ばせる日数の上限"; example 7 }

  会員.延滞 is 有る when 延滞している冊数 >= 1
  会員.延滞 is 無い when 延滞している冊数 is 0
  記録.延長を確かめる is 延長できる when 予約の数 is 0 and 延長した回数 < 2 and 延ばす日数 <= 延ばせる日数
  記録.延長を確かめる is 予約がある when 予約の数 >= 1
  記録.延長を確かめる is 回数を超えた when 延長した回数 is 2
  記録.延長を確かめる is 日数が長すぎる when 延ばす日数 > 延ばせる日数
  priority 記録.延長を確かめる: external "どちらを返すかは、記録の仕組みが決める"
}
```
