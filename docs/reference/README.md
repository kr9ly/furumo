# furumo reference

furumospecの構文を引くためのページ。構文ごとに、書ける場所と、形と、意味を1行で書く。furumospecがすでにあるリポジトリで、書き足すときと直すときに使う。書き方の例は、リポジトリのfurumospecを見る。

- 作業の順番と、人に確認することは、`furumo guide` の最初のページにある
- furumospecが1つも無いときは、このページではなく、`furumo guide` の話題のページを読む。各節の見出しの話題が、そのページにあたる。エラーと警告の読み方は `furumo guide check`、マーカーは `furumo guide marker`

## 書ける場所

`on`、`do`、`entry` を、まとめてトリガーと呼ぶ。表の「書ける場所」の列は、次のブロックの名前で書く。アノテーション（`@note` など）は、どのブロックにも書ける。

| 場所 | ブロック |
|---|---|
| トップレベル | ファイルの直下 |
| `shape` | `shape` の `{ }` |
| `system` | `system` の `{ }` の直下 |
| `system`の`fail` | `system` の直下の `fail` の `{ }` |
| `entity` | `entity` と `many` の `{ }` |
| 値 | `state` の値の `{ }` |
| 関連端 | `references` の `{ }` |
| `screen` | `screen` の `{ }` の直下 |
| `operation` | `operation` の `{ }` |
| `decision` | `decision` の `{ }` |
| 結果 | `operation` の中の `result` と `fail` の `{ }` |
| `policy` | `policy` の定義の `{ }` |
| 本体 | `entry`、`on`、`do`、`process` の `{ }` と、その中の `when`、`call`、`tx` の `{ }` |
| `group` | `group` の `{ }` |
| `usecase` | `usecase`、`from`、`case` の `{ }` |
| `scenario` | `scenario` の `{ }` |
| `e2e` | `scenario` の中の `e2e` の `{ }` |
| `setup` | `scenario` と `e2e` の中の `setup` の `{ }` |
| `values` | `values` の `{ }` の直下 |
| `item` | `item` の `{ }` |
| `rule` | `rule` の `{ }` |
| `bound` | `bound` の `{ }` |
| `range` | `range` の `{ }` |
| 列挙の値 | `item` の列挙の値の `{ }` |

## 構文

形の中の日本語は、書く側が決める名前か文。`…` は、続きを書く箇所。
### `files`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `describe` | `system`、`screen`、`operation`、`decision`、値、本体、`group`、`values`、`item`、`rule`、`bound`、`range`、列挙の値 | `describe "…"` | 仕様書を読む人に向けた説明。無ければ名前が仕様書に出る。本体では、`entry`、`on`、`do`、`process` の先頭の階層にだけ書ける。`when`、`call`、`tx` の中には書けない |

### `system`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `actor` | トップレベル | `actor 名前` | 操作を起こす人。人でないもの（決済、データベース、端末）は `system` にする |
| `shape` | トップレベル | `shape 名前 { fail … }` | `system` を呼び出すときに起きうる `fail` の並び。空でもよい |
| `fail` | `shape` | `fail 名前`、`fail 名前 not applied`、`fail 名前 maybe applied` | その `shape` の `system` のどれかに、`move` を持つ `entry` か `operation`、または `command` の `operation` があれば、全部の `fail` に `not applied` か `maybe applied` を書く。無ければ書かない。`entry` が自分で変更したあとに `not applied` の `fail` を返すとエラー |
| `system` | トップレベル | `system 名前 as shape名 { … }` | 1つのシステム。`as` は省けない。同じ名前のブロックを複数のファイルに書くと1つにまとまり、`as` は全部に同じものを書く |
| `fail` | `system` | `fail 名前 { never "理由" }` | `shape` の `fail` のうち、この `system` では起きないもの。黙って省けない |
| `never` | `system`の`fail` | `never "理由"` | 上の `fail` が起きない理由 |
| `entry` | `system` | `entry 名前 query by 発生元 { … }`、`entry 名前 command(引数: entity) by 発生元 idempotent { … }` | 外から呼び出される、自分たちの処理。本体まで書く。名前のすぐあとに `command`（データを変える。`state` として書いていないデータでもよい）か `query`（読むだけ）を必ず書く。`query` には `move`、`command` の呼び出し、`idempotent` を書けない。全部の経路を `result` か `fail` で終える。`by` は `actor` か `system`。引数は呼び出す側が渡す1件で、`given` は呼び出す側が渡さない（`given` の行）。`idempotent` は「2回受けても、1回受けたときに到達できる状態のどれかになる」という主張で、furumoが検査する |
| `operation` | `system` | `operation 名前 command { result … }`、`operation 名前 query(引数: entity) { … }` | 本体を書かない呼び出し先。返しうる `result` と `fail` だけを並べる。名前のすぐあとに `command`（呼び出すと相手の中の何かが変わる）か `query`（読むだけ）を必ず書く。`command` の呼び出しは、テスト仕様書の事後条件に「…の『…』を呼び出してある」と載る。`query` の `result` に `move` は書けない。引数が無ければ `( )` を書かない |
| `result`、`fail` | `operation`、`decision` | `result 名前`、`result 名前 { move … }`、`fail 名前` | `operation` が返すもの。`{ }` には、その結果のときに呼び出し先で起きる変化を書く。変化が無ければ `{ }` を書かない。`decision` の中では、選ぶ結果の名前だけを書き、`{ }` は書かない |
| `decision` | `system` | `decision 名前() { describe "…" result … fail … }` | 自分の `system` の中の判断。中に手順を書かず、選ぶ結果の `result` と `fail` だけを並べる（2つ以上）。どの結果になるかは、`values` のブロックの条件が決める。`( )` は必ず書き、引数は書けない。同じ `system` の `entry`、`process`、画面の `on` と `do` から `call 名前() { when result … }` で呼び、全部の結果を受ける。待つ呼び出しではないので、`when cancel` と `policy` は書けない。手順を書くなら `process` |

### `state`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `entity` | `system` | `entity 名前 { state … }`、`entity 名前 exit keep { … }`、`entity 名前 exit reset { … }` | `state` を持つもの。`state` を変えられるのは、それを書いた `system` の中だけ。`go exit` か起動の操作（`system` の直下の `on` で、`go replace` か `go reset` で画面を作るもの）がある `system` では、`state` を持つ `entity` に、アプリが終了したあとに `state` が残るか（`exit keep`）、初期値に戻るか（`exit reset`）を必ず書く。アプリは、どの状態からでも終了しうる。画面を持たない `system` の `entity` には書けない |
| `state` | `entity`、値、`screen` | `state 名前: 値 \| 値 { … } \| 値` | 同時に1つの値を取る。1つのブロックに、いくつでも並べてよく、並べた `state` は全部が同時にある（`screen` でも `entity` でも同じ）。名前は省けない。最初の値が初期値。値の `{ }` の中の `state` は、その値の間だけ存在する。`system` の直下には書けない |
| `many` | `entity` | `many 名前 { state … }` | 同じ種類の子を複数持つ。件数は持たない。最初は1件も無い |
| `references` | `entity` | `references 名前: 種類 [多重度] "…"`、`references 名前: 種類 [多重度] inverse もとの名前 "…"`、`references 名前: 種類 [多重度] subsets 関連端 "…"`、`references 名前: 種類 [0..1] "…" { external "理由" }`、`references 名前: 種類 [*] "…" { external "理由" }` | ほかのレコード（同じ種類を含む）を指す関連端。多重度は `1`、`0..1`、`*`。`inverse` は逆方向の名前で、値はもとの方向から決まる。`given 名前: 名前.関連端` で、たどった先のレコードに結ぶ。指す先が無いことは `null`（`move 会員.統合先: null to 統合先`、`when 会員.統合先 is null`）。多重度 `1` は読む時点で必ず指している、という宣言で、`null` は最初に結ぶ `move` の遷移元にだけ書ける。逆方向は変えられない。`subsets` は、同じレコードの `[*]` の関連端が指すレコードしか指さない、という宣言。|
| `unique` | `entity` | `unique 名前, 名前` | 並べた関連端と項目の値の組が同じレコードは2つ無い、という宣言。名前は、その `entity` の関連端（`inverse` と多重度 `*` を除く）か、その `entity` をデータソースにする項目。複数書ける。並べた関連端を `move` で付け替える前にも、付け替えたあとの組の `given` が `null` であることを確かめる |
| `external` | `entity`、値、関連端 | `external "理由"` | `entity` に書くと、そのレコードはfurumospecの外で作られうる。`given` で受け取る `entity` は、`create` で作るか、`external` を `entity` か `state` の値に書く。どちらも無ければエラー。その `entity` の `[0..1]` か `[*]` の関連端に書くと、外で作られるレコードは、その関連端が何かを指していることがある。書かない関連端は、指す先が無い状態（`[*]` は0件）で始まる。`[1]` と逆方向の関連端には書けない。値に書くと、furumospecに書いていない処理で、いつでもその値になりうる。`many` の最初の値に書くと、子ができることを表す |
| `transient` | 値 | `transient` | 止まっていてはいけない値。その値のまま、furumospecに書いた処理（待っている呼び出し、`do`、呼び出し先があとで実行する処理、`external`）のどれもその値から出さない状態になりうれば、警告。利用者の操作と、呼び出し元がfurumospecの中に無い `entry` は数えない。その値から出る遷移が無ければエラー。1つの値に1回だけ書け、理由は書かない |
| `given` | `screen`、本体、`scenario`、`e2e`、`setup` | `given 名前: entity "説明"`、`given 名前: entity [0..1] "説明"`、`given 名前: system.entity "説明"`、`given 名前: entity [*] { 条件 }`、`given 名前: entity [0..1] "説明" { 名前 is 名前 and … }`、`given 名前 is setup名.名前` | トリガーに登場する `entity` の1件に名前を付ける。`0..1` は、無いかもしれないレコードで、読む前に `名前 is null` で分ける。`{ … }` は、一意の組（`unique`）の名前を全部並べて、1件を選ぶ。関連端の右側は先に書いた `given`、項目の右側は値の項目か定数。組を持つレコードは、`create` の前にこの形で無いことを確かめる。呼び出す側は渡さない。渡すときは、`entry` と `process` の引数にする。1本の経路で呼ぶ `entry` どうしは、名前が同じなら同じレコード（呼び出し元に同じ名前があるときと、同じ `entry` の2回目は別）。条件で選ぶ、関係で決める、集合の `given` は、説明を省ける（仕様書の主語を、条件か関係から作る）。ほかは省けない。`screen` の直下に書くと、その画面の全部のトリガーで使える。同じ `entity` に2つ書くと、同じレコードの場合と別のレコードの場合を、どちらも探索する。`scenario`、`e2e`、`setup` の中の `given 名前 is setup名.名前` は、あとの `given` が前の `setup` のレコードであることを書く（`setup` の行） |
| `leave` | 値 | `leave to 値`、`leave to 外側のstate: 値` | 画面の `state` の値に書く。その値のまま `go push` で画面を離れるか、入れ子の画面が隠れると、`state` はその値になり、戻ったときにもその値になっている。戻る先は同じ `state` の値で、その値に `leave to` は書けない。`state` の名前を付けると、値を囲む `state` の値へ移り、中の `state` は無くなる（親の値にも `leave to` があればエラー）。無い値は、離れたときのまま残る。`entity` の `state` には書けない。呼び出しを待っているあいだの値のまま `go push` で離れられるか、隠れうるのに無いと、エラー（画面を離れると、待っている呼び出しは止まるため） |
| `invariant` | `screen`、本体 | `invariant 条件 implies 条件` | トリガーが終わった時点で成り立つべき関係。本体では、`entry`、`on`、`do` の先頭の階層にだけ書ける。`when`、`call`、`tx` の中と、`process` には書けない |

### `when`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `when` | 本体 | `when 条件 { … }` | 条件の分岐。続けて並べた `when` が1つの分岐で、重ならず、全部の組み合わせを受けること。読み終えたら分岐の次の文へ進む。進むだけなら `{ }` |
| `never` | 本体 | `never "理由"` | その組み合わせが起きないこと。同じブロックには、アノテーションしか書けない。`move` や呼び出しのあとに着くとエラー |
| `move` | 本体、結果 | `move 名前: 元 \| 元 to 先`、`move all 名前: 元 to 先`、`move all 集合.名前: 元 to 先`、`move all 名前.関連端.state名: 元 to 先`、`move 名前: 元 to 先 { 中の名前 = 値 }`、`move 名前: 元 to 先 { 中 = 値 { 中の中 = 値 } }`、`move 名前: 元 { 中の名前 is 値 } to 先` | `state` の遷移。遷移元は省けない。遷移元に遷移先と同じ値を並べてよい。`many` は `move all`。集合の `given` は、`state` か `[1]` と `[0..1]` の関連端を `move all` で変える（`{ }` は書けない）。多重度 `*` の関連端の先の `state` も `move all`。関連端の遷移元の `others` は、並べたもののほかのどれでも。`{ }` で、中に `state` を持つ値の、中の値を決める。中の中も、定義と同じ入れ子で決める。書かなければ初期値。値が変わらない `move` では、書かなかった中の値はそのまま残る。値の中の兄弟の `state` を1つの文で変えるときは、親を同じ値に移して中を書く。遷移元の値の `{ }` は条件で、中がその値のときだけ、その遷移元から移る（`is`、値は `\|` で並べる） |
| `create`、`delete` | 本体 | `create 名前: entity "説明" { state = 値; 関連端 = 名前 }`、`create 名前 { … }`、`create 名前: entity [*] from 集合 "説明" { 関連端 = 集合.関連端 }`、`delete 名前`、`delete all 集合`、`delete all 名前.関連端` | レコードを作る、消す。`create 名前 { … }` は、受け取った `0..1` の `given` の名前で、`名前 is null` の分岐で作る（ほかの `system` を待ったら、確かめ直す）。`[*] from` は、`[*]` の `given` の1件ごとに1件作る（作った集合の `any`、`all`、`none` は書けない）。作るレコードは事前条件に出ない。`delete all` は、集合の全部か、逆方向の `[*]` の関連端の先の全部を消す。多対多は `remove`。集合は、自分の `system` のレコードだけ |
| `add`、`remove` | 本体、結果 | `add 1件 to 名前.関連端`、`remove 1件 from 名前.関連端` | 多重度 `*` のもとの方向の関連端に、1件を足すか外す。1件は、指す先と同じ種類の `given`。変える前の値は書かない。`add` の前は含まず、`remove` の前は含む。そうでない経路は、`move` の遷移元と同じ検査の対象。値の条件は変える前と後の両方で読める（読める形は `furumo guide value-records`） |

### `call`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `call` | 本体 | `call system.名前(引数) { … }`、`call process名() { … }`、`call 名前 { … }`、`call self` | 呼び出して、結果を待つ。`( )` の無い形は、その場に処理を書く。`call self` は、囲む `process` を最初から再実行する。`process` の最後の文にだけ書ける |
| `when` | 本体、`policy` | `when result 名前 { … }`、`when fail 名前 { … }`、`when cancel { … }` | `call` の `{ }` の中で、結果を受け取る。`when cancel` は、ほかのトリガーの `cancel` の文でキャンセルされたときに読み、中には `move`、`show`、`when`、`never` だけを書ける。キャンセルされうるほかの `system` への `call` に無ければエラー。画面を離れて止まったときには読まない（`leave to`）。`entry` と `system` の直下の `process` には書けない。呼び出し先の `result` と `fail` と、その `shape` の `fail` を全部受ける。`when fail` があれば、成功にも `when result` を書く。`fail` が無く `result` が1つ以下なら、`call` に `{ }` を書かなくてよい。`result` と `fail` の文を書かない本体では、`when fail` のブロックを読み終えると、トリガーが終わる |
| `result`、`fail` | 本体 | `result 名前`、`fail 名前` | 経路を終える。後ろに文を書けない。`entry` と `system` の直下の `process` は、全部の経路をこれで終える。画面の `on`、`do`、`process` と、`system` の直下の `on`、`do` には書かない |
| `policy` | `system`、`screen` | `policy 名前 { when fail … }` | よくある `fail` の受け取り方に名前を付ける。中は `when fail` だけ |
| `policy` | 本体 | `policy 名前` | `call` の `{ }` の中に書き、定義の `when fail` をそこに書いたものとして扱う。同じ `fail` を、じかに書いた `when` でも受けるとエラー |
| `process` | `system`、`screen` | `process 名前() { … }`、`process 名前(引数: entity) { … }` | 複数のトリガーが使う処理。引数が無くても `()` を書く。`screen` の中の `process` は、その画面の `state` を使え、`result` と `fail` を書かない |
| `send` | 本体 | `send system.名前(引数)` | 送るだけで、結果を待たない。`{ }` を書かない。送った先の `fail` は、送った側に影響しない |
| `tx` | 本体 | `tx { … }` | トランザクションの範囲。中で `fail` になると、中の遷移は起きなかったことになる |
| `cancel` | 本体 | `cancel トリガー名`、`cancel all` | 呼び出しを待っているトリガーをキャンセルする。`all` は、その `system` の画面とトリガーの全部で、`entry` は含まない。キャンセルされた呼び出しの `when cancel` は、キャンセルしたトリガーが終わったあとに読む。呼び出し先の `entry` は、キャンセルしても、残りの処理を最後まで実行したものとして読む。トリガーは、`cancel` を書いた画面と親の画面、中の画面、`system` の直下、ほかの画面の順に探し、2つ以上の画面にあって決まらなければエラー。`entry` と `system` の直下の `process` には書けない |

### `screen`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `screen` | `system`、値 | `screen 名前 { … }`、`screen 名前(引数: entity) { … }`、`screen 名前` | 画面。値の `{ }` の中に書くと、その値の間だけ表示される入れ子の画面。値の中に名前だけ書くと、`system` の直下に定義した画面をそこで参照する（参照は1箇所だけ） |
| `on` | `system`、`screen` | `on 出来事 by 発生元 { … }` | 外から起こされる操作。ボタンとタブは、押すものを名前にする（`戻るボタンを押す`、`おすすめタブを押す`）。ボタンの名前は、`show`、`describe`、`never` の文でも同じにする。ボタンでない操作は、その操作を名前にする（`商品を選ぶ`、`下までスクロールする`）。全部の値で起きうるので、起きない値は `never`、受けて何もしない値は `ignore`。`system` の直下の `on` は、どの画面からでも起きる。アプリの起動はここに書く |
| `do` | `system`、`screen` | `do すること while 条件 { … }` | 条件が成り立つ間、いつでも起きうる、自分で始める処理。表示されたときにすることは、初期値を条件にし、最初の文でその値から移す。`from` には書けない |
| `show` | 値、`screen`、本体 | `show "…"` | 利用者に見えるもの。値の中は、その値の間。値の中に2つ以上並べた `state` の値は、`show` を省いてよく、入ると、ほかの `state` のいまの値の `show` が期待結果に出る。`screen` の直下は、表示されている間ずっと。本体の中は、その時点で1回だけ。見えることを述べる文で書く。`entry` と `system` の直下の `process` には書けない |
| `ignore` | 本体 | `ignore` | 受けて何もしないことの明示。押せないボタンを押しても何も起きない場合。`entry` と `system` の直下の `process` には書けない |
| `input` | `screen` | `input データ項目 "欄の名前"`、`input データ項目 "欄の名前" keep` | 画面の入力欄。データ項目は `values` の `item` で、`by` に、画面の `system` か画面の操作の `by` を書いたもの（2つのブロックに同じ名前があれば `ブロック.項目`）。`keep` は、画面を開いているあいだ入れた値が残ること（隠れて戻ったときと、同じ画面にとどまったとき）。`keep` が無ければ、あとの手順で値が残っているとは読まない |
| `fresh` | 本体 | `fresh given名` | 画面かトリガーの `given` を、まだ何もしていない別のレコード（`state` が全部初期値）に付け替える。サーバーのレコードは、この文では作られない。同じ文の並びの残りと、そこから呼ぶ `process` と `entry` が、別のレコードを読む |

### `go`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `go` | 本体 | `go push 画面`、`go replace 画面(引数)`、`go reset 画面`、`go 入れ子の画面`、`go back`、`go back 画面`、`go exit` | 画面の遷移。遷移先の `state` は初期値になる。`push` は離れた画面を残し、`go back` でそこへ戻れる。戻った画面の `state` は離れたときの値のまま（値に `leave to` があれば、その先の値）。`replace` は離れた画面だけを無くし、その下に積んだ画面は残る。`go back` は無くした画面の1つ下へ戻る。`reset` は積んだ画面を全部無くしてから積む。トップレベルの画面へ行く `go` には、`push`、`replace`、`reset` のどれかを必ず書く。アプリの起動は `replace`。同じトップレベルの画面の中の入れ子の画面へは、どれも書かずに `go 入れ子の画面` と書き、親の `state` をその値へ移す。入れ子の画面は、親が別の値になると隠れ、`state` は残る（値に `leave to` があれば、その先の値）。親がその値に戻ると、残した値から始まる。初めて表示されるときは初期値。`back` は前の画面に戻る。`go back 画面` は、下にあるその画面まで、上の画面を全部閉じる。戻る先が1度も無い `go back` と `go back 画面` はエラー。`exit` はアプリを終える。画面を離れるか、入れ子の画面が隠れると、その画面のトリガーが待っている呼び出しは止まる。呼び出し先の `entry` は、残りの処理を最後まで実行したものとして読む。`entry` と `system` の直下の `process` には書けない |
| `leave` | `system` | `leave { untested "理由" }` | 画面を離れたときの `state`（`leave to`）を、このfurumospecでは書かないと、人が決めたこと。書けば、`leave to` の書き落としを報告しない。画面を持つ `system` にだけ、1回書ける |

### `usecase`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `group` | トップレベル | `group 名前 { … }` | `usecase` のまとまり。テスト仕様書とシーケンス図を、`group` ごとのファイルに分ける。中には `describe` と `usecase` を書く。1つでも書いたら、全部の `usecase` をどれかの `group` に入れる。同じ名前の `group` は1つにまとまり、`describe` はどれか1つに書く。入れ子にはできない。仕様書の目次の並びは、ファイルの名前の順に読んで、最初に現れた順 |
| `usecase` | トップレベル、`group` | `usecase 名前 by actor { … }`、`usecase 名前 { … }` | 利用者の目的の単位。`by` の `actor` が、仕様書で `show` を見る人になる。`by` は省いてよい。`actor` は人だけ。サーバーだけを書くときは、呼び出す側（アプリ）を外部システムとして書き、`entry` の `by` に書く |
| `from` | `usecase` | `from トリガー`、`from トリガー { … }` | ユースケースのトリガー。`actor` の `on`、`system` が起こす `on`（時計、通知）、`entry`。`do` は書けない。1つなら、あとに `case` と `scenario` を並べてよい。複数なら、全部をブロックにする。`from` の中に `from` は書けない |
| `case` | `usecase`、`e2e` | `case 名前 is 値 { … }`、`case 呼び出し is 結果名 { … }`、`case any 名前 is 値 { }`、`case 前 is 後 { }`、`case 呼び出し is cancel by トリガー { … }`、`case 画面.state is 値 by トリガー { … }`、`case leave rest { untested "…" }` | 経路の分岐で、どの値の場合か。条件は、経路の中の `when` の `state`、関連端とレコードの有無（`会員.統合先 is null`、`所 is not null`、`any 会員.グループ is 先`）か、結果を受け取る `call`（`system.名前`、`process` は名前だけ、`decision` は `system.名前`）。`call` の値には、`result` か `fail` の名前を書く。同じ条件の `case` の並びが1つの分岐。`case` に無い分岐先は、どの `scenario` にも入らない。並びが聞く分岐を通らない経路は、並びを素通りして次の文へ進む。`case 呼び出し is cancel` は、`cancel` の文で止められた経路。`case 画面.state is 値` は、`go back` で戻る操作の `from` に書き、戻る先の画面が離れたときにその値だった経路。キャンセルする操作か離れる操作が2つ以上あれば、`by` で1つを決める（`system.画面.トリガー` の形で書く）。`case leave rest` は、同じ位置の別の画面から戻る経路の `case` が取らない、`leave to` のある値で戻る経路の全部。中には `untested` だけを書く。`leave to` の無い値で戻る経路は、別の画面から戻る経路の `case` に入らず、あとの文へ進む。`e2e` の中では `case entity名.state is 値`、`case given名 is null`、`case given名 is not null`、`case system名.operation is 結果名` と、ブロック無しで書き、E2Eテスト仕様書に残すテストケースの条件になる（事前条件のデータの値と、外部システムが返す結果。全部が成り立つものだけを残す） |
| `scenario` | `usecase` | `scenario 名前`、`scenario 名前 { … }` | ここまでの場合の名前。テスト1つにあたる。`{ }` には `manual`、`e2e`、`setup`、`meanwhile`、`given … is …`、`new` と、アノテーションだけを書く。書くものが無ければ `{ }` を書かない |
| `untested` | `usecase` | `untested "理由"` | ここまでの場合をテストしないと、人が決めたこと |
| `manual` | `scenario` | `manual "理由"` | 人が手で実施すると決めたテスト。1つまで |
| `e2e` | `scenario` | `e2e`、`e2e { … }` | E2Eテスト（`-system` なし）で実行するシナリオに選ぶ。`{ }` には `setup`、`case`、`given … is …`、`new` とアノテーションを書け、どれもE2Eテスト仕様書にだけ効く。アノテーションだけの `e2e { … }` は、ブロック無しの `e2e` と同じ。ブロックは並べられ、ブロックどうしは「または」（ブロック無しの `e2e` とは並べない）。`e2e` の指定の無いシナリオは、E2Eテスト仕様書に載らない。候補は `furumo coverage` が出す |

### `values`

`values` のブロック。どの値のとき、どの分岐（`when` の分岐と、呼び出しの結果の分岐）に入るかを書く。`furumo` は、分岐点ごとに、分岐先の条件の漏れと重なり、例の値、入れる値の範囲外の値を調べる。シナリオごとに、通れる値があるか、`after` の値が範囲に収まるかも調べる。`matches` と `text` の比較は、正規表現から自動機械を作って解く。`owner` は、まだ調べない（使うと `check` が警告で知らせる）。1つの分岐点の分岐先は、1つのブロックにだけ書く。ブロックの中の項目はそのブロックだけのもので、2つのブロックが使う項目と `bound` は、トップレベルに書く。書き方は `furumo guide values`、`value-types`、`value-records`。

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `values` | トップレベル | `values 名前 { … }` | テスト条件を書くブロック。中に、`describe`、`item`、`bound`、`range`、`rule`、`assume`、条件の行（下の「テスト条件」）、`priority`、`after` を書く |
| `item` | トップレベル、`values`、`item` | `item 名前: 型 of 持つもの, … { example 値 }`、`item 名前: 型 by 入れる人` | 項目。型は `int 下..上`、`int 下..`、`text 下..上`（文字の数）、`month`、`date`、`time minute`、`datetime second`、列挙 `値 \| 値`、順序のある列挙 `値 < 値`、一覧 `many 下..上 { item … }`。データソースは、`of` に `system.entity`（複数なら組の値）、呼び出し、`environment`、`by` に入れる人。`many` の中の `item` はデータソースを書かない。列挙の値の `{ }` に `describe` を書くと、テスト仕様書の条件の文がそれになる |
| `bound` | トップレベル、`values` | `bound 名前: 型 of 持つもの { example 値 }` | 値の分からない境界。持つものは、`item` と同じ書き方か、`system` だけ（その `system` の設定）。比べる式と、項目の範囲の端に書ける。例が無ければ、テストデータは、ほかの項目を境界からの差で書く |
| `range` | トップレベル、`values` | `range 名前: 下 .. 上`、`range 名前: 下 ..< 上` | 範囲。`..` は両端を含み、`..<` は上の端を含まない |
| `rule` | トップレベル、`values` | `rule 名前(引数: 型, …) { 式 }`、`rule 名前(引数: 型) { describe "…"; example 値; example not 値 }` | 名前を付けた条件。中身の式を書かなければ、中身の分からない条件。そのときは、値の条件が満たす側で読むなら `example`、満たさない側で読むなら `example not` が要る |
| `requires` | `rule` | `requires 名前(引数)` | 前提の条件。この条件を満たすなら、前提も満たす |
| `example` | `item`、`bound`、`rule` | `example 値`、`example count 数`、`example not 値` | `item` では代表値（`many` は `example count 数` で件数）。`bound` では境界の値の例。`rule` では満たす値と満たさない値 |
| `assume` | トップレベル、`values` | `assume 条件` | 項目のあいだの制約。書く側の仮定で、道具は検査しない。`entity.state is 値` も書ける（経路が読んだ値のもとで効く。値から分岐を決める条件の行には書けない）。`given名.関連端 is null`、`is not null`、`is given名` も書ける（`state` と同じに、経路が読んだときに効く。トップレベルだけ。条件の行には、どのブロックでも書ける） |
| `priority` | `values` | `priority 呼び出し: 分岐先, …`、`priority 呼び出し: external "理由"` | 1つの呼び出しの分岐先の条件が重なるときの順。`external` は、相手が順を決めること |
| `after` | `values` | `after 呼び出し is 結果 { 項目 to 式; 項目 is 定数 when 条件 }` | 結果に到達した直後の値と、結果に付く値。`is` の条件には `entity.state is 値` も書ける（経路が読んだ値で決める） |
| `owner` | `values` | `owner system.entity: 呼び出し` | その `entity` の持ち主を確かめる呼び出し |
| `untested`、`unique` | `item` | `untested 観点 "理由"`、`unique` | 型ごとの観点のうち、テストしないもの。整数は `min`、`max`、`under`、`over`。文字列は `min`、`max`（文字の数の端の文字列）、`under`、`over`、`empty`。一覧は `none`、`max`。月は `newyear`、日は `monthend`、`leapday`、`newyear`、時刻は `midnight`、日時は日と時刻の4つ。`under`、`over`、`empty` は入れる値だけ。日付と時刻の観点は、足し引きして比べる項目に付く。ほかの名前はエラー。`unique` は、同じ経路に出るその項目のどの2件も別の値だという指定で、エラーは生まない。重複したときのエラーは、操作の側に `fail` で書く |

### `paths`

| 構文 | 書ける場所 | 形 | 意味と規則 |
|---|---|---|---|
| `setup` | `scenario`、`e2e` | `setup シナリオ名`、`setup usecase名.シナリオ名`、`setup シナリオ名 as 名前 { given 統合元 is 一回目.統合先; new 統合先 }` | 手順の最初に、そのシナリオを行う。名前だけで書けるのは、その名前の `scenario` が全体で1つのときだけ。別の `usecase` にもあれば、`usecase名.シナリオ名` と書く。あとの `setup` と最後のシナリオの `given` は、前の `setup` の `given` と名前が同じなら同じレコード。名前が違い、同じ `entity` の `given` が前にあれば、`given 名前 is setup名.名前`（`setup` が1つなら `setup名.` を省ける）か `new 名前` を、あとの側（`setup` の `{ }`、最後のシナリオなら `scenario` か `e2e` の `{ }`）に書く。関係で決まる `given` には書かない |
| `new` | `scenario`、`e2e`、`setup` | `new 名前` | その `given` を、前の `setup` の `given` と別の、新しいレコードにする。名前が同じ `given` が前にあっても別になる。同じ `entity` の `given` が前に無ければ、エラー |
| `meanwhile` | `scenario` | `meanwhile シナリオ名 by other actor`、`meanwhile usecase名.シナリオ名 by other actor` | ユースケースのトリガーの直前に、同じ `actor` の別の人がそのシナリオを行う。`by` は省けない。指し方は `setup` と同じ |

## 名前と参照

- 名前を一意にする範囲は、次のとおり。ファイルをまたいでも同じ。ほかの範囲では、同じ名前を使ってよい（画面ごとに「表示」という `state` を付けてよい）
  - トップレベル: `actor`、`shape`。`system` と `group` は、同じ名前のブロックが1つにまとまる。`group` の名前は、`group` どうしでだけ区別する（`usecase` や `system` と同じ名前でよい）。`README` は使えない（全体の目次のファイルと重なる）
  - `usecase` の中: `scenario`（`from` と `case` のブロックの中も含む）。2つの場合を1つのテストにするなら、`case` の値を `|` で並べる
  - `system` の中: `entity`、`entry` と `operation`（名前を共有する）、`process` と `decision`（名前を共有する）、`policy`、`fail`、直下の `on` と `do`、`screen`（値の中の `screen` も含む）。`screen` は、直下の `on`、`do`、`process` と同じ名前にできない
  - `screen` の中: `on` と `do`、`process`、`policy`、`state`（値の中の `state` と、入れ子の画面の `state` も含む。親の画面の `state` と同じ名前にできない）
  - `entity` の中: `state`（値の中の `state` も含む。`many` の中は、`many` ごとに別の範囲）。`state` の中: 値
- 画面の `state` は、名前だけで参照する。入れ子の画面からは、親の `state` と `given` を名前だけで使える。親から子の `state` は使えない。`entity` の `state` は、`given` か引数の名前から `注文.状況`。値の中の `state` も `注文.発送`。`many` は `注文.明細.状態`
- ほかの `system` のものは、`system名.名前`。`call 決済.請求する()`、`send 通知.知らせる()`、`given 注文: データベース.注文 "…"`。自分の `system` の `process` は `call 名前()`。`process` と `policy` は、その画面、親の画面、`system` の直下の順に探す
- `from` のトリガーは、`system.画面.トリガー`、`system.on名`、`system.entry名`。入れ子の画面は `system.親.子.トリガー`
- 引数は、`given` か引数の名前を `,` で区切って渡す。`actor` と `system` に、同じ名前を付けられない。`given` と引数に、同じ名前を付けられない
- 次の語はキーワードなので、名前に使えない: `actor` `shape` `system` `usecase` `group` `entity` `entry` `operation` `screen` `process` `decision` `policy` `state` `many` `given` `invariant` `idempotent` `on` `do` `when` `never` `external` `transient` `move` `call` `send` `cancel` `result` `fail` `fresh` `tx` `show` `go` `ignore` `from` `case` `scenario` `untested` `manual` `e2e` `setup` `meanwhile` `new` `other` `by` `as` `while` `is` `to` `and` `or` `implies` `input` `none` `any` `all` `self` `back` `exit` `push` `replace` `reset` `keep` `leave` `not` `maybe` `applied` `command` `query` `describe` `references` `inverse` `subsets` `null` `add` `remove`
- キーワードと同じ名前は、バッククォートで囲めば使える（`` `item` ``）。囲みは名前に含まれない。仕様書とエラーの文には、名前だけが出る。マーカーは、囲んでも囲まなくても合う
- `values` のブロックの中と、トップレベルの `item`、`bound`、`range`、`rule`、`assume` の中でだけ、次の語も名前に使えない（ほかの場所では使える）: `values` `item` `bound` `range` `rule` `example` `assume` `priority` `after` `owner` `requires` `matches` `count` `in`

## 条件の式

- `名前 is 値`。同じ `state` の値は `名前 is 値 | 値`。`|` は `is` の右にだけ書ける。`and` と `or` でつなぐ。`and` のほうが強く結びつく。順序を変えるときは `( )`
- `many` と多重度 `*` の関連端は、先頭に `none`（1件も無い）、`any`（1件以上）、`all`（全部。0件でも成り立つ）を付ける。`none` と `any` は、右側を書かずに、空か1件以上あるかを言える（`none 注文.明細`）
- `given` どうしは `前 is 後`（同じレコード）、`前 is not 後`（別のレコード）。関連端は `会員.統合先 is 統合先`（そのレコードを指す）、`会員.統合先 is null`、`is not null`（多重度 `0..1`）
- `invariant` だけ、`条件 implies 条件` と書ける。比べるのは `is`。`=` は、`move` の `{ }` で中の値を決めるときだけ

## テスト条件

- 条件の行は `分岐 is 分岐先 when 条件`。分岐は `entity.state` か呼び出し（`decision` を含む）で、分岐先は値か `result` か `fail` の名前。値で決まらない分岐先は `分岐 is 分岐先 external "理由"`。`decision` は、全部の結果に条件を書き、`external` は書けない
- 比べる語は `is`、`is not`、`<`、`<=`、`>`、`>=`（順序の無い列挙は、項目どうしでも `is` と `is not`）。`[0..1]` の `given` の有無は `名前 is null`、`is not null`。両辺は、項目（`統合元.ポイント`、`キー.端末.番号` のように `given` の名前と関連端を付けられる）、`bound`、定数と、その計算（次の項）。日付と時刻には、単位を付けた定数だけを足し引きできる（`締め切り - 1 hour`）。単位は `second`、`minute`、`hour`、`day`、`month`。比べる語と `+`、`-`、`*`、`/`、`%` の前後には空白を入れる
- 整数の項目、一覧の件数、数は、計算できる。和と差（`借りている冊数 + 借りる冊数`）、定数倍（`2 * 回数`）、項目どうしの積（`単価 * 数`）、括弧、端数の扱いを書いた割り算（`floor(x / y)`、`ceil(…)`、`round(…)`。0.5は大きいほうへ）、余り（`x % y`）、一覧の合計（`sum 明細.金額`、`sum 明細.単価 * 明細.数`）。`*`、`/`、`%` が先。割る数は正の数か項目。項目で割る行は、その項目が同じ行の条件のもとで0になりうればエラー。比べる式の両辺と、`after` の `to` に書ける。範囲の端、例、`rule` の引数には書けない
- `項目 matches "正規表現"`（文字列の全体）、`項目 in 範囲`、`項目 not in 範囲`、`名前(項目, …)`（`rule`）、`not 条件`。一覧は `any 一覧.項目 > …`、`all …`、`count 一覧`
- 定数は `0`、`2027-01`、`2027-01-31`、`23:59`、`2027-01-31T23:59`、`"文字列"`

## テスト仕様書の種類

- テスト条件を書いた分岐は、テスト仕様書の事前条件が、呼び出しの結果の文からテスト条件の文になる。`furumo views test-data` は、テストケースごとに、テストで使う値の組を並べたテストデータを出す（`-system` と `group` の扱いは `scenario-tests` と同じ。その範囲のテストで準備する値が無ければ、何も出さない）。`furumo views test-design` は、`-system` を付けたときだけ、操作ごとの同値分割、境界値分析、デシジョンテーブルを並べたテスト設計仕様書を出す（`group` の扱いは `scenario-tests` と同じ）。`-since` か `-before` を付けると、`test-data` は、値かテスト条件が変わった行だけを、IDごとに並べる。`test-design` には、変更点だけの形が無い。`furumo coverage` は、テスト条件のある操作に、`system` ごとのテストの、同値パーティション、境界値、デシジョンテーブルのルールの数と、テストデータがカバーする数を出す。`furumo drift` は、テスト条件と `after` とテストデータが変わった項目（`decision`、呼び出し、`entry` の結果、`scenario`）を報告する
- `furumo views scenario-tests` は、`-system` が無ければE2Eテスト（外部システムが返す結果だけを準備し、`e2e` の指定を付けたシナリオの経路を全部載せる。外部システムでない `system` から呼ばれる `entry` の `usecase` は載せない）。`-system` があれば、その `system` だけのテスト（テスト対象外の `system` が返す結果を準備する）

## 文の区切り、コメント、アノテーション

- 文は、改行か `;` で終わる。`}` で終わった文のあとは、区切りが無くてもよい。インデントに意味は無い。`//` から行の終わりまでは、コメント。仕様書に残したいことは、アノテーションに書く。文字列は `"` で囲む。途中で改行でき、2行目からの行頭の空白は取り除かれる。`"` は `\"` と書く
- アノテーションは `@note "…"`、`@ref "…"`、`@todo "…"`、`@exclude "…"` の4つ。囲むブロックのものについての話になる。`@todo` は未決事項の一覧に載る。`scenario` の `{ }` の中に書いたものは、仕様書には載らず、`furumo check` がその `scenario` を指す警告に添える
