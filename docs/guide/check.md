# check: 検査と `coverage` の出力を読む

## `check`

`furumo check <furumospecのディレクトリ>` は、furumospecを読み込んで検査する。報告は2種類。

- エラー: 規則に反しているもの。`ファイル:行: 文`。1つでもあれば、終了コードが1になる。エージェントが全部直す。直し方によって利用者に見える動きが変わるときは、直し方を人に選んでもらう
- 警告: 規則には反していないが、人が見て判断するもの。`ファイル:行: warning: 文`。良し悪しを、furumoは決めない。エージェントは、直すかそのままにするかを、人に確認する

furumoは、最後の行に件数を出す。`no errors. 2 warning(s). 4 file(s), 2 system(s), 3 screen(s), 3 usecase(s)`

よく出るエラーと、直し方。

| 文の始まり | 直し方 |
|---|---|
| `… needs not applied or maybe applied` / 逆の向き | `shape` の `fail` の `applied` の書き方（`furumo guide system`） |
| `call …() does not handle …`、`… the callee does not return this` | `call` の `when result` / `when fail` を、呼び出し先が返すものに合わせる（`furumo guide call`） |
| `… may be "…" at this point, which is not written as a source value` | `move` の遷移元が合わない。待つ間に、ほかのトリガーが変えた場合を含む。ほかの画面から呼ぶ `entry` も、ほかの利用者の端末から、待つ間にいつでも起きるものとして調べる。待つ前に別の値へ移すか、遷移元に値を足す。結果を受け取ったあとで `entity` の値を見直すなら、`when` を足す。起きない組み合わせなら、理由を `never` に書く（`furumo guide when`） |
| `… may be "…" at this point, which is not written in the condition on source value …` | 遷移元の値の `{ 中 is 値 }` の条件に合わない中の値のまま、`move` に来る。条件に値を足すか、`move` の前の `when` で、合わない値を分ける |
| `this when matches the same combination as the when at line …` | `when` が重なっている。どちらかの条件を狭める |
| `no when matches this combination: …` | `when` の並びが、全部の組み合わせを処理するようにする。起きないなら `never` と理由 |
| `no path matches this case`、`no path reaches scenario …` | `case` の値が、その経路では起きない。`case` の並びを見直す（`furumo guide usecase`） |
| `… checked … only in a when joined with or`、`… also checked in a when joined with or` | `or` でつないだ `when` は、`case` で分けられない。1つの `state` を見る `when` を入れ子にして書き直す（`furumo guide usecase`） |
| `… needs command or query after its name` | `entry` と `operation` の名前のあとに、`command`（変える）か `query`（読むだけ）を書く（`furumo guide system`） |
| `go to screen … must say push, replace, or reset` | 離れる画面を残すなら `go push`、無くすなら `go replace` と書く（`furumo guide go`） |
| `entity … needs exit keep or exit reset after its name` | アプリが終了したあとに `state` が残るなら `exit keep`、初期値に戻るなら `exit reset` と書く（`furumo guide go`） |
| `… may be … when go push at … leaves the screen, while a call is waiting` | 待っている値のまま離れたあとの値を、その値に `leave to` で書く。書かないと人が決めたら `leave { untested "理由" }`（`furumo guide go`） |
| `… is not a state that contains value …`、`value …, which contains …, also has leave to. write leave to in only one of them` | `leave to 状態: 値` の `state` は、その値を囲む `state`（親、親の親）だけ。親の値と中の値の両方に `leave to` を書いたら、どちらかを消す（`furumo guide go`） |
| `"…" is declared transient, but "…" has no outgoing transition from "…"` | `transient` を書いた値から出る文を書くか、止まってよい値なら `transient` を消す（`furumo guide state`） |
| `decision … has no values row`、`result … of decision … has no values row` | `decision` の結果は、値のブロックが決める。`system名.decision名 is 結果 when …` を、結果ごとに書く（`furumo guide values`） |
| `… cannot be written inside decision` | `decision` には、`describe` と、選ぶ結果の `result` と `fail` だけを書く。手順を書くなら `process` にする（`furumo guide system`） |
| `a call of decision … cannot be cancelled`、`… cannot use a policy` | `decision` の呼び出しは待たないので、`when cancel` と `policy` を消す |
| `"…" is a decision. a case names its result with the system's name` | `case` に `system名.decision名 is 結果` と書く |
| `call …() does not handle cancel` | ほかのトリガーの `cancel` で止められうる呼び出しに、`when cancel { … }` を書く（`furumo guide call`） |
| `usecase … is not in any group` | `group` を1つでも書いたら、全部の `usecase` をどれかの `group` に入れる（`furumo guide usecase`） |
| `the conditions of … do not cover every value, for example when …` | テスト条件の漏れ。例の値の組を処理する条件を足す。起きない組なら `assume` に書く（`furumo guide values`） |
| `an assume with state … must be written at the top level, not inside values …` | `state` を書いた `assume` を、`values` の外（ファイルの直下）に移す。どのブロックの経路でも、その `state` を読めば効く |
| `write how to round the result of the division: floor(…), ceil(…), or round(…)` | 割り算を `floor(x / y)`、`ceil(…)`、`round(…)` のどれかで書く（`furumo guide value-types`） |
| `… can be 0 here, and the condition divides by it`、`… can have 0 elements here, …` | 割る項目が0の場合を、`and` の左の条件（`人数 >= 1 and …`）か、別の分岐先で書く |
| `the condition sums many …, and only counts up to 8 were looked at` | `sum` を含む条件を、9件から先の件数で調べていない。一覧の範囲の上の端を8以下にする（`furumo guide value-types`） |
| `… has no upper end, and the condition calculates with it` | 和や積を含む条件を、上の端の無い項目のせいで決めきれなかった。名前の出た項目の範囲に、上の端を書く |
| `the conditions of … and … of … overlap, for example when …` | テスト条件の重なり。条件を狭めるか、`priority` を書く（`furumo guide values`） |
| `item … is entered by … and can be …, outside …, but no branch handles it` | 入れる値の範囲外の値を処理する分岐を足す。入れる画面が範囲外の値を入れさせないなら、`untested under` / `over` に理由を書く |
| `scenario … has no values that reach it: … cannot happen …` | どの値でも、そのシナリオの経路を通れない。並んだ条件のどれかか、項目の範囲を直す。シナリオが要らないなら `case` を見直す |
| `a combination written as never has values that reach it: …` | 判断の結果の `when` に `never` と書いた組み合わせを、値のブロックの条件が通す。起きるなら、その結果の処理を書く。起きないなら、起きない理由を値のブロックの条件に書く（`furumo guide values`） |
| `after … is …, … can become …, outside …` | 事後条件の値が範囲を出る。到達する条件を狭めるか、範囲外の値を処理する分岐を足す |
| `… after … changes a value that a later condition in the same operation reads, but the new value is not an expression furumo can carry …` | 同じ操作の中で、`after` が、列挙か文字列の値か一覧に変えた項目を、あとの判断が読んでいる。その判断は、始める前の値で読んだので、シナリオに当てはまる値が無い。判断を、値を変える前に置けるかを見る。置けなければ、あとの判断が、変えた項目ではなく、変える前の判断の結果を読む形に書く |
| `the examples of values … do not reach a result on any path` | `example` を、どれかの成功の経路の条件を満たす値にする |
| `… is also written in values …` | 1つの分岐点の分岐先を、1つの値のブロックにまとめる |
| `item … needs an example`、`many … needs an example of its count` | 項目に `example` を書く |
| `example … of rule … does not satisfy …`、`example not … of rule … satisfies the rule` | `rule` の式か、例の値を直す（`furumo guide value-types`） |
| `rule … has no expression, so furumo cannot tell which value satisfies it`、`… does not satisfy it` | 式の無い `rule` に、満たす値を `example`、満たさない値を `example not` で書く。値の条件が読む側の例だけでよい（`furumo guide value-types`） |
| `e2e condition … is not about any end-to-end test case`、`no test case of setup … ends in a state that scenario … starts from` | `e2e` の中の条件か `setup` が、E2Eテストのテストケースに合わない。エラーの文に並ぶ値から、条件を書き直す（`furumo guide e2e`） |
| `data item "…" is not in any values block`、`… is in more than one values block` | `input` のデータ項目を、`values` の `item` の名前で書く。2つのブロックにあれば `ブロック.項目` と書く（`furumo guide screen`） |
| `data item "…" is not entered by anyone`、`… is entered by "…", but screen "…" belongs to system "…"` | 欄のデータ項目は、画面の `system` か画面の操作の `by` が入れる値。項目の `by` を直すか、別の項目を欄にする |
| `data item "…" is inside a list` | 欄には、一覧の外の項目を書く。一覧の要素ごとの値を入れる欄は書けない |
| `… may be missing at this point, and … reads that record`、`… may be missing … deletes it`、`reads … where … does not exist` | 読む前と消す前に `when 名前 is null` か `is not null` で分ける（`furumo guide records`） |
| `… may already exist at this point, and this statement creates it` | `create 名前` は、`when 名前 is null` の分岐に書く。ほかの `system` を待ったあとは、確かめ直す（`furumo guide records`） |
| `repeating call self has a path back to the same state…` | `call self` の繰り返しが終わる条件が、`state` に無い。条件が呼び出し先の中にあるなら、人に確認して、そのままにする（`furumo guide call`） |
| `reads entity …, but no record of it can exist` | `create` する操作を書くか、`entity` に `external "理由"` を書く（`furumo guide records`） |
| `… may point at no record at this point`、`… may not point at a record yet` | 読む前に `when 名前.関連端 is null` で分ける。多重度 `1` は、どの経路が読むよりも前に `move` で結ぶ（`furumo guide relations`） |
| `… still points at a deleted record`、`… has multiplicity 1, but the created record … does not point at a record` | 消すレコードを指す関連端は、付け替えるか `null` にする。作るレコードの `[1]` の関連端は、`create` の `{ }` か `move` で決める（`furumo guide records`） |
| `… may already contain …`、`… may not contain …` | `add` と `remove` の前に `when any 名前.関連端 is 名前` と `none` で分ける（`furumo guide relations`） |
| `there is a path where the trigger ends while …, declared "subsets …", has a record that is not in …` | 相手の関連端から外す操作で、`subsets` の関連端も外す（`furumo guide relations`） |
| `a record of … with the same … may already exist`、`moving … may make two records of …`、`after changes …, which is unique` | 書く前に、同じ組の `given … [0..1] { … }` を置き、`is null` を確かめる（`furumo guide records`、`value-records`） |
| `a record with the same … may already exist. unique … can be kept by create [*] only when …`、`the records created by create [*] may have the same …` | `unique` の組に、元の `entity` で重ならない名前と、同じ操作で作ったレコードの両方が入るようにする（`furumo guide records`） |
| `… has two givens (…), so the values cannot tell which one … belongs to`、`… is named differently by the givens of the triggers` | 項目の前に `given` の名前を書く（`統合元.ポイント`。`furumo guide value-records`） |
| `reads the set …`（続けて、`does not say whether …` などの理由） | 集合に入るかを経路が言うように `when` で分ける。読めない形は、書き直し方を確認する（`furumo guide value-records`） |
| `… reads the records of a reference …`、`reads … after a move changes …`、`… has rows with both "… is null" and "… is not null"` | 読むレコードの `given` の名前で書くか、`when` で経路を分ける（`furumo guide value-records`） |
| `given … has the same entity as given … of the setups before it`、`given … matches N records by name`、`given … is bound twice` | あとの側に `given 名前 is setup名.名前` か `new 名前` を書く。どのレコードかは、シナリオの `case` が求める `state` から決める（`furumo guide e2e`） |
| `given … and given … are records of entity … with the same description`、`… are decided by the same relation` | 説明を別の文にする。同じ関連端で決まる `given` は1つにする（`furumo guide state`） |
| `"fail …" is declared not applied …, but this path has already changed …` | `fail` を変更の前に書くか、`shape` に宣言していない `fail` の名前にする（`furumo guide system`） |

よく出る警告。

| 警告 | 意味 |
|---|---|
| `"…" has no outgoing transition from "…"` | その値から変わる文が無い。終わりの値なら、そのままでよい。値の中の `state` の値は、自分の `move` で出るか、親の値が、中がその値のときに出れば、出られるものとする。親が出るのが、中が別の値のときだけなら、この警告が出る |
| `… has no outgoing transition from "…" other than leave to. while the screen is shown, … stays …` | その値から出るのは、画面を離れたときの `leave to` だけで、画面を表示しているあいだは変わらない。外側の値だけが `leave to` を持つ中の値にも出る。親の値にこの警告が出るときは、中の値には重ねて出さない |
| `"…" is created, but no operation changes or deletes it` | その `entity` のレコードを `create` する操作があって、消す操作も、作ったあとに変える操作も無い。意図どおりなら、`entity` の `{ }` に `@note` で理由を書く。その `entity` の `state` の値に「出る遷移が無い」の警告が出るときは、重ねて出さない |
| `"…" can stay "…", which is declared transient: …` | `transient` を書いた値のまま止まる経路がある。経路の最後の行の分岐で、値を戻す。止まってよいと人が決めたら、その値の `{ }` に `@note` で理由を書く |
| `"…" has no incoming transition into "…"` | その値に入る文が無い。`external` の書き忘れか、使わない値 |
| `no entry that screen "…" calls reads data item "…"` | 画面の操作から呼ぶ `entry` が、欄の値を条件で読まない。欄がテストデータとつながらず、値を入れる手順も出ない。読む条件を `values` に書くか、欄を消す |
| `value "…" … has no show` | 画面の値で、見えるものが決まっていない。値の中に2つ以上並べた `state` の値には出ない |
| `this when is unreachable` | 前の文のあとでは、その条件が成り立たない |
| `… has no describe, so the state's name appears as is` | `case` に出る値に `describe` が無い |
| `the steps from launching the app to scenario … could not be derived` | 起動から、その `scenario` のユースケースのトリガーへ至る手順が見つからない（探し尽くした）。その画面へ遷移する操作か、`case` が求める値に至る操作が無い。テスト仕様書には、トリガーの1行しか載らない |
| `scenario … never happens. it needs … when … starts, but … launches the app …` | 起動の操作から始まるシナリオが、`exit reset` の `entity` の初期値でない値を求めている。起動は終了のあとに起き、終了すると初期値に戻るので、そのシナリオは起きない。その分岐に `never` を書き、`case` を消す |
| `the steps … could not be derived within the search limit` | 手順を探したが、上限で打ち切った。導けないとは限らない。furumospecの誤りではないので、エージェントは、人に報告する。テスト仕様書には、ユースケースのトリガーの1行しか載らない |
| `… e2e test case(s) of scenario … are left out of the e2e test spec because the search for their steps stopped after … states` | E2Eテストのテストケースの手順を探したが、上限で打ち切ったので、E2Eテスト仕様書に載せていない。E2Eテストとして実行不可能とは限らない。エージェントは、人に報告する |
| `scenario "…" has a test case that is the same in every column … as one of scenario "…"` | 範囲ごとの仕様書（E2Eテスト、`system` ごと）のどれかで、2つの `scenario` のテストケースが、事前条件から事後条件まで同じ。その範囲には、2つを分けるものが無い。違いが見えるはずなら書き足す。同じテストでよいなら、`scenario` に `@note` で理由を書く |
| `usecase "…" has test cases that are the same in every column … as test cases of usecase "…"` | サーバーのテスト仕様書で、アプリの操作の `usecase` の行と、それを受ける `entry` の `usecase` の行が同じ。同じ範囲のテスト設計仕様書とテストデータにも、行があれば両方の節が並ぶ。両方を残すなら、`usecase` に `@note` で理由を書く |
| `in scenario "…", the reload after the trigger picks "…" for "…" and moves to screen "…" again, where the trigger was` | ユースケースのトリガーのあとの読み込み直しが、手順で読んだときと同じ結果を選んで、トリガーを受けた画面へまた移る。そのテストケースは終わらない。確かめる結果を、ユースケースの `case` に書く（`furumo guide usecase` の「戻った画面が読み込み直す結果を、`case` で決める」） |
| `scenario … has N test case(s) that no values reach: …` | テスト条件から見て、そのシナリオのテストケースの一部は実行不可能。並んだ条件が両立しない。テスト仕様書の事前条件に「実行不可能（…）」と出る。意図どおりでなければ、条件か `case` を直す |
| `item … of values … and item … of values … have the same name and the same source` | 2つの値のブロックに、同じ名前とデータソースの別の項目があり、同じ経路で両方を読む。同じ値なら、トップレベルに1つ書く（`furumo guide values`） |
| `the state transition graph from … has passed … node(s) and may not finish` | グラフが大きく、終わらないかもしれない。下の「グラフが終わらないとき」を読む |
| `… is declared at the top level, but no values block uses it` | どの値のブロックも使わない、トップレベルの宣言 |
| `rule … says nothing about …` | 2つの条件の関係が書かれていない。片方を満たせばもう片方も満たすなら、`requires` を書く（`furumo guide value-types`） |
| `could not decide …` | テスト条件の検査が、上限で解けなかった。通ったことにはしていない。エージェントは、人に報告する |
| `there are too many …, so … was skipped` | 1つのトリガーの中の組み合わせが多く、検査を省いた。文の前半が、どの上限に当たったかを言う（1つのトリガーの `state` の組み合わせ、1回の実行の経路、`given` を件に関連づける方法）。そのトリガーの `when` の条件で読む `state` の数か、`given` の数を見直す |
| `…, so the check of this when for gaps and overlaps was skipped` | `when` の漏れと重複を調べていない。条件を分けて書き直すか、調べていないことを人に報告する |
| `the never on the result … of … is not checked against values` | 呼び先の `entry` が `decision` のほかの呼び出しもするので、その `never` を値の条件で調べていない。人に報告する |

### 文の下に、経路が付く報告

furumoは、`state` の組み合わせをたどって見つけた報告（`invariant` が成り立たない、`never` に入る、`idempotent` が成り立たない、待っているあいだに遷移元が合わなくなる、出るエッジの無いノード）の下に、最初の状態からそこへ着く経路を、番号を付けて書く。

```
  one path from the initial state (other paths may lead there too):
    1. screen "S" becomes active
    2. "A.S.進む" runs, then waits for "記録.残す"
    3. while waiting for "記録.残す", "A.S.戻す" runs
    4. "記録.残す" returns result "残した" to "A.S.進む"
```

経路は、そこへ着く経路の1つ。最後の行で、報告したことが起きる。`while waiting for …, … runs` は、呼び出しを待っているあいだに、別のトリガーが起きたこと。`… returns result … to …` と `… returns fail … to …` は、待っていた呼び出しが、その名前の `result` か `fail` を返して、呼び出したトリガーが続きを読んだこと。エージェントは、この並びをfurumospecと突き合わせて、起きてはいけない並びなら、途中のトリガーの `when` か `move` を直す。

### グラフが終わらないとき

1つの状態遷移グラフが200万ノードを超えると、`check` は1回だけ知らせる。呼ぶ側の画面を書かないサーバーだけの仕様では、`entry` を、呼び先の応答を待つ形で探索するので、`entity` のレコードと `state` が多いと終わらないことがある。途中で止めると、診断は1件も出ない。

呼ぶ側の `system`（画面と、`entry` の `call`）を書くと、終わることがある。ネットショップの見本は、呼ぶ側を書いた全体は約20秒で終わり、サーバーの部分だけを書くと終わらない。

## 警告を意図どおりとして残す

警告をそのままにするかは、人が決める。人がそのままにすると決めたら、エージェントが、警告が指しているもの（`state` の値、`on`、`entry`、`screen`、`usecase` など）の `{ }` の中に、アノテーションで理由を書く。`furumo check` は、警告を消さずに、そのアノテーションを警告の行の下に添えて報告する。

```
server.furumospec:15: warning: "状況" has no outgoing transition from "予約済み"
  @note: 予約を取り消す操作を、まだ書いていない。予約済みのままで終わるのは、意図どおり
```

- 添えられるのは、そのブロックに直接書いたもの。入れ子のブロックの中のものは、添えられない。種類（`@note`、`@todo` など）は問わない
- 警告の数は減らない。アノテーションの付いていない警告が、人がまだ判断していないもの
- 次の警告には、添えられない。指しているものが、アノテーションを書けるブロックを持たないため
  - `there are … node(s) with no outgoing edge` と、`there are too many …` のうちグラフの検査を省いたもの。`state` の宣言を指す
  - `move` の文を指すもの（`the source value … cannot occur at this point`）
- `has no outgoing transition from` のような、値を指す警告には、その値の `{ }` に書いたものが添えられる
- `scenario` を指す警告には、`scenario 名前 { @note "…" }` のように、`scenario` のブロックに書いたものが添えられる

### `paths with … were not searched` は、その範囲の外を検査していない

```
system "サーバー": paths with more than 2 calls in progress at the same time, or more than 1 record of "注文", were not searched
```

状態のグラフの上限は2つ。同時に進む呼び出しの数（2）と、`entity` ごとのレコードの数（1つのトリガーが持つ `given` の数の最大）。上限に当たった `system` は、この行が出る。エラーでも警告でもなく、数に入らず、終了コードも変わらない。`@note` は付けられない。行が出たら、その範囲の外の経路は検査していない。

## `coverage`

`furumo coverage <furumospecのディレクトリ>` は、`usecase` のトリガーごとに、分岐の数と、`scenario` に入るもの、`untested` のもの、どちらでもないもの（`neither`）を出す。

```
usecase 会議室を予約する / from アプリ.予約の確認.予約ボタンを押す
  7 branch(es). 6 reach a scenario, 1 marked untested, 0 neither
```

- `neither` があると、その分岐を書いた箇所（呼び出しの文か、先頭の `when`）と、`neither` の分岐先の名前が出る。エージェントが `case` と `scenario` を足す。テストしないかは人に決めてもらい、人が決めたら `untested "理由"` を書く
- `scenario … N path(s) reach it` は、1つの `scenario` に複数の経路が入っていること。分けるかどうかを決める材料
- `paths that no scenario covers` が出ると、`leave to` を書いた値のまま別の画面から戻る経路か、`cancel` の文で止められる経路に、`scenario` も `untested` も無い。メッセージに、書く `case` と、書く場所の `from` が出る（`furumo guide paths`）。テストしないかは、人に決めてもらう
- `test conditions for the tests of "名前"` は、`values` のブロックのテスト条件から導いた、カバレッジアイテム（同値パーティション、境界値、デシジョンテーブルのルール）の数と、テストデータの行がカバーする数。`system` ごとのテスト（`views` の `-system`）で数え、E2Eテストのテストデータは数えない。カバーしないものは、furumospecの箇所ごとに1行出る

```
usecase カートを見て変える / from アプリ.カート.数を変える
  8 branch(es). 8 reach a scenario, 0 marked untested, 0 neither
  test conditions for the tests of "サーバー": 8 equivalence partition(s), 8 boundary value(s), 4 decision table rule(s). the test data covers 7, 6 and 4
  spec/values-cart.furumospec:13: untested under "アプリの数を変える欄は、1から上限までしか入れられない". not covered: equivalence partition EP8 "変更後の数量が0以下か、カートの上限数より大きい", boundary value(s) "変更後の数量が0"
  spec/values-cart.furumospec:14: untested over "アプリの数を変える欄は、1から上限までしか入れられない". not covered: boundary value(s) "変更後の数量がカートの上限数より1大きい"
  spec/values-cart.furumospec:21: infeasible by assume, so no test data has it: "明細が1件も無く、対象商品がカート内"
```

- `untested` の行は、人が決めたテスト対象外。`infeasible by assume` の行は、`assume` が除いた組み合わせ。起きないことを、人に確認してもらう。
- テストデータの行が無い同値パーティション（テスト設計仕様書のテストデータIDの例が「-」の行）は、理由ごとに出る。`untested` の経路が通る分岐先は、その `untested` の行に並ぶ。`never "理由", so no test data has it` は、`never` を書いた分岐先で、値の条件で起きないと解けたもの。`no test data meets equivalence partition` は、その条件を確かめるテストデータの行が無い。`scenario` を足すか、テストしないかを人に決めてもらう。`no test data sets the value for equivalence partition` は、テストケースが、その分岐で値を決めていない
- `decision "…" gives the same expected result and postcondition on every result, so no test can tell its results apart` は、その判断のどの結果でも、期待結果と事後条件が同じになること。人に報告し、違いを結果の名前か `after` に書くか、理由をアノテーションに書くかを決めてもらう
- `no integer values meet the boundary exactly` は、境界にちょうど当たる整数の組が無く、テストデータがいちばん近い値を使ったこと
- `the search for values stopped at its limit` が出ると、終了コードが1になる。そのテストケースのテストデータの行が欠けている。1つの条件で比べる項目を減らすか、条件を分ける
- `e2e test data that cannot be made after the steps before the trigger of the usecase` が出ると、終了コードが1になる。E2Eテストで、`setup` で行ったシナリオが `after` で値を変えたあとでは、その値（`no values make`）か、テストケースのどの値（`no values reach the test case`）も作れない。テストデータには、その行が無い。`setup` で指すシナリオか、`assume` と項目の範囲が、要件どおりかを人に確認する。`could not be decided` は、作れるかを調べられていない行で、行は出ない。`is not linked across the steps` が付けば、前の手順が変える集合を、手順のあいだでつなげない形である。通ったことにせず、人に報告する
- `operations that no scenario performs` が出ると、どの `scenario` の手順にも出てこない `actor` の操作がある。その操作をユースケースのトリガーにした `usecase` を書く
- 最後の節（「E2Eテストのカバレッジ」）は、E2Eテスト（アプリとサーバーの両方をテスト対象にするテスト）で実行するシナリオについての節。エラーではない
  - `e2e` の指定（`{ e2e }`）を付けたシナリオがカバーしない、`system` の境界をまたぐ呼び出しの文（`call`）と、外から呼ばれる `entry`（`entry`）が、行ごとに並ぶ。下の行に、それをユースケースのトリガーでカバーするシナリオが、3つまで添えられる
  - エージェントは、添えられたシナリオから、足すものを人に確認して、`{ e2e }` を書く。カバーしないと決めたものは、そのままでよい。どのシナリオでもカバーされない呼び出しは、別に並ぶ

## 状態遷移グラフの結果のキャッシュ

`check`、`coverage`、`views`、`drift` は、状態遷移グラフの検査の結果をキャッシュに保存し、次の実行で、元になるfurumospecとfurumoが同じなら使う。出力は、キャッシュを使わないときと同じになる。

- 保存先は、利用者のキャッシュのディレクトリの `furumo`。環境変数 `FURUMO_CACHE` で替えられる
- `FURUMO_CACHE=off` か、フラグ `-no-cache` で、キャッシュを使わない
- 5日使われていないファイルは、実行のついでに消える。`furumo cache clean` で全部消す
