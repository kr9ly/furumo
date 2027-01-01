package model

import (
	"fmt"
	"strings"
	"testing"
)

// 予約の画面で予約すると、ホームへ戻る。setup で予約を2回してから一覧を開く。1つ目の setup が終わると、アプリはホームを表示したまま。
// 2つ目の setup の指したシナリオの手順（起動する、予約へ、予約する）は、起動から始まるので、そのままは行えない。
const expandSetupSrc = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない"; state 有無: 無い { describe "予約が無い" } | 有る { describe "予約がある" } }
  entry 予約する command by アプリ { describe "予約する"; given 会員: 会員 "会員"
    move 会員.有無: 無い | 有る to 有る; result 予約した
  }
  entry 見る query by アプリ { describe "見る"; given 会員: 会員 "会員"
    when 会員.有無 is 無い { result 空 }
    when 会員.有無 is 有る { result 有る }
  }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace ホーム }
  screen ホーム {
    show "ホーム"
    on 予約へ by 利用者 { go push 予約 }
    on 開く by 利用者 { call サーバー.見る() { when result 空 { show "無い" } when result 有る { show "一覧" } } }
  }
  screen 予約 {
    show "予約の画面"
    on 予約する by 利用者 { call サーバー.予約する() { when result 予約した { show "予約した"; go back } } }
  }
}
usecase 予約する by 利用者 { from アプリ.予約.予約する { scenario 予約する { e2e } } }
usecase 開く by 利用者 { from アプリ.ホーム.開く {
  case サーバー.見る is 有る { scenario 予約がある一覧を見る { e2e { setup 予約する; setup 予約する } } }
  case サーバー.見る is 空 { scenario 空の一覧を見る { e2e } } } }
`

// 2つ目の setup を、前の setup が終わった状態から行えないときは、その状態からトリガーまでを導き直す（expandSetup）。
// 1つ目の setup は、起動から行うので、展開しない。
func TestExpandSetup(t *testing.T) {
	m := buildSrc(t, expandSetupSrc)
	found := false
	for _, sq := range m.seqs {
		if sq.scen.Name != "予約がある一覧を見る" {
			continue
		}
		for _, p := range m.casePaths(sq) {
			found = true
			if len(p.setup) != 2 {
				t.Fatalf("setup の数が %d", len(p.setup))
			}
			if p.setup[0].expanded || !p.setup[1].expanded {
				t.Fatalf("展開したかが違う: %v %v", p.setup[0].expanded, p.setup[1].expanded)
			}
			if got := setupRows(p.setup); len(got) != 2 || got[0] != 1 || got[1] != 2 {
				t.Errorf("setup ごとの行の数が %v。[1 2] のはず", got)
			}
			var acts []string
			for _, l := range p.setup[1].steps.lines {
				if !l.Note {
					acts = append(acts, l.Text)
				}
			}
			if len(acts) != 2 || !strings.HasSuffix(acts[0], "予約へ") || !strings.HasSuffix(acts[1], "予約する") {
				t.Errorf("展開した手順が %q。予約へ、予約する、のはず", acts)
			}
			if p.setup[1].end == nil || p.setup[1].end.top() == nil || p.setup[1].end.top().scr != "ホーム" {
				t.Errorf("展開した setup の終わった状態が、ホームでない")
			}
		}
	}
	if !found {
		t.Fatal("シナリオ「予約がある一覧を見る」のテストケースが無い")
	}
}

// 展開を立てていなければ、setup はどれも1行。
func TestExpandSetupOff(t *testing.T) {
	expandSetups = false
	defer func() { expandSetups = true }()
	m := buildSrc(t, expandSetupSrc)
	for _, sq := range m.seqs {
		if sq.scen.Name != "予約がある一覧を見る" {
			continue
		}
		for _, p := range m.casePaths(sq) {
			if got := setupRows(p.setup); len(got) != 2 || got[0] != 1 || got[1] != 1 {
				t.Errorf("setup ごとの行の数が %v。[1 1] のはず", got)
			}
		}
	}
}

// 展開した setup は、テスト仕様書で2行以上になる。値の層の手順の番号（caseStepsOf）も、setup ごとの行の数で数える。
// 1つ目の setup は1行目、2つ目は2行目（予約へ）と3行目（予約する）。このシナリオの導いた手順は4行目から
func TestExpandSetupStepNumbers(t *testing.T) {
	prev := expandSetups
	expandSetups = true
	defer func() { expandSetups = prev }()
	// 予約へが、サーバーを呼ぶ形（展開した2行目に、導いた手順の経路がある）も見る
	withCall := replaceOnce(t, expandSetupSrc, `on 予約へ by 利用者 { go push 予約 }`,
		`on 予約へ by 利用者 { call サーバー.見る() { when result 空 { go push 予約 } when result 有る { go push 予約 } } }`)
	for vi, src := range []string{expandSetupSrc, withCall} {
		m := buildSrc(t, src)
		found := false
		for _, sq := range m.seqs {
			if sq.scen.Name != "予約がある一覧を見る" {
				continue
			}
			sq := sq
			for _, p := range m.casePaths(sq) {
				found = true
				cs := m.caseStepsOf(&sq, &p, 5, nil)
				var got []string
				for _, sp := range cs.prior {
					got = append(got, fmt.Sprintf("%d:%v", sp.num, sp.setup))
				}
				t.Logf("prior: %v", got)
				last := map[string]int{}
				for _, sp := range cs.prior {
					if sp.setup && len(sp.trace) > 0 {
						last[sp.label] = max(last[sp.label], sp.num)
					}
				}
				// setup の経路の番号の最大は3（2つ目の setup のトリガーの行）
				mx := 0
				for _, sp := range cs.prior {
					if sp.setup {
						mx = max(mx, sp.num)
					}
				}
				if mx != 3 {
					t.Errorf("setup の手順の番号の最大が %d。3 のはず: %v", mx, got)
				}
				if cs.prior[0].num != 1 {
					t.Errorf("1つ目の setup の番号が %d: %v", cs.prior[0].num, got)
				}
				for _, sp := range cs.prior {
					if !sp.setup && sp.num <= 3 {
						t.Errorf("このシナリオの導いた手順の番号が、setup の行と重なる: %v", got)
					}
				}
				if vi == 1 {
					row2 := false
					for _, sp := range cs.prior {
						row2 = row2 || sp.setup && sp.num == 2
					}
					if !row2 {
						t.Errorf("展開した2行目（予約へ）の経路が無い: %v", got)
					}
				}
			}
		}
		if !found {
			t.Fatal("シナリオ「予約がある一覧を見る」のテストケースが無い")
		}
	}
}

// 展開した setup の行。導いた手順の行（予約へ）と、指したシナリオのトリガーの行（予約する。期待結果と事後条件は、指したシナリオの
// テストケースのもの）。前は「2. 「予約する」を行う」の1行で、ホームを表示したままのアプリで、起動から行うのか、いまの画面から
// 行うのかが読めなかった。
func TestExpandSetupRows(t *testing.T) {
	doc := renderDoc(buildSrc(t, expandSetupSrc), "scenario-tests")
	want := "| 1 | 予約がある一覧を見る | 「会員」が存在する | 1. 「予約する」を行う |  |  |\n" +
		"|  |  |  | 2. 予約へ | 1. 画面「予約」へ遷移する<br>2. 予約の画面 |  |\n" +
		"|  |  |  | 3. 予約する | 1. 予約した<br>2. 画面「ホーム」へ戻る | 予約がある |\n" +
		"|  |  |  | 4. 開く | 一覧 | 変わらない |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// 前の setup がアプリを閉じて終わるなら、指したシナリオのテストケースを、起動から書いてあるとおりに行える。展開しない。
func TestExpandSetupAsIs(t *testing.T) {
	src := strings.Replace(expandSetupSrc, `show "予約した"; go back`, `show "予約した"; go exit`, 1)
	doc := renderDoc(buildSrc(t, src), "scenario-tests")
	want := "| 1 | 予約がある一覧を見る | 「会員」が存在する | 1. 「予約する」を行う |  |  |\n" +
		"|  |  |  | 2. 「予約する」を行う |  |  |\n" +
		"|  |  |  | 3. 起動する |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}
