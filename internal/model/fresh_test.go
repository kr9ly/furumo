package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// fresh の文は、画面の given を、まだ何もしていない別のレコードに付け替える（2026-12-28）。新しい番号のチャージは、
// 引数で渡した entry の中でも初期値（まだ受け付けていない）だけを読む。もう1度試す操作は、前と同じレコードを送る。
const freshSrc = `actor 会員
shape 端末の中 { }
shape 通信 { fail 通信エラー not applied }
system サーバー as 通信 {
  entity チャージ { state 状況: 未受付 { describe "その番号のチャージをまだ受け付けていない" } | 受付済み { describe "その番号のチャージを受け付けた" } }
  entry チャージする command(チャージ: チャージ) by アプリ {
    when チャージ.状況 is 未受付 { move チャージ.状況: 未受付 to 受付済み; result チャージ完了 }
    when チャージ.状況 is 受付済み { result チャージ済み }
  }
}
system アプリ as 端末の中 {
  on 起動する by 会員 { go replace チャージ }
  screen チャージ {
    given チャージ: サーバー.チャージ "この画面で送るチャージ"
    state チャージ状態: 入力中 { describe "会員が金額を入れている"; show "チャージボタンが表示される" }
                    | 送信中 { describe "アプリがチャージを送っている"; show "送信中と表示される" }
                    | 結果不明 { describe "アプリがチャージの結果を受け取れなかった"; show "もう1度試すボタンが表示される" }
                    | 完了 { describe "チャージが済んだ"; show "完了と表示される" }
    process 頼む() {
      call サーバー.チャージする(チャージ) {
        when result チャージ完了 { move チャージ状態: 送信中 to 完了 }
        when result チャージ済み { move チャージ状態: 送信中 to 完了 }
        when fail 通信エラー { move チャージ状態: 送信中 to 結果不明 }
      }
    }
    on チャージボタンを押す by 会員 {
      when チャージ状態 is 入力中 { fresh チャージ; move チャージ状態: 入力中 to 送信中; call 頼む() }
      when チャージ状態 is 送信中 | 結果不明 | 完了 { never "ボタンが無い" }
    }
    on もう1度試すボタンを押す by 会員 {
      when チャージ状態 is 結果不明 { move チャージ状態: 結果不明 to 送信中; call 頼む() }
      when チャージ状態 is 入力中 | 送信中 | 完了 { never "ボタンが無い" }
    }
  }
}
usecase チャージする by 会員 {
  from アプリ.チャージ.チャージボタンを押す {
    case サーバー.チャージする is チャージ完了 { scenario チャージする { e2e } }
    case サーバー.チャージする is 通信エラー { scenario 結果が分からない }
  }
  from アプリ.チャージ.もう1度試すボタンを押す {
    case サーバー.チャージする is チャージ完了 { scenario もう1度試してチャージする { e2e } }
    case サーバー.チャージする is チャージ済み { scenario もう1度試すと済んでいた { e2e } }
    case サーバー.チャージする is 通信エラー { scenario もう1度試しても分からない }
  }
}
`

func freshDoc(t *testing.T, src string, scope []string) string {
	t.Helper()
	m := buildSrc(t, src)
	if err := m.SetScope(scope); err != nil {
		t.Fatal(err)
	}
	var doc string
	for _, d := range m.ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		doc += string(data)
	}
	return doc
}

func TestFreshReadsUntouchedRecord(t *testing.T) {
	// 新しい番号なのに済んでいた、の case は、通る経路が無いのでエラーになる
	bad := strings.Replace(freshSrc, "    case サーバー.チャージする is 通信エラー { scenario 結果が分からない }", "    case サーバー.チャージする is チャージ済み { scenario 新しい番号なのに済んでいた }\n    case サーバー.チャージする is 通信エラー { scenario 結果が分からない }", 1)
	var msgs []string
	for _, d := range buildAll(t, bad) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, "no path matches this case") || !strings.Contains(all, "チャージ済み") {
		t.Errorf("付け替えたレコードが受け付け済みになる経路がある:\n%s", all)
	}
	srv := freshDoc(t, freshSrc, []string{"サーバー"})
	at := strings.Index(srv, "もう1度試してチャージする")
	if at < 0 {
		t.Fatalf("もう1度試すシナリオが無い:\n%s", srv)
	}
	if first := srv[:at]; strings.Contains(first, "その番号のチャージを受け付けた |") && strings.Contains(first, "「チャージ済み」を返す") {
		t.Errorf("新しい番号のチャージに、受け付けたチャージの事前条件がある:\n%s", first)
	}
	// もう1度試す操作は、前と同じレコードなので、受け付けた場合もある
	if !strings.Contains(srv[at:], "| その番号のチャージを受け付けた | 1. アプリがチャージする | 「チャージ済み」を返す |") {
		t.Errorf("もう1度試すと済んでいた行が無い:\n%s", srv)
	}
}

// E2Eテストでは、付け替えたレコードを、手順の前に用意するデータとして読まない。手順2の通信エラーは not applied なので、
// もう1度試したときに、そのレコードが受け付けた、は作れない。載せずに警告する（2026-12-28）。
func TestFreshE2E(t *testing.T) {
	var msgs []string
	for _, d := range buildAll(t, freshSrc) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, `scenario "もう1度試すと済んでいた": the steps derived for it and its path disagree`) {
		t.Errorf("食い違いの警告が無い:\n%s", all)
	}
	doc := freshDoc(t, freshSrc, nil)
	if strings.Contains(doc, "| もう1度試すと済んでいた |") {
		t.Errorf("作れないテストケースが載った:\n%s", doc)
	}
	if i := strings.Index(doc, "| もう1度試してチャージする |"); i < 0 || strings.Contains(doc[i:], "その番号のチャージをまだ受け付けていない |") {
		t.Errorf("もう1度試すテストケースに、付け替えたレコードのデータの事前条件がある:\n%s", doc)
	}
}

func TestFreshNeedsGiven(t *testing.T) {
	src := strings.Replace(freshSrc, "fresh チャージ;", "fresh 支払い;", 1)
	var msgs []string
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, `fresh "支払い": there is no given with this name`) {
		t.Errorf("given の無い名前を指しても、エラーにならない:\n%s", all)
	}
}

// fresh のあとの文の並びに、その given を渡す呼び出しが無ければ、付け替えが効かないので、エラーにする（2026-12-28）。
// when のブロックの中で fresh を書いて、ブロックの外で呼ぶ形。
func TestFreshWithoutCallIsError(t *testing.T) {
	src := strings.Replace(freshSrc, "when チャージ状態 is 入力中 { fresh チャージ; move チャージ状態: 入力中 to 送信中; call 頼む() }", "when チャージ状態 is 入力中 { fresh チャージ }\n      call 頼む()", 1)
	var msgs []string
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, `fresh "チャージ" has no effect: no call after it in the same block passes "チャージ"`) {
		t.Errorf("付け替えが効かない書き方が、エラーにならない:\n%s", all)
	}
}

// E2Eテストでは、付け替えたレコードの state を、トリガーの行の事前条件に書かない。サーバーのテストでは書く（2026-12-28）。
func TestFreshPreconditionByScope(t *testing.T) {
	const pre = "| その番号のチャージをまだ受け付けていない | 2. チャージボタンを押す |"
	if doc := freshDoc(t, freshSrc, nil); strings.Contains(doc, pre) {
		t.Errorf("E2Eテストの事前条件に、付け替えたレコードの値がある:\n%s", doc)
	}
	if doc := freshDoc(t, freshSrc, []string{"サーバー"}); !strings.Contains(doc, "| その番号のチャージをまだ受け付けていない | 1. アプリがチャージする |") {
		t.Errorf("サーバーのテストの事前条件に、付け替えたレコードの値が無い:\n%s", doc)
	}
}
