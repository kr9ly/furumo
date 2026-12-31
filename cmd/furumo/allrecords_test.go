package main

import (
	"bytes"
	"strings"
	"testing"
)

// 「delete all 名前.関連端」は、逆方向の関連端の先のレコードを全部消す。
func TestDeleteAll(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/delete-all"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "「会員」のお気に入りが全部削除される") {
		t.Errorf("%s", got)
	}
	out.Reset()
	run([]string{"debug", "graph", "testdata/delete-all"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "graph 2: 3 node(s) (0 waiting), 6 edge(s)") {
		t.Errorf("%s", got)
	}
	out.Reset()
	run([]string{"check", "testdata/delete-all-bad"}, &out, &out)
	if got := out.String(); !strings.Contains(got, `"delete all" takes an inverse reference of multiplicity *. "お気に入り" is not one`) {
		t.Errorf("%s", got)
	}
}

// when の検査が数えられない形は、黙って通さず、調べなかったことを知らせる。
func TestForkCheckSkipped(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/when-skipped"}, &out, &out)
	want := `"注文.明細.状況" is a many state with more than 12 values, so the check of this when for gaps and overlaps was skipped`
	if got := out.String(); !strings.Contains(got, want) {
		t.Errorf("%s", got)
	}
}

// 「move all 一覧.状態」と「delete all 一覧」は、集合を受け取る given の条件に合うレコードを、まとめて変え、消す。
func TestSetBulkStatements(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/set-bulk"}, &out, &out)
	got := out.String()
	for _, want := range []string{
		"会員が「ログインしている会員」で進みが「確定」の注文の全部が出荷済みになる",
		"会員が「ログインしている会員」で進みが「出荷済み」の注文が全部削除される",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	out.Reset()
	run([]string{"debug", "graph", "testdata/set-bulk"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "graph 2: 7 node(s) (0 waiting), 26 edge(s)") {
		t.Errorf("%s", got)
	}
}

// まとめて消す文を続けて書いたときは、両方を事後条件に書く。
func TestSetBulkStatementsInARow(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/set-bulk-two"}, &out, &out)
	got := out.String()
	for _, want := range []string{"合計が1000以上か10より小さい注文が全部削除される", "進みが「取消」か「確定」の注文が全部削除される"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// 状態のグラフが上限で探索しなかった経路があれば、system ごとに1行で知らせる。
func TestCutLines(t *testing.T) {
	for dir, want := range map[string]string{
		"existence/group":   `system "サーバー": paths with more than 1 record of "グループ" were not searched`,
		"overflow/order-a":  `system "サーバー": paths with more than 2 calls in progress at the same time, or more than 1 record of "注文", were not searched`,
		"overflow/order-b":  `system "サーバー": paths with more than 1 record of "注文" were not searched`,
		"overflow/inflight": `system "サーバー": paths with more than 2 calls in progress at the same time were not searched`,
	} {
		var out bytes.Buffer
		run([]string{"check", "testdata/" + dir}, &out, &out)
		if got := out.String(); !strings.Contains(got, want) {
			t.Errorf("%s:\n%s", dir, got)
		}
	}
}

// 関連端の move の遷移元の others は、並べたもののほかの、どのレコードでも。state の move には書けない。
func TestOthersSource(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/others"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "no errors.") {
		t.Errorf("%s", got)
	}
	out.Reset()
	run([]string{"check", "testdata/others-bad"}, &out, &out)
	want := `"others" can be written only as a source value of a move of a reference. list the values of "状態"`
	if got := out.String(); !strings.Contains(got, want) {
		t.Errorf("%s", got)
	}
}

// 経路の分岐のために残す記録は、シーケンス図に矢印を描かない。
func TestNoEmptyArrow(t *testing.T) {
	for _, dir := range []string{"testdata/set-start-t1", "testdata/set-bulk"} {
		var out bytes.Buffer
		run([]string{"views", "sequences", dir}, &out, &out)
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.HasSuffix(strings.TrimSpace(line), ":") && strings.Contains(line, "->>") {
				t.Errorf("%s: %q", dir, line)
			}
		}
	}
}

// 作成と削除の事後条件は、レコードごとに1行で言う。作るレコードは、事前条件に出ない。
func TestCreateDeleteRows(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "testdata/create-delete"}, &out, &out)
	got := out.String()
	for _, want := range []string{
		"「会員のカート」が作成される: 空のカート",
		"「登録するメールアドレスの会員」が作成される: 有効な会員",
		"| - 退会した会員<br>- 「ログインしている会員」のカートが削除される |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q", want)
		}
	}
	for _, bad := range []string{"「会員のカート」が存在しない", "カートが無くなる"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q", bad)
		}
	}
}

// 手順と合わずに載せないテストケースの警告は、存在するかの隠れた state の名前を出さない。
func TestDroppedExistenceWarning(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/create-delete-dropped"}, &out, &out)
	got := out.String()
	if want := `the trigger reads the record of entity "会員" as not existing, but the steps leave it existing.`; !strings.Contains(got, want) {
		t.Errorf("%s", got)
	}
	if strings.Contains(got, "\a") {
		t.Errorf("%q", got)
	}
}

// E2Eテストの仕様書でも、集合の条件は事前条件に出る。
func TestSetConditionE2E(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "testdata/create-delete"}, &out, &out)
	for _, want := range []string{"進みが「確定」の注文が1件も無い", "進みが「確定」の注文が1件以上ある"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q", want)
		}
	}
}

// 多重度 1 の関連端の先を読んだあとで、ほかのsystemを呼び出すqueryを、ノードから読み直しても落ちない
func TestReaderWithCall(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "testdata/reader-after-call"}, &out, &out); code != 0 {
		t.Errorf("exit %d\n%s", code, out.String())
	}
}

// 「move all 一覧.関連端」は、集合のレコードの関連端をまとめて付け替える。消すレコードを指していた関連端を外せる
func TestMoveAllReference(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "testdata/move-all-ref"}, &out, &out); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	out.Reset()
	run([]string{"views", "scenario-tests", "testdata/move-all-ref", "-system", "サーバー"}, &out, &out)
	if want := "届け先が「消す届け先」の注文の全部の届け先が無くなる"; !strings.Contains(out.String(), want) {
		t.Errorf("no %q\n%s", want, out.String())
	}
}

// 削除する操作が関連端を読まなくても、削除したレコードを指したまま残ることは、状態のグラフで報告する
func TestDeleteUnreadReference(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/delete-unread-reference"}, &out, &out)
	if want := `"会員.既定" still points at a deleted record`; !strings.Contains(out.String(), want) {
		t.Errorf("no %q\n%s", want, out.String())
	}
}

// 関連端をたどって決めた given は、指されているレコードなので、削除の無い entity では、無いことを報告しない
func TestRelationGivenExists(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "testdata/relation-given-exists"}, &out, &out); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
}

// process の引数にも「名前 is null」が書ける。呼び出し元の given が、存在しないかもしれないレコードのときに要る
func TestProcessParamNull(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "testdata/process-param-null"}, &out, &out); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
}

// entity を、それを読むトリガーと別のファイルに宣言しても、create、delete、「名前 is null」が書ける
func TestExistAcrossFiles(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "testdata/exist-across-files"}, &out, &out); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
}

// 変える関連端を持つレコードの given がほかに無くても、move all のトリガーをグラフに入れる
func TestMoveAllReferenceInGraph(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/move-all-ref-never"}, &out, &out)
	if !strings.Contains(out.String(), "a combination written as never is entered") {
		t.Fatalf("missing never error\n%s", out.String())
	}
}

// 同じ名前で条件が違う集合は、操作ごとに、その操作の条件の主語で書く。
func TestSameSetNameSubjects(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/same-set-name"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	for _, want := range []string{"出荷が「未出荷」の注文（合計）", "出荷が「出荷済み」の注文（合計）"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q が無い:\n%s", want, out.String())
		}
	}
}

// setup の手順が読む集合の合計は、その時点の値で解く。展開した合計が時点を落とすと、仕様書の生成が落ちる。
func TestSetSumInSetupStep(t *testing.T) {
	for _, kind := range []string{"scenario-tests", "test-data", "test-design"} {
		var out, errOut bytes.Buffer
		if code := run([]string{"views", kind, "-system", "サーバー", "testdata/sum-after-setup"}, &out, &errOut); code != 0 {
			t.Fatalf("%s: code %d: %s", kind, code, errOut.String())
		}
	}
}

// 関連端が「無い」と「ある」の両方を含む条件は、常に成り立つので、事前条件に書かない
func TestRelationAnyValuePrecondition(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "testdata/relation-any-value"}, &out, &out)
	if got := out.String(); strings.Contains(got, "の会員が無い") {
		t.Errorf("%s", got)
	}
}

// referencesの集合の合計の条件は、行の値で成り立つ向きに書く。要素ごとの掛け算の値が求まらないと、逆の向きの文になる。
func TestRelationSumConditionText(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/relation-sum-cond"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	want := "「会員のカート」の明細が2件以上ある。有効期限が注文月の後。「会員のカート」の明細ごとの数量に商品の価格を掛けた数の合計が利用可能額と同じ"
	if !strings.Contains(out.String(), want) {
		t.Errorf("%q が無い:\n%s", want, out.String())
	}
}

// 2つの版のディレクトリを含む親を渡すと、二重の宣言のエラーで打ち切る。手順の探索まで進むと、終わらない
func TestDuplicateDeclarationsStop(t *testing.T) {
	for _, args := range [][]string{{"check"}, {"coverage"}, {"views", "screens"}} {
		var out bytes.Buffer
		if code := run(append(args, "../../samples/meeting-room"), &out, &out); code != 1 {
			t.Fatalf("%v: exit %d\n%s", args, code, out.String())
		}
		got := out.String()
		if !strings.Contains(got, "duplicate entity") || !strings.Contains(got, "the other checks were not run because of duplicate declarations") {
			t.Errorf("%v:\n%s", args, got)
		}
	}
}
