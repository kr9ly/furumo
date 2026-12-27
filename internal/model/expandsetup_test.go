package model

import (
	"strings"
	"testing"
)

// 予約の画面で予約すると、ホームへ戻る。setup で予約を2回してから一覧を開く。1つ目の setup が終わると、アプリはホームを表示したまま。
// 2つ目の setup の指したシナリオの手順（起動する、予約へ、予約する）は、起動から始まるので、そのままは行えない。
const expandSetupSrc = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 会員 { state 有無: 無い { describe "予約が無い" } | 有る { describe "予約がある" } }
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
	expandSetups = true
	defer func() { expandSetups = false }()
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
