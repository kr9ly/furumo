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

// アプリの操作の表と、それを受けるentryの表のあいだでも比べ、ユースケースの組ごとに1つの警告にまとめる（2026-12-28）。
// サーバーのテストの仕様書には、アプリの操作のユースケースも、サーバーの側の行で載る。usecase の @note は、警告を消さず、
// 理由を添えて報告する（scenario の @note と同じ）。
func TestSameCasesAcrossUsecases(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape ネットワーク越し { fail 通信エラー }
system サーバー as ネットワーク越し {
  entry 受け付ける command by アプリ {
    describe "問い合わせを受け付ける"
    result 受付完了
  }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 入力 }
  screen 入力 {
    show "問い合わせの欄が表示される"
    on 送信ボタンを押す by 利用者 {
      call サーバー.受け付ける() {
        when result 受付完了 { show "送ったと表示される" }
        when fail 通信エラー { show "送れなかったと表示される" }
      }
    }
    on 再送信ボタンを押す by 利用者 {
      call サーバー.受け付ける() {
        when result 受付完了 { show "送ったと表示される" }
        when fail 通信エラー { show "送れなかったと表示される" }
      }
    }
  }
}
usecase 問い合わせを送る by 利用者 {
  from アプリ.入力.送信ボタンを押す
  case サーバー.受け付ける is 受付完了 { scenario 問い合わせを送る }
  case サーバー.受け付ける is 通信エラー { scenario 通信できずに送れない }
}
usecase 問い合わせを送り直す by 利用者 {
  from アプリ.入力.再送信ボタンを押す
  case サーバー.受け付ける is 受付完了 { scenario 問い合わせを送り直す }
  case サーバー.受け付ける is 通信エラー { scenario 送り直しても送れない }
}
usecase 問い合わせを受け付ける {NOTE
  from サーバー.受け付ける
  scenario 問い合わせを受け付ける
}
`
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
	// アプリの2つの操作は、サーバーには同じ呼び出しとして届くが、どちらもアプリの操作の表なので比べない。
	// entryの表は、同じ行を先に持つアプリの操作の表（問い合わせを送る）と組になり、ユースケースの組ごとに1つ
	got := find(strings.Replace(src, "NOTE", "", 1))
	if len(got) != 1 {
		t.Fatalf("警告が1つではない: %q", got)
	}
	want := `usecase "問い合わせを受け付ける" has test cases that are the same in every column (preconditions, steps, expected result, postconditions) as test cases of usecase "問い合わせを送る": in the spec for system "サーバー", case 1 of usecase "問い合わせを受け付ける" matches 1 of usecase "問い合わせを送る"`
	if !strings.Contains(got[0], want) {
		t.Errorf("%q が無い: %q", want, got)
	}
	// テスト設計仕様書とテストデータにも並ぶことを、決まった文で添える（2026-12-29）
	if docs := "the test design spec and the test data for the same system also show both when they have rows for these triggers."; !strings.Contains(got[0], docs) {
		t.Errorf("%q が無い: %q", docs, got[0])
	}
	got = find(strings.Replace(src, "NOTE", "\n  @note \"アプリの操作のテストとは別に、entryを直接呼ぶテストを残す\"", 1))
	if len(got) != 2 || got[1] != "アプリの操作のテストとは別に、entryを直接呼ぶテストを残す" {
		t.Errorf("@noteが添えられていない: %q", got)
	}
}
