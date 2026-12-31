package syntax

// 構文木のノード。Kindはノードの種類の名前で、JSONに出すときの判別に使う。
type Node struct {
	Kind string `json:"kind"`
	Line int    `json:"line"`
	// このノードが書いてあるファイル。エラーの報告に使う。
	Path string `json:"-"`
}

// このノードの位置を返す。
func (n *Node) Pos() (path string, line int) { return n.Path, n.Line }

// ブロックの中に並ぶもの。宣言、文、アノテーションのどれか。
type Item interface {
	Pos() (path string, line int)
}

// furumospecのファイル1つ分。
type File struct {
	Path  string `json:"path"`
	Items []Item `json:"items"`
}

// @note、@ref、@todo、@exclude。
type Annotation struct {
	Node
	Name string `json:"name"`
	Text string `json:"text"`
}

type Actor struct {
	Node
	Name string `json:"name"`
}

type Shape struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

// shapeのfail。Appliedは"not"、"maybe"、書いていなければ""。
type ShapeFail struct {
	Node
	Name    string `json:"name"`
	Applied string `json:"applied,omitempty"`
}

type System struct {
	Node
	Name  string `json:"name"`
	Shape string `json:"shape"`
	Items []Item `json:"items"`
}

// systemの直下のfail。shapeのfailを除外するneverを中に持てる。
type SystemFail struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items,omitempty"`
}

type Entity struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
	// アプリを閉じたあと（go exit）に、stateが残るか（ExitKeep）、初期値に戻るか（ExitReset）。書いていなければ""
	Exit string `json:"exit,omitempty"`
}

// entityの、アプリを閉じたあとのstateを書く語。「entity 名前 exit keep { … }」。語を差し替えるときは、ここだけを変える。
const (
	ExitKeep  = "keep"  // 閉じる前の値のまま残る
	ExitReset = "reset" // 初期値に戻る
)

// entity の中の「references 名前: 種類 多重度 inverse もとの名前 "説明"」。ほかのレコード（同じ種類を含む）を指す関連端。
// Multは "1"、"0..1"、"*"。Inverseは、逆方向として宣言したときの、もとの方向の名前。もとの方向なら""
type Reference struct {
	Node
	Name    string   `json:"name"`
	Type    []string `json:"type"`
	Mult    string   `json:"mult"`
	Inverse string   `json:"inverse,omitempty"`
	// 「subsets 名前」。この関連端は、同じレコードの関連端 名前 が指すレコードしか指さない
	Subsets string `json:"subsets,omitempty"`
	Text    string `json:"text"`
	// 「{ external "理由" }」。始めから、または外で作られた時から、この関連端はレコードを指していることがある。書いていなければ nil
	External *External `json:"external,omitempty"`
}

// entity の中の「unique 名前, 名前」。並べた関連端と項目の値の組が、同じレコードは2つ無い。
type Unique struct {
	Node
	Names []string `json:"names"`
}

// 多重度 * の関連端に、1件を足すか外す文。「add 1件 to 名前.関連端」「remove 1件 from 名前.関連端」。
// 変える前の値は書かない。add の前は含まない、remove の前は含む（そうでない経路は、move の遷移元と同じ検査）
type SetChange struct {
	Node
	Add    bool     `json:"add,omitempty"`
	Item   string   `json:"item"`
	Target []string `json:"target"`
}

// 関連端が指すレコードが無いことを表す値（move の遷移元と遷移先、条件の値）。
const Null = "null"

// 関連端の move の遷移元に書く「並べたもののほかの、どのレコードでも」。
const Others = "others"

type Many struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

type State struct {
	Node
	Name   string   `json:"name"`
	Values []*Value `json:"values"`
}

type Value struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items,omitempty"`
}

type External struct {
	Node
	Reason string `json:"reason"`
}

// stateの値の中の「transient」。止まっていてはいけない値。その値のまま、システムの側で進むもの（待っている呼び出し、
// 画面が自分で始める処理など）が1つも無い状態になりうれば、furumoが警告する。
type Transient struct {
	Node
}

// 説明。furumospecから生成する文書を読む人に向けた文。名前は、furumospecの中で参照するためのもので、読む人には短すぎる。
// stateの値、system、screen、on、do、entry、operationに書ける。
type Describe struct {
	Node
	Text string `json:"text"`
}

type Param struct {
	Name string   `json:"name"`
	Type []string `json:"type"`
}

// screenの定義か、名前だけで参照したscreen。Refがtrueなら後者。
type Screen struct {
	Node
	Name   string  `json:"name"`
	Ref    bool    `json:"ref,omitempty"`
	Params []Param `json:"params,omitempty"`
	Items  []Item  `json:"items,omitempty"`
}

type Entry struct {
	Node
	Name string `json:"name"`
	// 呼び出しが、このsystemのデータを変えるか（OpCommand）、読むだけか（OpQuery）。書いていなければ""（名前の解決がエラーにする）
	Effect     string  `json:"effect,omitempty"`
	Params     []Param `json:"params,omitempty"`
	By         string  `json:"by"`
	Idempotent bool    `json:"idempotent,omitempty"`
	Body       []Item  `json:"body"`
}

type Operation struct {
	Node
	Name string `json:"name"`
	// 呼び出しが、相手のstateを変えるか（OpCommand）、読むだけか（OpQuery）。書いていなければ""（名前の解決がエラーにする）
	Effect string  `json:"effect,omitempty"`
	Params []Param `json:"params,omitempty"`
	Items  []Item  `json:"items"`
}

// operationの、相手のstateを変えるかどうかを書く語。語を差し替えるときは、ここだけを変える。
const (
	OpCommand = "command" // 相手のstateを変える
	OpQuery   = "query"   // 読むだけ
)

// operationの中のresultかfail。Bodyは、そのとき呼び出し先で発生する変化。
type Outcome struct {
	Node
	Fail bool   `json:"fail"`
	Name string `json:"name"`
	Body []Item `json:"body,omitempty"`
}

// 自分のsystemの中の判断。どの結果になるかは、値の層が決める。中には、describeと、resultとfail（Outcome）だけを並べる。
type Decision struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

type Process struct {
	Node
	Name   string  `json:"name"`
	Params []Param `json:"params,omitempty"`
	Body   []Item  `json:"body"`
}

type PolicyDef struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

type PolicyUse struct {
	Node
	Name string `json:"name"`
}

type On struct {
	Node
	Name string `json:"name"`
	By   string `json:"by"`
	Body []Item `json:"body"`
}

type Do struct {
	Node
	Name  string `json:"name"`
	While Expr   `json:"while"`
	Body  []Item `json:"body"`
}

type Given struct {
	Node
	Name string   `json:"name"`
	Type []string `json:"type"`
	Text string   `json:"text"`
	// 多重度。"" は、行が1件ある（テストする人が用意する）。"0..1" は、無いかもしれない（読む前に is null の分岐を書く）
	Mult string `json:"mult,omitempty"`
	// Where は、条件で選ぶ given の条件（given x: 種類 [0..1] { 会員 is 会員 and 商品 is 商品 }）
	Where []GivenCond `json:"where,omitempty"`
	// Set は、集合を受け取る given の条件（given 一覧: 種類 [*] { 状態 is 確定 }）。Mult が "*" で、条件が無ければ nil
	Set Expr `json:"set,omitempty"`
	// Created は、create が作った given（furumospec には書いていない）
	Created bool `json:"-"`
	// Optional は、0..1 の関連端をたどって決める given。指す先が無いことがあるので、存在すると仮定しない
	Optional bool `json:"-"`
}

// 条件で選ぶ given の条件の1つ。Field は、その entity の関連端か項目。Name は、比べる相手の名前。
type GivenCond struct {
	Field string `json:"field"`
	Name  string `json:"name"`
}

// レコードを作る文。「create 名前: 種類 "説明" { state = 値; 関連端 = 名前 }」。
// 受け取ったキーで作るときは、given の名前に「create 名前 { … }」と書く（Type が空）。
type Create struct {
	Node
	Name  string   `json:"name"`
	Type  []string `json:"type,omitempty"`
	Text  string   `json:"text,omitempty"`
	Inits []Init   `json:"inits,omitempty"`
	// Mult が "*" なら、From の集合のレコードごとに、1件ずつ作る（「create 名前: 種類 [*] from 集合 "説明" { … }」）。
	// { } の「集合.名前」は、元の1件の値
	Mult string `json:"mult,omitempty"`
	From string `json:"from,omitempty"`
	// Born は、同じ本体で作る、ほかの1件のレコードの名前。model が入れる（unique の組が、もうあるレコードと重ならないことの確認）
	Born []string `json:"-"`
	// Lowered は、model がこの文を、隠れた state の move に置き換えたか（Build を2回呼んでも、1回だけ置き換える）
	Lowered bool `json:"-"`
}

// レコードを消す文。「delete 名前」。All は「delete all 名前.関連端」（その関係の全部を消す）。
type Delete struct {
	Node
	All    bool     `json:"all,omitempty"`
	Target []string `json:"target"`
	// Lowered は、Create と同じ
	Lowered bool `json:"-"`
}

// 以下の2つは、furumospec に書く文ではない。名前の解決の前に、model が create、delete、given から作る。

// レコードが存在するか（Yes）、存在しないかの経路だけを残す。存在するかは、隠れた state（ExistState）の値。
type Exists struct {
	Node
	Given string `json:"given"`
	Yes   bool   `json:"yes"`
	// Create は、この文を作った create。create が作る「存在しないこと」の文にだけ付く
	Create *Create `json:"-"`
	// Optional は、0..1 の関連端をたどって決める given の、存在するという仮定の、その given
	Optional *Given `json:"-"`
}

// レコードの値（存在するかのほかの、state と関連端）を全部外す。外したあとは、初期値と null に戻る。delete が作る。
type Forget struct {
	Node
	Target string `json:"target"`
}

// レコードが存在するかを表す、隠れた state の名前と値。名前に、書く人が使えない文字を入れる。
const (
	ExistState = "\x07存在"
	ExistNo    = "\x07無"
	ExistYes   = "\x07有"
)

type Invariant struct {
	Node
	Expr Expr `json:"expr"`
}

// 条件のブロック。Outcomeが"result"か"fail"なら呼び出しの結果についての条件で、
// Nameがその名前。"cancel"なら、呼び出しがキャンセルされたときで、Nameは""。
// どれでもなければCondがstateについての条件。
type When struct {
	Node
	Outcome string `json:"outcome,omitempty"`
	Name    string `json:"name,omitempty"`
	Cond    Expr   `json:"cond,omitempty"`
	Body    []Item `json:"body"`
}

type Init struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	// 値が文字列の定数なら、その中身。Value は、引用符つきの書き方
	Str *string `json:"str,omitempty"`
	// 右辺が、名前か定数1つで終わらない式なら、その式（create の値の項目）。Value は、書いたとおりの文字の並び
	Operand *Operand `json:"operand,omitempty"`
	// その値の中のstateに決めた値（{ 商品の有無 = あり { 注文可否 = 注文不可 } }）。定義と同じ入れ子に書く
	Inner []Init `json:"inner,omitempty"`
}

type Move struct {
	Node
	All    bool     `json:"all,omitempty"`
	Target []string `json:"target"`
	From   []string `json:"from"`
	To     string   `json:"to"`
	Inits  []Init   `json:"inits,omitempty"`
	// 遷移元の値に書いた、中のstateの条件（move 読み込み状態: 読み込み済み { 取消状態 is 取消中 } to 読み込み中）
	FromConds []FromCond `json:"fromConds,omitempty"`
	// Created は、create の { } の関連端から作った move
	Created bool `json:"-"`
	// Fields は、create が作る「存在するようになる」move にだけ付く、create の { } の項目の値
	Fields []Init `json:"-"`
}

// 遷移元の値1つと、その値の中のstateの条件。中がその値のときだけ、その遷移元から移る。
type FromCond struct {
	Value string     `json:"value"`
	Conds []NestCond `json:"conds"`
}

// 値の中のstateの条件（取消状態 is 取消確認中 | 取消中）。値が1つなら、その値の中のstateの条件を、入れ子に書ける。
type NestCond struct {
	Name   string     `json:"name"`
	Values []string   `json:"values"`
	Inner  []NestCond `json:"inner,omitempty"`
}

// 処理の呼び出し。Selfはcall self。Inlineは、インラインの処理。
type Call struct {
	Node
	Self     bool     `json:"self,omitempty"`
	Inline   bool     `json:"inline,omitempty"`
	Target   []string `json:"target,omitempty"`
	Args     []string `json:"args,omitempty"`
	HasBlock bool     `json:"hasBlock,omitempty"`
	Body     []Item   `json:"body,omitempty"`
}

type Send struct {
	Node
	Target []string `json:"target"`
	Args   []string `json:"args,omitempty"`
}

// systemの直下の「leave { untested "理由" }」。画面を離れたときのstateを、このfurumospecでは書かないと決めたこと。
// 処理系の性質ではなく、仕様の範囲の宣言。
type LeaveCancel struct {
	Node
	Reason string `json:"reason"`
	// Itemsは、ブロックに書いたアノテーション
	Items []Item `json:"items,omitempty"`
}

// stateの値の中の「leave to 値」。その値のまま go push で画面を離れると、stateはToの値になる。
// go back で戻ったときには、その値になっている。
// Stateは、外側のstateの値へ移るときの、そのstateの名前（leave to 読み込み状態: 読み込み前）。同じstateなら""。
type LeaveTo struct {
	Node
	State string `json:"state,omitempty"`
	To    string `json:"to"`
}

type Cancel struct {
	Node
	All  bool   `json:"all,omitempty"`
	Name string `json:"name,omitempty"`
}

// 「result 名前」か「fail 名前」の文。
type Return struct {
	Node
	Fail bool   `json:"fail"`
	Name string `json:"name"`
}

type Tx struct {
	Node
	Body []Item `json:"body"`
}

type Show struct {
	Node
	Text string `json:"text"`
}

// 画面の入力欄（input データ項目 "欄の名前" [keep]）。Item は values のデータ項目の名前（ブロックの名前を前に付けてもよい）。
// Keep は、画面を開いているあいだ、入れた値が残ると宣言したか（最後の keep）。残るのは、画面が隠れて戻ったときと、
// 同じ画面にとどまったとき。宣言しなければ、あとの手順で値が残っているかを、furumoは読まない
type Input struct {
	Node
	Item  []string `json:"item"`
	Label string   `json:"label"`
	Keep  bool     `json:"keep,omitempty"`
}

// screenの遷移。Toは"screen"、"back"、"exit"のどれか。
// Modeは、Toが"screen"のときの遷移の種類。"push"は離れた画面を残し、"replace"は無くし、"reset"は積んだ画面を全部無くす。
// Toが"back"でScreenがあれば、下にあるその画面まで戻る（go back 画面）。
// 入れ子の画面へのgoは、どちらも書かないので""。
type Go struct {
	Node
	To     string   `json:"to"`
	Mode   string   `json:"mode,omitempty"`
	Screen string   `json:"screen,omitempty"`
	Args   []string `json:"args,omitempty"`
}

type Ignore struct{ Node }

// 「fresh 名前」の文。画面かトリガーの given を、まだ何もしていない別のレコード（state が全部初期値）に付け替える。
// サーバーのレコードは、この文では作られない。前のレコードは、指せなくなるだけで、消えない（2026-12-28）。
type Fresh struct {
	Node
	Name string `json:"name"`
}

type Never struct {
	Node
	Reason string `json:"reason"`
}

// Byは、主役のactor。書いていなければ""。
// usecaseをまとめたもの。テスト仕様書とシーケンス図を、groupごとのファイルに分ける。
// 同じ名前のgroupを複数のファイルに書けば、1つにまとまる。
type Group struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

type Usecase struct {
	Node
	Name  string `json:"name"`
	By    string `json:"by,omitempty"`
	Items []Item `json:"items"`
}

// usecaseのトリガー。「from トリガー」と書くと、そのusecaseの残りの文が、このトリガーについてのものになる。
// 「from トリガー { … }」と書くと、ブロックの中の文が、このトリガーについてのものになる。1つのusecaseに、複数書ける。
type From struct {
	Node
	Path     []string `json:"path"`
	HasBlock bool     `json:"hasBlock,omitempty"`
	Items    []Item   `json:"items,omitempty"`
}

// usecaseのcase。Condは、stateか、callの結果についての「名前 is 値」。
// Cancelは「case 呼び出し is cancel」。呼び出しがcancelの文で止められた経路で、CondのValuesは["cancel"]。
// Condのパスが「画面.state」で、fromのトリガーが go back で戻るなら、戻る先の画面が、離れたときにその値だった経路。
// Byは、キャンセルする操作か離れる操作が2つ以上あるときに、1つを決めるトリガー。書いていなければnil。
type Case struct {
	Node
	Cond   *Atom `json:"cond"`
	Cancel bool  `json:"cancel,omitempty"`
	// 「case leave rest」。別の画面から戻る経路のうち、兄弟の case が取らないもの全部。Cond は nil
	LeaveRest bool     `json:"leaveRest,omitempty"`
	By        []string `json:"by,omitempty"`
	Items     []Item   `json:"items"`
}

// usecaseの中で、経路が終わる文。「scenario 名前」か、「untested "理由"」。
// untestedは、その場合をシナリオテストにしないと決めたこと。Nameは""で、Reasonに理由を持つ。
// Manualは、scenarioのブロックに「manual "理由"」と書いたもの。テストを手で実施するので、テストコードが無い。Reasonに理由を持つ。
type Scenario struct {
	Node
	Name     string   `json:"name,omitempty"`
	Untested bool     `json:"untested,omitempty"`
	Manual   bool     `json:"manual,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Priors   []*Prior `json:"priors,omitempty"`
	// E2Eは、scenarioのブロックに「e2e」と書いたもの。E2Eテストで実行するシナリオに選んだ
	E2E bool `json:"e2e,omitempty"`
	// Itemsは、scenarioのブロックに書いたアノテーション。成果物には載らない。checkの警告に添える
	Items []Item `json:"items,omitempty"`
	// E2EBlocks は、e2e のブロック。書いた順。ブロックどうしは「または」で、ブロックごとにE2Eテストのテストケースを求める
	E2EBlocks []*E2EBlock `json:"e2e_blocks,omitempty"`
	// Binds と News は、scenario のブロックの直下に書いた結ぶ行と new。直下の setup の組に効く
	Binds []*Bind      `json:"binds,omitempty"`
	News  []*NewRecord `json:"news,omitempty"`
}

// e2e のブロック1つ。その中の setup と、E2Eテストで残すテストケースの条件（case。ブロックを持たない。全部が「かつ」）。
type E2EBlock struct {
	Node
	Setups []*Prior `json:"setups,omitempty"`
	Conds  []*Case  `json:"conds,omitempty"`
	// Itemsは、ブロックに書いたアノテーション。このブロックを指す警告に添える
	Items []Item `json:"items,omitempty"`
	// Binds と News は、このブロックに書いた結ぶ行と new。このブロックの setup の組に効く
	Binds []*Bind      `json:"binds,omitempty"`
	News  []*NewRecord `json:"news,omitempty"`
}

// scenarioのブロックの中の「setup シナリオ名」と「meanwhile シナリオ名 by アクター」。
// このscenarioの手順の中で、ほかのscenarioを行うことを表す。setupは、手順の最初。meanwhileは、ユースケースのトリガーの直前。
// Otherは、「by other アクター」と書いたもの。同じ種類のアクターの、別の人が行う。
type Prior struct {
	Node
	Kind     string `json:"kind"`
	Usecase  string `json:"usecase,omitempty"` // 「usecase名.scenario名」と書いたときの、usecaseの名前
	Scenario string `json:"scenario"`
	By       string `json:"by,omitempty"`
	Other    bool   `json:"other,omitempty"`
	// InE2Eは、e2e のブロックの中に書いたsetup。E2Eテストの仕様書にだけ効く
	InE2E bool `json:"in_e2e,omitempty"`
	// Blockは、InE2E のときの、e2e のブロックの番号（1から）
	Block int `json:"block,omitempty"`
	// Asは、「setup シナリオ名 as 名前」の名前。あとの結ぶ行が、この setup の given を「名前.given」で指す
	As string `json:"as,omitempty"`
	// Binds と News は、setup のブロックに書いた結ぶ行と new。この setup のシナリオの given が、前の setup のどのレコードかを書く
	Binds []*Bind      `json:"binds,omitempty"`
	News  []*NewRecord `json:"news,omitempty"`
}

// setup のブロック、scenario のブロック、e2e のブロックの中の「given 名前 is setup名.名前」。左の given（setup のブロックなら
// その setup のシナリオの given、scenario と e2e のブロックなら最後のシナリオの given）が、前の setup の given と同じレコードで
// あることを書く。Setupは、setup が1つのとき省ける（""）。
type Bind struct {
	Node
	Given  string `json:"given"`
	Setup  string `json:"setup,omitempty"`
	Target string `json:"target"`
}

// setup のブロック、scenario のブロック、e2e のブロックの中の「new 名前」。その given が、前の setup の名前が同じ given と別の、
// 新しいレコードであることを書く。
type NewRecord struct {
	Node
	Given string `json:"given"`
}

// scenarioのブロックの中の「manual "理由"」。
type Manual struct {
	Node
	Reason string `json:"reason"`
}

// scenarioのブロックの中の「e2e」。「e2e { setup …; case … }」と書くと、E2Eテストの仕様書にだけ効く setup と、
// E2Eテストで残すテストケースの条件を書ける。
type E2E struct {
	Node
	Items []Item `json:"items,omitempty"`
	// Blockは、setup か case を持つ e2e の、scenario の E2EBlocks での番号（1から）。持たなければ0
	Block int `json:"-"`
}

// 条件の式。
type Expr interface{ expr() }

// 「名前 is 値 | 値」。Quantはmanyについての条件のnone、any、all。無ければ""。
// Notは「名前 is not 名前」。givenどうしの比較にだけ書ける。
type Atom struct {
	Kind   string   `json:"kind"`
	Quant  string   `json:"quant,omitempty"`
	Path   []string `json:"path"`
	Values []string `json:"values"`
	Not    bool     `json:"not,omitempty"`
}

// and、or、implies。
type Binary struct {
	Kind  string `json:"kind"`
	Left  Expr   `json:"left"`
	Right Expr   `json:"right"`
}

func (*Atom) expr()   {}
func (*Binary) expr() {}
