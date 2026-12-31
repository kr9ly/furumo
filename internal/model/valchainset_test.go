package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 前の手順の値をつないだ表の、集合の列。
func renderChainSet(t *testing.T) string {
	t.Helper()
	return renderChainSetDir(t, "testdata/chainset")
}

func renderChainSetDir(t *testing.T, dir string) string {
	t.Helper()
	m := loadDirFiles(t, dir)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 手順で入れる集合は、件数と要素の値をまとめて1列にする。
func TestChainSetOneColumn(t *testing.T) {
	doc := renderChainSet(t)
	if !strings.Contains(doc, "最初: 会員が「ログインしている会員」で出荷が「未出荷」の注文（合計） |") {
		t.Errorf("集合の列が無い:\n%s", doc)
	}
	if strings.Contains(doc, "回目") {
		t.Errorf("1回しか入れない集合の列が、分かれた:\n%s", doc)
	}
}

// トリガーの時点の集合の組には、つながない表と同じに、含まれるレコードの名前を付ける。前の手順の集合には付けない。
func TestChainSetMemberName(t *testing.T) {
	doc := renderChainSet(t)
	if !strings.Contains(doc, "| (「取り下げる注文」4999) (500) | (5000) | (5000) |") {
		t.Errorf("組に名前が無い:\n%s", doc)
	}
}

// create [*] が写す値の期待値の列は、つないだ表にも出す。
func TestChainSetCreateEach(t *testing.T) {
	doc := renderChainSet(t)
	if !strings.Contains(doc, "最初: カートが「注文するカート」の明細（数量） | 最初: カートがほかのカートの明細（数量） | 期待値: 注文数量 |") || !strings.Contains(doc, "| (99) | - | (99) |") {
		t.Errorf("期待値の列が無い:\n%s", doc)
	}
}

// 条件に合わないレコードの列は、つないだ表にも、トリガーの時点の集合の列の名前で出す。
func TestChainSetNonMatch(t *testing.T) {
	doc := renderChainSet(t)
	for _, want := range []string{
		"最初: 会員がほかの会員で出荷が「未出荷」の注文（合計） | 最初: 会員が「ログインしている会員」で出荷が「出荷済み」の注文（合計） |",
		"| (「取り下げる注文」4999) (500) | (5000) | (5000) |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 前の手順が値を書きも読みもしない項目には、つながないと言わない。
func TestChainSetNotes(t *testing.T) {
	if doc := renderChainSet(t); strings.Contains(doc, "前の手順の値とつないでいない") {
		t.Errorf("つながないと言った:\n%s", doc)
	}
}

// 境界値の組のほかの条件は、書いた順につなぐ。集合の条件が先なら、そのあとに1件の条件を続ける。
func TestBoundaryConditionOrder(t *testing.T) {
	m := loadDirFiles(t, "testdata/chainset")
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testDesignDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	want := "合計が4999の注文が1件以上あり、「取り下げる注文」の合計が1000以上 |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い:\n%s", want, doc)
	}
}

// 前の手順の文が集合を変えるとみなすか。名前が解けない文は、変えるとみなす。
func TestSetChangeStatements(t *testing.T) {
	m := loadDirFiles(t, "testdata/chainset")
	var order, account *syntax.Entity
	var sc scope
	for _, sys := range m.Systems {
		order, account = sys.Entities["注文"], sys.Entities["会員"]
		sc = scope{sys: sys}
	}
	given := func(name, typ string) syntax.Item { return &syntax.Given{Name: name, Type: []string{typ}} }
	bind := []syntax.Item{given("対象", "注文"), given("一覧", "注文"), given("人", "会員"), given("申請", "申請")}
	for _, c := range []struct {
		name string
		stmt syntax.Item
		want string
	}{
		{"create", &syntax.Create{Name: "新", Type: []string{"注文"}}, "注文を作成する"},
		{"create の別の entity", &syntax.Create{Name: "新", Type: []string{"申請"}}, ""},
		{"delete", &syntax.Delete{Target: []string{"対象"}}, "注文を削除する"},
		{"delete all", &syntax.Delete{All: true, Target: []string{"一覧"}}, "注文を削除する"},
		{"move", &syntax.Move{Target: []string{"対象", "出荷"}}, "注文の出荷を変える"},
		{"move all", &syntax.Move{All: true, Target: []string{"一覧", "出荷"}}, "注文の出荷を変える"},
		{"関連端の move", &syntax.Move{Target: []string{"対象", "会員"}}, "注文の会員を変える"},
		{"move の別の entity", &syntax.Move{Target: []string{"申請", "受付"}}, ""},
		{"画面の state の move", &syntax.Move{Target: []string{"読み込み"}}, ""},
		{"add", &syntax.SetChange{Add: true, Item: "対象", Target: []string{"人", "注文一覧"}}, "注文の注文一覧を変える"},
		{"remove", &syntax.SetChange{Item: "対象", Target: []string{"人", "注文一覧"}}, "注文の注文一覧を変える"},
		{"解けない名前", &syntax.Delete{Target: []string{"不明"}}, "不明を削除する"},
	} {
		body := append(append([]syntax.Item{}, bind...), c.stmt)
		if got := m.changeIn(body, sc, map[*syntax.Entity]bool{order: true}); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if order == nil || account == nil {
		t.Fatal("entity が無い")
	}
}

// 前の手順が集合を変えなければ、1つの列につなぐ。
func TestChainSetUnchanged(t *testing.T) {
	doc := renderChainSet(t)
	for _, want := range []string{
		"| 最初: 会員が「ログインしている会員」で出荷が「未出荷」の注文（合計） | 最初: 会員がほかの会員で出荷が「未出荷」の注文（合計） |",
		"| (「取り下げる注文」1000) (2000) | (5000) |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	// 準備する given の値は、集合の欄の組に名前付きで出るので、手順の列は出さない
	if strings.Contains(doc, "手順2: 「取り下げる注文」") || strings.Contains(doc, "の合計は、手順のあいだで") {
		t.Errorf("つないだ集合の項目を、つないでいないと言う:\n%s", doc)
	}
}

// 前の手順が集合の条件の state を変えれば、つながず、変える手順を言う。集合を読む行は出さない。
func TestChainSetChanged(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetchanged")
	want := "会員が「ログインしている会員」で出荷が「未出荷」の注文は、手順1が注文の出荷を変えるので、前の手順の値とつないでいない。この値を読む行は出していない。テストケース: "
	if !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い:\n%s", want, doc)
	}
	if strings.Contains(doc, "手順1: 会員が") {
		t.Errorf("つないでいない集合の列がある:\n%s", doc)
	}
}

// 前の手順が、このまとまりの値を持たずに集合を変える（レコードを作る）ときも、つないでいないことを言う。
func TestChainSetCreatedNote(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetcreate")
	want := "「社員の予約」は、手順1が予約を作成するので、前の手順の値とつないでいない"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// 前の手順がレコードを消すだけで、消すレコードが集合に入ると経路が言えば、最初の集合に消すレコードを足す。
func TestChainSetDeletedRecord(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetdelete")
	for _, want := range []string{
		"| (7) (「取り消す予約」1) |",
		"| 「社員の予約」が0件 | (「取り消す予約」1) |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "つないでいない") {
		t.Errorf("つないだ集合を、つないでいないと言っている:\n%s", doc)
	}
}

// 消すレコードが集合に入ると経路が言わなければ、足さずに、つないでいないと言う。レコードを1件しか使わなくても言う。
func TestChainSetDeletedUnknownMember(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetdeleteother")
	want := "「社員の予約」は、手順1が予約を削除するので、前の手順の値とつないでいない"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	if strings.Contains(doc, "「取り消す予約」") {
		t.Errorf("経路が言わないレコードを足している:\n%s", doc)
	}
}

// 多重度 * の関連端から remove するだけの手順も、最初の集合に外すレコードを足す。
func TestChainSetRemovedRecord(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetremove")
	want := "| (「抜けるグループ」7) (7) |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	if strings.Contains(doc, "つないでいない") {
		t.Errorf("つないだ集合を、つないでいないと言っている:\n%s", doc)
	}
}

// 手順の after が書くだけの値は、列にしない（前は例の値を出した）。名前を付けない項目が番号0でも、ほかの集合の項目を
// その項目の読み替えと取り違えない（前は「品目の希望数は…同じ注文の値か決まらない」と言った）。
func TestChainSetAfterWrittenColumn(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetafter")
	for _, bad := range []string{"手順1: 合計", "品目の希望数は、手順", "品目の在庫数は、手順"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q がある:\n%s", bad, doc)
		}
	}
}

// 集合の条件の state は、消すレコードの始めの値を経路が言えば、つなぐ。言わなければ、つながない。
func TestChainSetDeletedState(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetdeletestate")
	if want := "| (7) (「取り消す予約」1) |"; !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	doc = renderChainSetDir(t, "testdata/chainsetdeletestateunknown")
	if want := "手順1が予約を削除するので、前の手順の値とつないでいない"; !strings.Contains(doc, want) || strings.Contains(doc, "「取り消す予約」") {
		t.Errorf("経路が state を言わないのに、つないでいる:\n%s", doc)
	}
}

// 前の手順がレコードを作るだけで、項目の値を create の { } が決めれば、最初の集合は、トリガーの時点の集合から
// 作るレコードを除いたもの。「1件以上ある」のレコードは、集合の中にある。
func TestChainSetCreatedRecord(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetcreatevalue")
	for _, want := range []string{
		"| 「社員の予約」の時間の合計が7 | (5) | (1) | 2 |",
		"| 「社員の予約」に、時間が1の予約が1件以上ある | (1) | (5) | 2 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "つないでいない") {
		t.Errorf("つないだ集合を、つないでいないと言っている:\n%s", doc)
	}
}

// 値の項目の無い集合も、件数をつなぐ。表の前の文に、行う手順を書く。
func TestChainSetCreatedCount(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetcreatecount")
	for _, want := range []string{"番号1・2: 手順1で「予約する」を行う", "| 「社員の予約」が3件 | 2件 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// テスト仕様書の事前条件も、前の手順が作る前と消す前の件数を言う（テストデータの「最初:」の列と同じ）。
func TestChainSetCountPrecondition(t *testing.T) {
	for dir, want := range map[string]string{
		"testdata/chainsetcreatecount": "「社員の予約」が1件",
		"testdata/chainsetdeletecount": "「社員の予約」が4件",
	} {
		m := loadDirFiles(t, dir)
		_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}

// 値を書く文が無く、集合にレコードを消すだけの手順も、件数をつなぐ。
func TestChainSetDeletedCountOnly(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetdeletecountonly")
	if strings.Contains(doc, "が含まれる") {
		t.Errorf("消すレコードを、トリガーの時点の集合に含まれると言っている:\n%s", doc)
	}
	for _, want := range []string{"| 「社員の予約」が2件 | 3件（「取り消す予約」を含む） |", "| 「社員の予約」が0件 | 1件（「取り消す予約」を含む） |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "つないでいない") {
		t.Errorf("つないだ集合を、つないでいないと言っている:\n%s", doc)
	}
}

// 逆方向の関連端の delete all と move all も、集合を変える手順。つながず、集合を読む行は出さない。
func TestChainSetBulkRelation(t *testing.T) {
	for dir, what := range map[string]string{
		"testdata/chaindeleteallrel": "下書きを削除する",
		"testdata/chainmoveallrel":   "下書きの状態を変える",
	} {
		doc := renderChainSetDir(t, dir)
		want := "「会員の下書き一覧」は、手順1が" + what + "ので、前の手順の値とつないでいない。この値を読む行は出していない"
		if !strings.Contains(doc, want) || strings.Contains(doc, "「会員の下書き一覧」（文字数）") {
			t.Errorf("%s: %q が無いか、行がある:\n%s", dir, want, doc)
		}
	}
}

// 冒頭の文は、表にあるものの読み方だけを言う。
func TestTestDataIntroSentences(t *testing.T) {
	const (
		initial = "「最初:」の列は、手順を行う前に準備する値"
		tuple   = "値の組の中の「」の付いた名前"
		counted = "件数のあとの「（「…」を含む）」"
	)
	for _, c := range []struct {
		dir  string
		want []bool // initial、tuple、counted
	}{
		{"testdata/chainsetdelete", []bool{true, true, false}},
		{"testdata/chainsetdeletecount", []bool{true, false, true}},
		{"testdata/processbody/deleteall-entry", []bool{false, false, false}},
	} {
		doc := renderChainSetDir(t, c.dir)
		for i, s := range []string{initial, tuple, counted} {
			if got := strings.Contains(doc, s); got != c.want[i] {
				t.Errorf("%s: %q があるか = %v, want %v", c.dir, s, got, c.want[i])
			}
		}
	}
}
