package model

import (
	"strings"
	"testing"
)

// 経路で分かっているレコードは、ほかのentryの集合の候補になる。集合に含まれると分かれば、「1件も無い」の経路は通らず、
// 「1件以上ある」の事前条件は書かない。
func TestKnownRecordsInSets(t *testing.T) {
	const src = `actor 社員
shape 遠い { }
system サーバー as 遠い {
  entity 会員 { external "別で登録する" }
  entity 予約 {
    references 会員: 会員 [1] "予約した会員"
    unique 会員
  }
  entry 予約する command by アプリ {
    given 会員: 会員 "予約する社員"
    given 予約: 予約 [0..1] "予約する社員の予約" { 会員 is 会員 }
    when 予約 is not null { result 予約した }
    when 予約 is null {
      create 予約 { 会員 = 会員 }
      result 予約した
    }
  }
  entry 調べる query by アプリ {
    given 会員: 会員 "予約を調べる社員"
    given 自分の予約: 予約 [*] "社員の予約" { 会員 is 会員 }
    when any 自分の予約 { result 予約あり }
    when none 自分の予約 { result 予約なし }
  }
}
system アプリ as 遠い {
  on 予約ボタンを押す by 社員 {
    call サーバー.予約する() {
      when result 予約した {
        call サーバー.調べる() {
          when result 予約あり { show "一覧が表示される" }
          when result 予約なし { show "無いと表示される" }
        }
      }
    }
  }
}
usecase 予約する by 社員 {
  from アプリ.予約ボタンを押す {
    case サーバー.調べる is 予約あり { scenario 予約して見る }
`
	doc := func(extra string) (string, string) {
		var msgs []string
		for _, d := range build(t, src+extra+"  }\n}\n") {
			msgs = append(msgs, d.Msg)
		}
		return renderScoped(t, src+extra+"  }\n}\n", "サーバー", (*Model).testsDoc), strings.Join(msgs, "\n")
	}
	got, msgs := doc("")
	if strings.Contains(got, "社員の予約」が1件") {
		t.Errorf("分かっているレコードで決まる集合の条件が、事前条件にある:\n%s\n%s", got, msgs)
	}
	_, msgs = doc("    case サーバー.調べる is 予約なし { scenario 予約したのに無い }\n")
	if !strings.Contains(msgs, "no path matches this case") {
		t.Errorf("作ったレコードがあるのに、「1件も無い」の経路がある:\n%s", msgs)
	}
}
