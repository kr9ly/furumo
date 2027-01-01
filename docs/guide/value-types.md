# value-types: 一覧、文字列、日付と時刻、境界

このページは、`values` のブロックの項目の型ごとの書き方の規則を、1つずつ並べる。`values` のブロック、項目とデータソース、分岐の条件、`check` の読み方は `furumo guide values` にある。題材は、駐車場の精算のサーバー。例の全体は、ページの最後にある。

## 一覧

### 子を複数持つ値は、`many` に中の項目を書く

`item 名前: many 下..上 { item … }` と書く。中の項目は、データソースを書かない（一覧のデータソースが、中の項目のデータソース）。テストデータでは、一覧の列に、要素ごとの中の項目の値が「(60) (60)」の形で並ぶ。

```furumospec excerpt
item 割引券: many 0..5 by 利用者 {
  describe "出された割引券"
  item 割引時間: int 30..180 { example 60 }
```

### 一覧の中の項目は、`any`、`all`、`count` で比べる

`any 一覧.項目` はどれかの要素で、`all 一覧.項目` は全部の要素で成り立つ条件。`all` は、0件でも成り立つ。件数は `count 一覧` で比べる。

```furumospec excerpt
記録.割引券を確認する is 割引券が利用可 when count 割引券 <= 3 and all 割引券.割引時間 <= 割引の上限
記録.割引券を確認する is 割引券が利用不可 when count 割引券 > 3 or any 割引券.割引時間 > 割引の上限
```

### 要素の値の合計は、`sum` で書く

`sum 一覧.項目` は、全部の要素の値の合計。要素ごとの計算の合計も書ける（`sum 明細.単価 * 明細.数`）。和や比べる式の中に書ける（`sum 割引券.割引時間 + 送料 <= 上限`）。furumoは、件数を1件ずつ分けて調べるので、件数の上の端が8を超える一覧では、9件から先を調べず、「解けなかった」と、上の端を書くべき一覧を言う。

### 一覧には、件数の例を `example count` で書く

`example count 数` は、テストデータで使う、ふつうの件数。上限の無い一覧（`many 0..`）は、件数の例と、上の端の観点を外す `untested max` が要る。書かないと、`check` がエラーにする。

```furumospec excerpt
example count 1
```

```
parking.furumospec:91: many "割引券" has no upper bound, so it needs an example of its count. write example count <number> in its { }
```

## 文字列と、名前を付けた条件

### 文字列は、`text` に文字の数の範囲を書く

`text 下..上` の範囲は、文字の数。例は `example "1234"` のように `"` で囲む。テストデータには、文字の数の下の端と上の端の文字列と、入れる値なら、当てはまらない文字列（1文字足りない、1文字多い、種類の外の文字）が出る。

```furumospec excerpt
item ナンバー: text 1..4 by 利用者 {
```

### 形の規則は、正規表現を `matches` で書く

`項目 matches "正規表現"` は、文字列の全体が正規表現に当てはまる条件。furumoは、正規表現どうしの重なりと漏れも調べ、テストデータの文字列は、正規表現に当てはまるかを検査しながら、例の文字列から作る。

```furumospec excerpt
rule ナンバーの形(v: text) { describe "1桁から4桁の数字"; v matches "[0-9]{1,4}"; example "12"; example not "12a" }
```

### 形の規則には、`rule` で名前を付ける

`rule 名前(引数: 型) { 式 }` は、名前を付けた条件。`describe` は、テスト仕様書の条件の文になる（ナンバーが「1桁から4桁の数字」を満たす）。`describe` を書かないと、`rule` の名前がそのまま文に出る。正規表現をそのまま条件に書くと、文とテストデータに正規表現が出るので、人が読む条件は `rule` に包む。`example` は満たす値、`example not` は満たさない値で、`check` が、式と合うかを検査する。

```
parking.furumospec:100: example "12a" of rule "ナンバーの形" does not satisfy the rule
```

### 中身を書けない条件は、式の無い `rule` にし、`requires` で前提を書く

登録した一覧にあるか、のように、furumospecに中身を書けない条件は、式を書かずに `describe` だけの `rule` にする。その条件を満たす値が、ほかの条件も満たすなら、`requires` に書く。書かないと、`check` が、2つの関係を警告する。furumoは、式の無い `rule` をどの値が満たすかを知らない。値の条件が満たす側で読むなら `example`、満たさない側（`not`）で読むなら `example not` を書く。テストデータの値は、この例から取る。書かなければ、`check` がエラーにする。

```furumospec excerpt
rule 入庫した車にある(v: text) { describe "入庫した車のナンバーの一覧にある"; requires ナンバーの形(v); example "12"; example not "34" }
```

```
parking.furumospec:101: warning: rule "入庫した車にある" says nothing about "ナンバーの形", so a value can satisfy "入庫した車にある" without matching "[0-9]{1,4}". if one implies the other, write requires
```

## 日付と時刻

### 月、日、時刻、日時は、型に単位を書く

型は `month`、`date`、`time minute`、`time second`、`datetime minute`、`datetime second`。定数は `2027-01`、`2027-01-15`、`10:00`、`2027-01-15T10:00` と書く。時刻は0時からその日の最後までで、日をまたがない。

```furumospec excerpt
item 入庫時刻: datetime minute of 駐車場.駐車 { describe "車が入庫した時刻"; example 2027-01-15T10:00 }
```

### 日付と時刻の足し引きは、単位を付けて書く

足し引きの単位は `second`、`minute`、`hour`、`day`、`month`。テスト仕様書とテストデータの文は、「入庫時刻の30分後」の形になる。

```furumospec excerpt
記録.料金を確認する is 無料 when 精算時刻 <= 入庫時刻 + 30 minute
```

### 時間帯は `range` に名前を付け、`in` で比べる

`range 名前: 下 .. 上` は両端を含み、`..<` は上の端を含まない。時刻の範囲は日をまたげないので、夜の10時から朝の6時までは、`or` でつないだ2つの比較か、日時で書く。

```furumospec excerpt
range 夜間: 00:00 ..< 06:00
出口.ゲート is 閉鎖中 when 通過時刻 in 夜間
```

```
parking.furumospec:116: range "夜間" has its lower end 22:00 after its upper end 06:00. a range of time does not cross midnight. write it as two comparisons joined by or, or with datetime
```

### 足し引きして比べる日付と時刻には、切り替わりをまたぐ行が出る

足し引きをした比較の境界の点に、月末、うるう年の2月29日、年、0時をまたぐ値を持つ行を、テストデータに足す。日付の計算の誤りを見つけるための行で、足し引きの無い比較には出ない。

```
| 4 | 4-i | 精算時刻が入庫時刻の30分後。入庫時刻と精算時刻の日付が違う | 2027-01-16T00:29 |  | 2027-01-15T23:59 | "1234" | 0件 |
```

## 割り算と余り

### 割り算は、端数の扱いを `floor`、`ceil`、`round` で書く

整数の割り算は、`floor(合計金額 / 人数)`（切り捨て）、`ceil(…)`（切り上げ）、`round(…)`（四捨五入。0.5は大きいほうへ）のどれかで書く。端数の扱いは仕様そのもので、同じ値の組でも、切り捨てと切り上げで分岐先が変わるので、割り切れる割り算にも書く。`/` だけを書くと、エラーになる。余りは `回数 % 2`。割る数は、正の数か項目。テスト仕様書とテストデータの文は、「合計金額を人数で割って切り上げた数が、上限額以下」の形になる。テストデータには、割った結果が境界にある組のうち、割り切れる組と、結果が変わる手前の組が出る（切り上げなら「合計金額から1を引いた数が人数で割り切れる」。上限額が1000で人数が3なら、3000と2998）。

### 項目で割るときは、0になる場合を、別の条件か別の分岐先で書く

割る項目が、同じ行の条件のもとで0になりうると、エラーになる（`"人数" can be 0 here, and the condition divides by it`）。0で割った値は無いので、その値の組で、条件が真か偽かを言えない。`人数 >= 1 and ceil(合計金額 / 人数) <= 上限額` のように `and` の左で0を除くか、0の場合を処理する分岐先を書く。一覧の件数で割るときは、件数が0の場合（`count 明細 >= 1 and …`）。

## 値の分からない境界

### テストする環境で決まる値は、`bound` に書く

`bound 名前: 型 of 持つもの` は、テストの中で変えない値。`of system` はその `system` の設定、`of system.entity` はその `entity` が持つ値（会員ごとの上限など）。`example` があれば、テストデータは、その値に固めてほかの項目の値を決める。

```furumospec excerpt
bound 割引の上限: int of 駐車場 { describe "割引券1枚で割り引ける時間の上限（分）" }
```

### 例の無い境界は、テストデータで、境界の列を空にする

例が無ければ、境界の値は書けない。テストデータは境界の列を空にし、境界との差が決まる項目を「上限 + 1」の形で書く。行が成り立つために境界の値が決まる行は、その値をテスト条件に足し（「割引の上限が59」）、項目を数で書く。

```
| 3 | 3-b | 割引券に、割引時間が割引の上限より1大きい割引券が1件以上ある。割引の上限が59 | - |  | - | "1234" | (60) |
```

## 型ごとの観点

### 型ごとに、テストデータに出す観点が決まっている。テストしないものは `untested` に書く

`untested 観点 "理由"` を項目の `{ }` に書くと、その観点の行を出さず、入れる値の範囲外の値を処理する分岐が無いことを `check` が言わない。表に無い名前は、エラーになる。

| 型 | 観点 |
|---|---|
| `int` | `min`、`max`、`under`、`over`（`under` と `over` は入れる値だけ） |
| `text` | `min`、`max`（文字の数の端の文字列）、`under`、`over`（文字の数の1つ外）、`empty`（空の文字列）。`under`、`over`、`empty` は入れる値だけ |
| `many` | `none`（0件）、`max` |
| `month` | `newyear` |
| `date` | `monthend`、`leapday`、`newyear` |
| `time` | `midnight` |
| `datetime` | `monthend`、`leapday`、`newyear`、`midnight` |

```furumospec excerpt
untested under "精算機は、空のままでは精算させない"
```

## 項目をブロックの外に置く

### 2つのブロックが同じ値を使うなら、項目をトップレベルに1つ書く

`item`、`bound`、`assume` は、`values` の外（ファイルの直下）にも書ける。`furumo guide values` の例では、「貸出」と「延長」の2つのブロックが、延滞中の冊数を使う。ブロックの中の項目と `assume` は、そのブロックだけのもの（経路の検査も、経路が値を読むブロックの `assume` だけを読む）。同じ名前とデータソースの項目を2つのブロックに書き、同じ経路で両方を読むと、`check` が、2つの別の項目だと警告する。どのブロックも使わないトップレベルの宣言も、警告する。トップレベルの項目の `example` は、それを読む全部のブロックで、成功の経路に到達する値にする。

```
item 延滞中の冊数: int 0.. of 図書館.会員 { describe "返却の期限を過ぎた本の冊数"; example 0 }
```

## 例の全体

駐車場のサーバーの例。furumoは、「精算」と「ゲート」から出る遷移が無いという警告と、「閉鎖中」に入る遷移が無いという警告を報告する。テスト条件の検査では、エラーも警告も出ない。

```furumospec
actor 利用者

shape 駐車場の中 { }

system 記録 as 駐車場の中 {
  operation 車を検索する query {
    describe "入れたナンバーの車が、入庫した車の中にあるかを探す"
    result 該当する車あり
    fail 該当する車なし
    fail ナンバーの形式が不正
  }
  operation 割引券を確認する query {
    describe "出された割引券が、使えるかを確かめる"
    result 割引券が利用可
    fail 割引券が利用不可
  }
  operation 料金を確認する query {
    describe "入庫してからの時間で、料金がかかるかを確かめる"
    result 無料
    result 有料
  }
}

system 駐車場 as 駐車場の中 {
  entity 駐車 {
    external "このfurumospecの操作では作らない"
    state 精算: 未精算 { describe "精算していない" }
  }
  entity 出口 {
    external "このfurumospecの操作では作らない"
    state ゲート: 開放中 { describe "出口のゲートが開く" }
                | 閉鎖中 { describe "夜間で、出口のゲートが閉じている" }
  }

  entry 駐車料金を精算する query by 利用者 {
    describe "ナンバーと割引券で、料金を精算する"
    given 駐車: 駐車 "精算する車"
    call 記録.車を検索する() {
      when result 該当する車あり { }
      when fail 該当する車なし { fail 該当する車なし }
      when fail ナンバーの形式が不正 { fail ナンバーの形式が不正 }
    }
    call 記録.割引券を確認する() {
      when result 割引券が利用可 { }
      when fail 割引券が利用不可 { fail 割引券が利用不可 }
    }
    call 記録.料金を確認する() {
      when result 無料 { result 無料で出庫可 }
      when result 有料 { result 支払いが必要 }
    }
  }

  entry 出庫する query by 利用者 {
    describe "出口のゲートを通る"
    given 出口: 出口 "通る出口"
    when 出口.ゲート is 開放中 { result 出庫可 }
    when 出口.ゲート is 閉鎖中 { fail ゲートが閉鎖中 }
  }
}

usecase 駐車料金を精算する {
  from 駐車場.駐車料金を精算する {
    case 記録.車を検索する is 該当する車なし { scenario 車が見つからない }
    case 記録.車を検索する is ナンバーの形式が不正 { scenario ナンバーの形が違う }
    case 記録.車を検索する is 該当する車あり {
      case 記録.割引券を確認する is 割引券が利用不可 { scenario 割引券が使えない }
      case 記録.割引券を確認する is 割引券が利用可 {
        case 記録.料金を確認する is 無料 { scenario 無料で出る }
        case 記録.料金を確認する is 有料 { scenario 料金を払う }
      }
    }
  }
}

usecase 出口を通る {
  from 駐車場.出庫する {
    case 出口.ゲート is 開放中 { scenario 出口を通る }
    case 出口.ゲート is 閉鎖中 { scenario 夜間は出られない }
  }
}

values 精算 {
  describe "精算するときの、ナンバー、割引券、時刻"

  item ナンバー: text 1..4 by 利用者 {
    describe "精算機に入れたナンバー"
    untested under "精算機は、空のままでは精算させない"
    untested over "精算機は、4文字までしか入れられない"
    example "1234"
  }
  item 割引券: many 0..5 by 利用者 {
    describe "出された割引券"
    item 割引時間: int 30..180 { example 60 }
    example count 1
  }
  item 入庫時刻: datetime minute of 駐車場.駐車 { describe "車が入庫した時刻"; example 2027-01-15T10:00 }
  item 精算時刻: datetime minute of environment { describe "精算機で精算した時刻"; example 2027-01-15T12:00 }
  bound 割引の上限: int of 駐車場 { describe "割引券1枚で割り引ける時間の上限（分）" }

  rule ナンバーの形(v: text) { describe "1桁から4桁の数字"; v matches "[0-9]{1,4}"; example "12"; example not "12a" }
  rule 入庫した車にある(v: text) { describe "入庫した車のナンバーの一覧にある"; requires ナンバーの形(v); example "12"; example not "34" }

  記録.車を検索する is 該当する車あり when 入庫した車にある(ナンバー)
  記録.車を検索する is 該当する車なし when ナンバーの形(ナンバー) and not 入庫した車にある(ナンバー)
  記録.車を検索する is ナンバーの形式が不正 when not ナンバーの形(ナンバー)
  記録.割引券を確認する is 割引券が利用可 when count 割引券 <= 3 and all 割引券.割引時間 <= 割引の上限
  記録.割引券を確認する is 割引券が利用不可 when count 割引券 > 3 or any 割引券.割引時間 > 割引の上限
  記録.料金を確認する is 無料 when 精算時刻 <= 入庫時刻 + 30 minute
  記録.料金を確認する is 有料 when 精算時刻 > 入庫時刻 + 30 minute
}

values 出口 {
  describe "出口のゲートが開く時間帯"

  item 通過時刻: time minute of environment { describe "出口を通過した時刻"; example 10:00 }
  range 夜間: 00:00 ..< 06:00

  出口.ゲート is 閉鎖中 when 通過時刻 in 夜間
  出口.ゲート is 開放中 when 通過時刻 not in 夜間
}
```
