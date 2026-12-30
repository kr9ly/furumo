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

// create の { } の右辺が名前か定数1つで終わらなければ、式として読む。
func TestInitOperands(t *testing.T) {
	const src = `actor 利用者
shape ネットワーク越し { }
system サーバー as ネットワーク越し {
  entity 明細 { state 状態: 受付 { describe "受付" } }
  entry 追加する command by 利用者 {
    describe "追加する"
    create 明細: 明細 "明細" { 行番号 = 入力の行番号 + 1; 元 = 注文.行番号; 数 = 2 状態 = 受付, 名前 = 入力の名前
      値 = 1 - 1 }
    result 追加完了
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
			trigger, ok := it.(*Entry)
			if !ok {
				continue
			}
			for _, s := range trigger.Body {
				c, ok := s.(*Create)
				if !ok {
					continue
				}
				for _, in := range c.Inits {
					v := in.Name + "=" + in.Value
					if in.Operand != nil {
						v += " (式)"
					}
					got = append(got, v)
				}
			}
		}
	}
	want := "行番号=入力の行番号 + 1 (式), 元=注文.行番号 (式), 数=2, 状態=受付, 名前=入力の名前, 値=1 - 1 (式)"
	if g := strings.Join(got, ", "); g != want {
		t.Errorf("got %s", g)
	}
}

// 条件で選ぶ given の条件の相手に、「given の名前.項目の名前」を書ける。
func TestGivenConditionOtherItem(t *testing.T) {
	const src = `actor 利用者
shape ネットワーク越し { }
system サーバー as ネットワーク越し {
  entity 明細 { state 状態: 受付 { describe "受付" } }
  entry 見る command by 利用者 {
    describe "見る"
    given 他: 明細 [0..1] { 枝番 is 明細.枝番 and 行番号 is 1 }
    result 完了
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
			if trigger, ok := it.(*Entry); ok {
				for _, s := range trigger.Body {
					if g, ok := s.(*Given); ok {
						for _, c := range g.Where {
							got = append(got, c.Field+"="+c.Name)
						}
					}
				}
			}
		}
	}
	if g := strings.Join(got, ", "); g != "枝番=明細.枝番, 行番号=1" {
		t.Errorf("got %s", g)
	}
}
