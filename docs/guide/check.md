# check: 検査と `coverage` の出力を読む

## `check`

`furumo check <furumospecのディレクトリ>` は、furumospecを読み込んで検査する。報告は2種類。

- エラー: 規則に反しているもの。`ファイル:行: 文`。1つでもあれば、終了コードが1になる。エージェントが全部直す。直し方によって利用者に見える動きが変わるときは、直し方を人に選んでもらう
- 指摘: 規則には反していないが、人が見て判断するもの。`ファイル:行: note: 文`。良し悪しを、furumoは決めない。エージェントは、直すかそのままにするかを、人に確かめる

furumoは、最後の行に件数を出す。`no errors. 2 note(s). 4 file(s), 2 system(s), 3 screen(s), 3 usecase(s)`

よく出るエラーと、直し方。

| 文の始まり | 直し方 |
|---|---|
| `… needs not applied or maybe applied` / 逆の向き | `shape` の `fail` の `applied` の書き方（`furumo guide system`） |
| `call …() does not handle …`、`… the callee does not return this` | `call` の `when result` / `when fail` を、呼び出し先が返すものに合わせる（`furumo guide call`） |
| `… may be "…" at this point, which is not written as a source value` | `move` の遷移元が合わない。待つ間に、ほかのトリガーが変えた場合を含む。ほかの画面から呼ぶ `entry` も、ほかの利用者の端末から、待つ間にいつでも起きるものとして調べる。待つ前に別の値へ移すか、遷移元に値を足す。結果を受け取ったあとで `entity` の値を見直すなら、`when` を足す。起きない組み合わせなら、理由を `never` に書く（`furumo guide when`） |
| `this when matches the same combination as the when at line …` | `when` が重なっている。どちらかの条件を狭める |
| `no when matches this combination: …` | `when` の並びが、全部の組み合わせを受けるようにする。起きないなら `never` と理由 |
| `no path matches this case`、`no path reaches scenario …` | `case` の値が、その経路では起きない。`case` の並びを見直す（`furumo guide usecase`） |
| `… needs command or query after its name` | `entry` と `operation` の名前のあとに、`command`（変える）か `query`（読むだけ）を書く（`furumo guide system`） |
| `go to screen … must say push, replace, or reset` | 離れる画面を残すなら `go push`、無くすなら `go replace` と書く（`furumo guide go`） |
| `entity … needs exit keep or exit reset after its name` | アプリを閉じたあとに `state` が残るなら `exit keep`、初期値に戻るなら `exit reset` と書く（`furumo guide go`） |
| `… may be … when go push at … leaves the screen, while a call is waiting` | 待っている値のまま離れたあとの値を、その値に `leave to` で書く。書かないと人が決めたら `leave { untested "理由" }`（`furumo guide go`） |
| `call …() does not handle cancel` | ほかのトリガーの `cancel` で止められうる呼び出しに、`when cancel { … }` を書く（`furumo guide call`） |
| `usecase … is not in any group` | `group` を1つでも書いたら、全部の `usecase` をどれかの `group` に入れる（`furumo guide usecase`） |
| `e2e condition … is not about any end-to-end test case`、`no test case of setup … ends in a state that scenario … starts from` | `e2e` の中の条件か `setup` が、通しのテストケースに合わない。エラーの文に並ぶ値から、条件を書き直す（`furumo guide e2e`） |

よく出る指摘。

| 指摘 | 意味 |
|---|---|
| `"…" has no outgoing transition from "…"` | その値から変わる文が無い。終わりの値なら、そのままでよい |
| `"…" has no incoming transition into "…"` | その値に入る文が無い。`external` の書き忘れか、使わない値 |
| `value "…" … has no show` | 画面の値で、見えるものが決まっていない |
| `this when is unreachable` | 前の文のあとでは、その条件が成り立たない |
| `… has no describe, so the state's name appears as is` | `case` に出る値に `describe` が無い |
| `the steps from launching the app to scenario … could not be derived` | 起動から、その `scenario` の起点の操作へ至る手順が見つからない（探し尽くした）。その画面へ遷移する操作か、`case` が求める値に至る操作が無い。テスト仕様書には、起点の操作の1行しか載らない |
| `the steps … could not be derived within the search limit` | 手順を探したが、上限で打ち切った。導けないとは限らない。furumospecの誤りではないので、エージェントは、人に報告する。テスト仕様書には、起点の操作の1行しか載らない |
| `… e2e test case(s) of scenario … are left out of the e2e test spec because the search for their steps stopped after … states` | 通しのテストケースの手順を探したが、上限で打ち切ったので、通しの仕様書に載せていない。通して作れないとは限らない。エージェントは、人に報告する |
| `scenario "…" has a test case that is the same in every column … as one of scenario "…"` | 範囲ごとの仕様書（通し、`system` ごと）のどれかで、2つの `scenario` のテストケースが、事前条件から事後条件まで同じ。その範囲には、2つを分けるものが無い。違いが見えるはずなら書き足す。同じテストでよいなら、`scenario` に `@note` で理由を書く |
| `there are too many …, so … was skipped` | 1つのトリガーの中の組み合わせが多く、検査を省いた。文の前半が、どの上限に当たったかを言う（1つのトリガーの `state` の組み合わせ、1回の実行の経路、`given` を件に関連づける方法）。そのトリガーの `when` の条件で読む `state` の数か、`given` の数を見直す |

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

## 指摘を意図どおりとして残す

指摘をそのままにするかは、人が決める。人がそのままにすると決めたら、エージェントが、指摘が指しているもの（`state` の値、`on`、`entry`、`screen`、`usecase` など）の `{ }` の中に、アノテーションで理由を書く。`furumo check` は、指摘を消さずに、そのアノテーションを指摘の行の下に添えて報告する。

```
server.furumospec:15: note: "状況" has no outgoing transition from "予約済み"
  @note: 予約を取り消す操作を、まだ書いていない。予約済みのままで終わるのは、意図どおり
```

- 添えられるのは、そのブロックに直接書いたもの。入れ子のブロックの中のものは、添えられない。種類（`@note`、`@todo` など）は問わない
- 指摘の数は減らない。アノテーションの付いていない指摘が、人がまだ判断していないもの
- 次の指摘には、添えられない。指しているものが、アノテーションを書けるブロックを持たないため
  - `there are … node(s) with no outgoing edge` と、`there are too many …` のうちグラフの検査を省いたもの。`state` の宣言を指す
  - `move` の文を指すもの（`the source value … cannot occur at this point`）
- `has no outgoing transition from` のような、値を指す指摘には、その値の `{ }` に書いたものが添えられる
- `scenario` を指す指摘には、`scenario 名前 { @note "…" }` のように、`scenario` のブロックに書いたものが添えられる

## `coverage`

`furumo coverage <furumospecのディレクトリ>` は、`usecase` の起点ごとに、分岐の数と、`scenario` に入るもの、`untested` のもの、どちらでもないもの（`neither`）を出す。

```
usecase 送る / from アプリ.送信.送る
  6 branch(es). 5 reach a scenario, 1 marked untested, 0 neither
```

- `neither` があると、その分岐を書いた箇所（呼び出しの文か、先頭の `when`）と、`neither` の分岐先の名前が出る。エージェントが `case` と `scenario` を足す。テストしないかは人に決めてもらい、人が決めたら `untested "理由"` を書く
- `scenario … N path(s) reach it` は、1つの `scenario` に複数の経路が入っていること。分けるかどうかを決める材料
- `paths that no scenario covers` が出ると、`leave to` を書いた値のまま離れて戻る経路か、`cancel` の文で止められる経路に、`scenario` も `untested` も無い。メッセージに、書く `case` と、書く場所の `from` が出る（`furumo guide paths`）。テストしないかは、人に決めてもらう
- `operations that no scenario performs` が出ると、どの `scenario` の手順にも出てこない `actor` の操作がある。その操作を起点にした `usecase` を書く
- 最後の節（`e2e: …`）は、通しのテスト（アプリとサーバーを通して動かすテスト）で通すシナリオについての催促。エラーではない
  - 印（`{ e2e }`）を付けたシナリオが通らない、`system` の境界をまたぐ呼び出しの文（`call`）と、外から呼ばれる `entry`（`entry`）が、行ごとに並ぶ。下の行に、それを起点の操作で通すシナリオが、3つまで添えられる
  - エージェントは、添えられたシナリオから、足すものを人に確かめて、`{ e2e }` を書く。通さないと決めたものは、そのままでよい。どのシナリオでも通らない呼び出しは、別に並ぶ
