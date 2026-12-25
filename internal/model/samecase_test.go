package model

import (
	"strings"
	"testing"
)

// 全部の列が同じテストケースが、別のシナリオにあれば、警告する。アプリのテストだけの違い（失敗のあとに押したか）で分けた
// シナリオは、サーバーのテストでは同じテストになる。@noteを書いたシナリオの警告は、理由を添えて残る。
func TestSameCasesNoted(t *testing.T) {
	src := strings.Replace(e2eSrc, `      when 表示 is まだ | 読み込み中 | 済み | 取り消し中 | 失敗 { ignore }
      when 表示 is 待ち {
        move 表示: 待ち to 取り消し中`, `      when 表示 is まだ | 読み込み中 | 済み | 取り消し中 { ignore }
      when 表示 is 待ち | 失敗 {
        move 表示: 待ち | 失敗 to 取り消し中`, 1)
	src = strings.Replace(src, `  case 表示 is まだ | 読み込み中 | 済み | 取り消し中 | 失敗 { untested "押しても何も起きない" }`, `  case 表示 is 失敗 {
    case サーバー.取り消す is 取り消した | 取り消してあった { scenario 失敗のあとに取り消す NOTE }
    case サーバー.取り消す is 通信できない { untested "題材の外" }
  }
  case 表示 is まだ | 読み込み中 | 済み | 取り消し中 { untested "押しても何も起きない" }`, 1)
	src = strings.Replace(src, " MARK", "", 1)
	find := func(src string) []string {
		var out []string
		for _, d := range buildAll(t, src) {
			if strings.Contains(d.Msg, "same in every column") {
				out = append(out, d.Error())
				for _, a := range d.Annotations {
					out = append(out, a.Text)
				}
			}
		}
		return out
	}
	got := find(strings.Replace(src, " NOTE", "", 1))
	if len(got) != 1 {
		t.Fatalf("指摘が1つではない: %q", got)
	}
	for _, want := range []string{`scenario "失敗のあとに取り消す"`, `of scenario "注文を取り消す"`, `in the spec for system "サーバー", case 3-1 matches 1-1, 3-2 matches 1-2`} {
		if !strings.Contains(got[0], want) {
			t.Errorf("%q が無い: %s", want, got[0])
		}
	}
	if strings.Contains(got[0], "アプリ") || strings.Contains(got[0], "end-to-end") {
		t.Errorf("アプリの側とE2Eテストでは、事前条件か手順が違うはず: %s", got[0])
	}
	got = find(strings.Replace(src, " NOTE", ` { @note "サーバーには、前に失敗したかが届かない" }`, 1))
	if len(got) != 2 || got[1] != "サーバーには、前に失敗したかが届かない" {
		t.Errorf("@noteが添えられていない: %q", got)
	}
}
