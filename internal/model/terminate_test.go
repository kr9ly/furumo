package model

import (
	"strings"
	"testing"
)

// 呼び出しを待っている途中に、アプリが終了する。アプリの entity が exit keep なら、処理の途中の値が残る。
// 書いた操作では作れない値なので、手順は、応答が届く前のアプリの強制終了を使う。閉じる操作（go exit）を書いていても、
// 閉じる操作は画面が無いあいだは行えないので、同じ手順になる。
const terminateSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない not applied }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 同期する command { result 同期できた }
}
system アプリ as 端末の中 {
  entity 端末 exit keep { external "この題材の操作では作らない"
    state 同期: 未 { describe "同期していない" }
              | 同期中 { describe "同期している途中"; transient }
              | 済 { describe "同期した" }
  }
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  on 同期する by 利用者 {
    describe "通知から同期する"
    given 端末: 端末 "この端末"
    when 端末.同期 is 未 {
      move 端末.同期: 未 to 同期中
      call サーバー.同期する() {
        when result 同期できた { move 端末.同期: 同期中 to 済 }
        when fail 届かない { move 端末.同期: 同期中 to 未 }
      }
    }
    when 端末.同期 is 同期中 | 済 { ignore }
  }
  screen ホーム {
    describe "ホームの画面"
    show "ホーム"
  }
}
usecase 同期する by 利用者 {
  from アプリ.同期する
  case 端末.同期 is 未 { scenario 同期する }
  case 端末.同期 is 同期中 { scenario 同期の途中で終了したあとに同期する }
  case 端末.同期 is 済 { scenario 同期したあとに同期する }
}
`

func TestStepsTerminateWhileWaiting(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"閉じる操作が無い", terminateSrc},
		{"閉じる操作がある", strings.Replace(terminateSrc, `    show "ホーム"`, `    show "ホーム"`+"\n"+`    on 閉じる by 利用者 { describe "閉じる"; go exit }`, 1)},
	} {
		for _, d := range buildAll(t, tc.src) {
			if strings.Contains(d.Msg, `"同期の途中で終了したあとに同期する" could not be derived`) {
				t.Errorf("%s: 導けないと警告した: %s", tc.name, d.Msg)
			}
		}
		m := buildSrc(t, tc.src)
		found := false
		for _, sq := range m.seqs {
			if sq.scen.Name != "同期の途中で終了したあとに同期する" {
				continue
			}
			found = true
			lines, ok := m.stepsOf(sq)
			want := "利用者が通知から同期する / 応答が届く前に、アプリを強制終了する / 利用者が通知から同期する"
			if got := stepsText(lines); !ok || got != want {
				t.Errorf("%s: 手順=%q（導けた=%v）、want %q", tc.name, got, ok, want)
				continue
			}
			// 強制終了の行は、アクターの操作ではない。主語を書かず、見えるもの（期待結果）も無い
			if l := lines[1]; l.Actor != "" || len(l.Shows) > 0 || l.On != nil {
				t.Errorf("%s: 強制終了の行に、アクターか見えるものがある: %+v", tc.name, l)
			}
		}
		if !found {
			t.Fatalf("%s: scenarioが無い", tc.name)
		}
	}
}

// 画面を作らないsystemの直下の操作（通知から同期する）が、画面が無いまま呼び出しを待つ。手順の探索は、応答を受け取って続きを読み、
// そのあとに、systemの直下の操作を続けて起こせる。go back で画面が無くなった状態は、閉じたものとして読まない（見本で検証する）。
func TestStepsResponseWithoutScreen(t *testing.T) {
	m := buildSrc(t, terminateSrc)
	for _, d := range buildAll(t, terminateSrc) {
		if strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("導けないと警告した: %s", d.Msg)
		}
	}
	found := false
	for _, sq := range m.seqs {
		if sq.scen.Name != "同期したあとに同期する" {
			continue
		}
		found = true
		lines, ok := m.stepsOf(sq)
		want := "利用者が通知から同期する / 利用者が通知から同期する"
		if got := stepsText(lines); !ok || got != want {
			t.Errorf("手順=%q（導けた=%v）、want %q", got, ok, want)
		}
	}
	if !found {
		t.Fatal("scenarioが無い")
	}
}

// 強制終了を使っても導けないとき、画面のあるsystemでは、警告にそう書く。
func TestStepsUnderivedMentionsTermination(t *testing.T) {
	src := `
actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム { describe "ホームの画面"; show "ホーム" }
  screen 設定 {
    describe "設定の画面"
    show "設定"
    on 保存する by 利用者 { describe "保存する"; show "保存した" }
  }
}
usecase 保存する by 利用者 {
  from アプリ.設定.保存する
  scenario 保存する
}
`
	var msg string
	for _, d := range buildAll(t, src) {
		if strings.Contains(d.Msg, "could not be derived") {
			msg = d.Msg
		}
	}
	if !strings.Contains(msg, "no sequence of actor operations, with or without the app being terminated in between, was found") {
		t.Errorf("警告の文が違う: %q", msg)
	}
}
