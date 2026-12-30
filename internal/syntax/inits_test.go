package syntax

import (
	"strings"
	"testing"
)

// create の { } には、時刻と文字列の定数を書ける。
func TestInitConstants(t *testing.T) {
	const src = `actor 利用者
shape ネットワーク越し { }
system サーバー as ネットワーク越し {
  entity 予約 { state 状態: 受付 { describe "受付" } }
  entry 登録する command by 利用者 {
    describe "登録する"
    create 予約: 予約 "予約" { 時刻 = 23:59; 名前 = "窓側"; 人数 = 2; 状態 = 受付 }
    result 登録完了
  }
}
`
	f, errs := Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	var got []string
	for _, d := range f.Items {
		sys, ok := d.(*System)
		if !ok {
			continue
		}
		for _, it := range sys.Items {
			if e, ok := it.(*Entry); ok {
				for _, st := range e.Body {
					if c, ok := st.(*Create); ok {
						for _, in := range c.Inits {
							s := in.Name + "=" + in.Value
							if in.Str != nil {
								s += " str:" + *in.Str
							}
							got = append(got, s)
						}
					}
				}
			}
		}
	}
	const want = `時刻=23:59|名前="窓側" str:窓側|人数=2|状態=受付`
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("%s\nwant %s", s, want)
	}
}
