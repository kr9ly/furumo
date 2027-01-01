package model

import (
	"strings"
	"testing"
)

// operationには、commandかqueryを、必ず書く。queryに、stateを変えるresultは書けない。
func TestOperationEffect(t *testing.T) {
	const head = "shape 遠い { fail 通信できない }\nsystem 決済 as 遠い {\n  entity 代金 { state 状態: 未払い | 払った }\n"
	cases := []struct {
		name, op, want string
	}{
		{"書いていない", "  operation 返金する { result 返金した }\n",
			`operation "返金する" needs command or query after its name. write command if the call changes something in the other system, or query if it only reads`},
		{"queryなのにmove", "  operation 払う query(代: 代金) { result 払った { move 代.状態: 未払い to 払った } }\n",
			`operation "払う" is a query, which only reads, but its result "払った" moves a state. write command instead`},
		{"commandにmoveは無くてよい", "  operation 返金する command { result 返金した }\n", ""},
	}
	for _, tc := range cases {
		var got []string
		for _, d := range build(t, head+tc.op+"}\n") {
			if strings.HasPrefix(d.Msg, "operation") {
				got = append(got, d.Msg)
			}
		}
		if tc.want == "" && len(got) > 0 || tc.want != "" && (len(got) != 1 || got[0] != tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// commandのoperationがあれば、moveが無くても、shapeのfailに not applied か maybe applied を求める。
func TestCommandNeedsApplied(t *testing.T) {
	src := "shape 遠い { fail 通信できない }\nsystem 決済 as 遠い {\n  operation 返金する command { result 返金した }\n}\n"
	found := false
	for _, d := range build(t, src) {
		found = found || strings.Contains(d.Msg, `fail "通信できない" needs not applied or maybe applied`)
	}
	if !found {
		t.Errorf("commandのoperationで、appliedを求めていない")
	}
	src = strings.Replace(src, "command", "query", 1)
	for _, d := range build(t, src) {
		if strings.Contains(d.Msg, "applied") {
			t.Errorf("queryだけなのに、appliedを求めた: %s", d.Msg)
		}
	}
}

// commandのoperationの呼び出しは、E2Eテストとサーバーのテストの仕様書の事後条件に「…の『…』を呼び出してある」と載る。
// 期待結果には載らない。queryの呼び出しは載らない。送信の文も「…に『…』を送ってある」で、形を揃える。
func TestCommandInPostcondition(t *testing.T) {
	src := `actor 人
shape 遠い { fail 通信できない not applied }
shape 中 { }
system 決済 as 遠い {
  describe "決済のサービス"
  operation 返金する command { describe "払われた代金を返金する"; result 返金した }
  operation 調べる query { describe "払われたかを調べる"; result 払われた; result 払われていない }
}
system 通知 as 遠い {
  describe "通知のサービス"
  operation 知らせる command { describe "返金したことを知らせる" }
}
system アプリ as 中 { }
system サーバー as 遠い {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 受付 | 取り消し済み }
  entry 取り消す command() by アプリ {
    given 注: 注文 "取り消す注文"
    when 注.状況 is 取り消し済み { result 取り消してあった }
    when 注.状況 is 受付 {
      call 決済.調べる() {
        when result 払われていない {
          result 取り消した
        }
        when result 払われた {
          call 決済.返金する() {
            when result 返金した {
              send 通知.知らせる()
              result 返金して取り消した
            }
            when fail 通信できない { fail 返金できない }
          }
        }
        when fail 通信できない { fail 返金できない }
      }
    }
  }
}
usecase 取り消す {
  from サーバー.取り消す
  case 注.状況 is 受付 {
    case 決済.調べる is 払われた {
      case 決済.返金する is 返金した { scenario 返金して取り消す }
      case 決済.返金する is 通信できない { scenario 返金できない }
    }
    case 決済.調べる is 払われていない { scenario 払う前に取り消す }
    case 決済.調べる is 通信できない { untested "起こせない" }
  }
  case 注.状況 is 取り消し済み { scenario もう取り消してある }
}
`
	m := buildSrc(t, src)
	for _, scope := range [][]string{nil, {"サーバー"}} {
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		doc := renderDoc(m, "scenario-tests")
		for _, want := range []string{
			"| 「返金して取り消した」を返す | - 決済のサービスの「払われた代金を返金する」を呼び出してある<br>- 通知のサービスに「返金したことを知らせる」を送ってある |",
			"| エラー「返金できない」を返す | 決済のサービスの「払われた代金を返金する」を呼び出してある |",
		} {
			if !strings.Contains(doc, want) {
				t.Errorf("範囲 %v: %q が無い:\n%s", scope, want, doc)
			}
		}
		if strings.Contains(doc, "「払われたかを調べる」を呼び出して") {
			t.Errorf("範囲 %v: queryの呼び出しを、頼んだこととして載せた:\n%s", scope, doc)
		}
		if strings.Contains(doc, "を呼び出す<br>") || strings.Contains(doc, "を送る<br>") {
			t.Errorf("範囲 %v: 範囲の外への呼び出しか送信を、期待結果に載せた:\n%s", scope, doc)
		}
	}
}

// entryにも、commandかqueryを、必ず書く。queryのentryは、move（呼ぶprocessの中も数える）も、commandの呼び出しも、
// idempotentも持てない。commandのentryに、moveは無くてよい。
func TestEntryEffect(t *testing.T) {
	const head = `shape 遠い { fail 通信できない not applied }
system 決済 as 遠い {
  operation 返金する command { result 返金した }
  operation 調べる query { result 払われた }
}
system アプリ as 遠い { }
system サーバー as 遠い {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 受付 | 済み }
  process 済ませる(注: 注文) { move 注.状況: 受付 to 済み }
`
	cases := []struct {
		name, entry string
		want        []string
	}{
		{"書いていない", "  entry 読む by アプリ { result 読んだ }\n",
			[]string{`entry "読む" needs command or query after its name. write command if the call changes something in this system or another, or query if it only reads`}},
		{"queryなのにprocessの中でmove", "  entry 済む query by アプリ {\n    given 注: 注文 \"その注文\"\n    when 注.状況 is 受付 { call 済ませる(注)\n      result 済んだ }\n    when 注.状況 is 済み { result 済んだ }\n  }\n",
			[]string{`entry "済む" is a query, which only reads, but it moves a state, counting the processes it calls. write command instead`}},
		{"queryなのにcommandを呼ぶ", "  entry 返す query by アプリ {\n    call 決済.返金する() {\n      when result 返金した { result 返した }\n      when fail 通信できない { fail 返せない }\n    }\n  }\n",
			[]string{`entry "返す" is a query, which only reads, but it calls "決済.返金する", which is a command. write command instead`}},
		{"queryにidempotent", "  entry 見る query by アプリ idempotent { result 見た }\n",
			[]string{`entry "見る" is a query, which only reads, so idempotent has no meaning. remove idempotent`}},
		{"commandにmoveは無くてよい", "  entry 数を変える command by アプリ { result 変えた }\n", nil},
		{"queryはqueryを呼べる", "  entry 確かめる query by アプリ {\n    call 決済.調べる() { when result 払われた { result 確かめた } }\n  }\n", nil},
	}
	for _, tc := range cases {
		var got []string
		for _, d := range build(t, head+tc.entry+"}\n") {
			if strings.HasPrefix(d.Msg, "entry") {
				got = append(got, d.Msg)
			}
		}
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
