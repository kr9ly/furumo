package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const collSpec = `actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system グループサーバー as ネットワーク越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
    references グループ: グループ [*] "会員が入っているグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
    references 会員: 会員 [*] inverse グループ "グループに入っている会員"
  }
  decision 判定する() {
    describe "表彰するかを決める"
    result 表彰する
    result しない
  }
  entry 表彰する command by 管理者 {
    describe "ポイントの多い会員がいるグループを表彰する"
    given 対象: グループ "表彰するグループ"
    call 判定する() {
      when result 表彰する { result 表彰した }
      when result しない { fail 対象でない }
    }
  }
  entry グループに入れる command by 管理者 {
    describe "会員をグループに入れる"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    when 先.状態 is 削除済み { fail 削除済みのグループ }
    when 先.状態 is 有効 {
      when any 会員.グループ is 先 { fail 入っている }
      when none 会員.グループ is 先 { add 先 to 会員.グループ; result 入れた }
    }
  }
  entry グループから外す command by 管理者 {
    describe "会員をグループから外す"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 入っていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 外した }
  }
  entry 会員がいないグループを消す command by 管理者 {
    describe "会員のいないグループを消す"
    given 消す: グループ "消すグループ"
    when 消す.状態 is 削除済み { fail 削除済みのグループ }
    when 消す.状態 is 有効 {
      when any 消す.会員 { fail 会員がいる }
      when none 消す.会員 { move 消す.状態: 有効 to 削除済み; result 消した }
    }
  }
}
usecase グループに入れる by 管理者 {
  from グループサーバー.グループに入れる {
    case 先.状態 is 削除済み { scenario 削除済みのグループには入れられない }
    case 先.状態 is 有効 {
      case any 会員.グループ is 先 { scenario 入っているグループには入れられない }
      case none 会員.グループ is 先 { scenario 会員をグループに入れる }
    }
  }
}
usecase グループから外す by 管理者 {
  from グループサーバー.グループから外す {
    case none 会員.グループ is 元 { scenario 入っていないグループからは外せない }
    case any 会員.グループ is 元 { scenario 会員をグループから外す }
  }
}
usecase 会員がいないグループを消す by 管理者 {
  from グループサーバー.会員がいないグループを消す {
    case 消す.状態 is 削除済み { scenario 削除済みのグループは消せない }
    case 消す.状態 is 有効 {
      case any 消す.会員 { scenario 会員がいるグループは消せない }
      case none 消す.会員 { scenario 会員のいないグループを消す }
    }
  }
}

values 表彰 {
  item ポイント: int 0..1000 of グループサーバー.会員 { describe "会員のポイント"; example 50 }
  グループサーバー.判定する is 表彰する when count 対象.会員 >= 3
  グループサーバー.判定する is しない when not (count 対象.会員 >= 3)
}
usecase 表彰する by 管理者 {
  from グループサーバー.表彰する { scenario 表彰する }
}
`

func collDoc(t *testing.T, src string) string {
	t.Helper()
	return renderTestDataScope(t, loadRefundWith(t, src), []string{"グループサーバー"})
}

// 多重度 * の関連端の先は、一覧として、件数と、any と all と sum で読む。
func TestRelationCollection(t *testing.T) {
	doc := collDoc(t, collSpec)
	if !strings.Contains(doc, "「表彰するグループ」の会員が3件") {
		t.Errorf("件数の行が無い:\n%s", doc)
	}
	points := strings.Replace(collSpec, "values 表彰 {", "assume ポイント <= 500\nvalues 表彰 {", 1)
	points = strings.Replace(points, "  item ポイント", "  item 上限: int 0..10 { describe \"上限\" }\n  item ポイント", 1)
	points = strings.ReplaceAll(points, "count 対象.会員 >= 3", "any 対象.会員.ポイント >= 100")
	i := strings.Index(points, "  item ポイント")
	j := strings.Index(points[i:], "\n") + i + 1
	item := points[i:j]
	points = points[:i] + points[j:]
	points = strings.Replace(points, "assume ポイント <= 500", strings.TrimSpace(item)+"\nassume ポイント <= 500", 1)
	points = strings.Replace(points, "  item 上限: int 0..10 { describe \"上限\" }\n", "", 1)
	doc = collDoc(t, points)
	if !strings.Contains(doc, "「表彰するグループ」の会員（ポイント）") || !strings.Contains(doc, "(100)") {
		t.Errorf("要素の値の列が無い:\n%s", doc)
	}
	if strings.Contains(doc, "(1000)") {
		t.Errorf("assume が集合の中のレコードに当たっていない:\n%s", doc)
	}
}

// 「none 端」と決めた経路では、件数は0。
func TestRelationCollectionNone(t *testing.T) {
	src := strings.Replace(collSpec, `    call 判定する() {
      when result 表彰する { result 表彰した }
      when result しない { fail 対象でない }
    }`, `    when none 対象.会員 {
      call 判定する() {
        when result 表彰する { result 表彰した }
        when result しない { fail 対象でない }
      }
    }
    when any 対象.会員 { fail 会員がいる }`, 1)
	src = strings.Replace(src, `from グループサーバー.表彰する { scenario 表彰する }`, `from グループサーバー.表彰する {
    case none 対象.会員 { scenario 表彰する }
    case any 対象.会員 { scenario 会員がいれば表彰しない }
  }`, 1)
	doc := collDoc(t, src)
	if strings.Contains(doc, "会員が3件") || !strings.Contains(doc, "実行不可能") {
		t.Errorf("会員のいない経路に、3件の行がある:\n%s", doc)
	}
}

// 集合の中に当てられない形は、エラーにする。
func TestRelationCollectionUnsupported(t *testing.T) {
	src := strings.Replace(collSpec, "count 対象.会員 >= 3", "any 対象.会員.ポイント >= 100", 2)
	for _, c := range []struct{ from, to, want string }{
		{"example 50 }", "example 50; unique }", "reads a unique item of each record"},
		{"values 表彰 {", "item 級: int 0..9 of グループサーバー.会員 { describe \"級\" }\nassume 会員.状態 is 有効 implies 級 >= 1\nvalues 表彰 {", "cannot be applied to each record"},
	} {
		var got []string
		for _, d := range build(t, strings.Replace(src, c.from, c.to, 1)) {
			if !d.Note {
				got = append(got, d.Msg)
			}
		}
		if !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("want %q, got %v", c.want, got)
		}
	}
}

// 「any 端 is given」と決めた経路では、集合の中に、その given のレコードがある。
func TestRelationCollectionMember(t *testing.T) {
	src := strings.Replace(collSpec, "when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 外した }", `when any 会員.グループ is 元 {
      call 残せる() {
        when result 残せる { remove 元 from 会員.グループ; result 外した }
        when result 残せない { fail 定員 }
      }
    }`, 1)
	src = strings.Replace(src, "  decision 判定する() {", `  decision 残せる() {
    describe "外してよいか"
    result 残せる
    result 残せない
  }
  decision 判定する() {`, 1)
	src += `values 外す {
  item 定員: int 0..1000 of グループサーバー.グループ { describe "定員" }
  グループサーバー.残せる is 残せる when 元.定員 >= 100 and all 会員.グループ.定員 < 100
  グループサーバー.残せる is 残せない when not (元.定員 >= 100 and all 会員.グループ.定員 < 100)
}
`
	doc := collDoc(t, src)
	if !strings.Contains(doc, "| 2-1 | 2-1-a | 実行不可能 |") {
		t.Errorf("「削除するグループ」が集合の中にあるのに、定員の条件が両立する行がある:\n%s", doc)
	}
}

// 「all 端 is given」と決めた経路では、集合の中の全部が、その given のレコード。
func TestRelationCollectionAll(t *testing.T) {
	src := strings.Replace(collSpec, `    when none 会員.グループ is 元 { fail 入っていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 外した }`, `    when all 会員.グループ is 元 {
      call 残せる() {
        when result 残せる { result 外した }
        when result 残せない { fail 定員 }
      }
    }`, 1)
	src = strings.Replace(src, `    case none 会員.グループ is 元 { scenario 入っていないグループからは外せない }
    case any 会員.グループ is 元 { scenario 会員をグループから外す }`, `    case all 会員.グループ is 元 { scenario 会員をグループから外す }`, 1)
	src = strings.Replace(src, "  decision 判定する() {", `  decision 残せる() {
    describe "外してよいか"
    result 残せる
    result 残せない
  }
  decision 判定する() {`, 1)
	src += `values 外す {
  item 定員: int 0..1000 of グループサーバー.グループ { describe "定員" }
  グループサーバー.残せる is 残せる when 元.定員 >= 100 and any 会員.グループ.定員 < 100
  グループサーバー.残せる is 残せない when not (元.定員 >= 100 and any 会員.グループ.定員 < 100)
}
`
	doc := collDoc(t, src)
	if !strings.Contains(doc, "| 1-1 | 1-1-a | 実行不可能 |") {
		t.Errorf("集合の全部が「削除するグループ」なのに、定員の違う行がある:\n%s", doc)
	}
}

// 持ち主が別の given の端は、同じレコードか分からないので、変えたあとに読むとエラーにする。
func TestRelationCollectionStale(t *testing.T) {
	for _, read := range []string{"別.グループ"} {
		src := strings.Replace(collSpec, "given 先: グループ \"追加先のグループ\"", "given 先: グループ \"追加先のグループ\"\n    given 別: 会員 \"別の会員\"", 1)
		src = strings.Replace(src, "add 先 to 会員.グループ; result 入れた }", `add 先 to 会員.グループ
        call 上限() {
          when result 内 { result 入れた }
          when result 超え { fail 超えた }
        }
      }`, 1)
		src = strings.Replace(src, "  decision 判定する() {", `  decision 上限() {
    describe "所属の上限を超えたか"
    result 内
    result 超え
  }
  decision 判定する() {`, 1)
		src += "values 上限値 {\n  グループサーバー.上限 is 内 when count " + read + " <= 3\n  グループサーバー.上限 is 超え when not (count " + read + " <= 3)\n}\n"
		var got []string
		for _, d := range build(t, src) {
			if !d.Note {
				got = append(got, d.Msg)
			}
		}
		if !strings.Contains(strings.Join(got, "\n"), "changes it before the call") {
			t.Errorf("%s: got %v", read, got)
		}
	}
}

// add と remove のあとの呼び出しは、呼び出しの時点の集合で分かれる。表には変える前の値を書き、名前に「〜の追加後の」を付ける。
func TestRelationCollectionAfterChange(t *testing.T) {
	src := strings.Replace(collSpec, "add 先 to 会員.グループ; result 入れた }", `add 先 to 会員.グループ
        call 上限() {
          when result 内 { result 入れた }
          when result 超え { fail 超えた }
        }
      }`, 1)
	src = strings.Replace(src, "when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 外した }", `when any 会員.グループ is 元 {
      remove 元 from 会員.グループ
      call 上限() {
        when result 内 { result 外した }
        when result 超え { fail 超えた }
      }
    }`, 1)
	src = strings.Replace(src, "  decision 判定する() {", `  decision 上限() {
    describe "所属の上限を超えたか"
    result 内
    result 超え
  }
  decision 判定する() {`, 1)
	src += "values 上限値 {\n  グループサーバー.上限 is 内 when count 会員.グループ <= 3\n  グループサーバー.上限 is 超え when not (count 会員.グループ <= 3)\n}\n"
	doc := collDoc(t, src)
	for _, want := range []string{
		"「追加先のグループ」の追加後の「追加する会員」のグループが3件 | 2件 |",
		"「削除するグループ」の削除後の「削除する会員」のグループが3件 | 4件 |",
		"「削除するグループ」の削除後の「削除する会員」のグループが0件 | 1件 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
}

// 「all 端 is given」の経路で足したあとの集合は、given と足したレコードだけ。変える前の件数は1以下。
func TestRelationCollectionAllThenAdd(t *testing.T) {
	src := strings.Replace(collSpec, "when none 会員.グループ is 先 { add 先 to 会員.グループ; result 入れた }", `when all 会員.グループ is 元 {
        add 先 to 会員.グループ
        call 上限() {
          when result 内 { result 入れた }
          when result 超え { fail 超えた }
        }
      }`, 1)
	src = strings.Replace(src, "    given 先: グループ \"追加先のグループ\"\n", "    given 先: グループ \"追加先のグループ\"\n    given 元: グループ \"元のグループ\"\n", 1)
	src = strings.Replace(src, "case none 会員.グループ is 先 {", "case all 会員.グループ is 元 {", 1)
	src = strings.Replace(src, "  decision 判定する() {", `  decision 上限() {
    describe "所属の上限を超えたか"
    result 内
    result 超え
  }
  decision 判定する() {`, 1)
	src += "values 上限値 {\n  グループサーバー.上限 is 内 when count 会員.グループ <= 2\n  グループサーバー.上限 is 超え when not (count 会員.グループ <= 2)\n}\n"
	doc := collDoc(t, src)
	for _, want := range []string{"の追加後の「追加する会員」のグループが2件 | 1件 |", "実行不可能"} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
}

// 要素を読む条件は、「〜の追加後に、」を文の先頭に置く（名前に付けると、足すレコードの条件に読める）。
func TestRelationCollectionAfterChangeElements(t *testing.T) {
	src := strings.Replace(collSpec, "add 先 to 会員.グループ; result 入れた }", `add 先 to 会員.グループ
        call 上限() {
          when result 内 { result 入れた }
          when result 超え { fail 超えた }
        }
      }`, 1)
	src = strings.Replace(src, "  decision 判定する() {", `  decision 上限() {
    describe "所属の上限を超えたか"
    result 内
    result 超え
  }
  decision 判定する() {`, 1)
	src += "values 上限値 {\n  item 定員: int 0..1000 of グループサーバー.グループ { describe \"定員\" }\n  グループサーバー.上限 is 内 when any 会員.グループ.定員 >= 100\n  グループサーバー.上限 is 超え when not (any 会員.グループ.定員 >= 100)\n}\n"
	doc := collDoc(t, src)
	want := "「追加先のグループ」の追加後に、「追加する会員」のグループに、定員が99のグループが1件以上ある"
	if !strings.Contains(doc, want) {
		t.Errorf("行が無い: %s\n%s", want, doc)
	}
}

// 2件足したあとは、件数は2以上で、2件の行の足す前の件数は0。
func TestRelationCollectionTwoChanges(t *testing.T) {
	src := strings.Replace(collSpec, "given 先: グループ \"追加先のグループ\"", "given 先: グループ \"追加先のグループ\"\n    given 先2: グループ \"2つ目のグループ\"", 1)
	i := strings.Index(src, "      when any 会員.グループ is 先 { fail 入っている }")
	j := strings.Index(src, "  entry グループから外す")
	src = src[:i] + `      when 先 is 先2 { fail 入っている }
      when 先 is not 先2 {
        when any 会員.グループ is 先 { fail 入っている }
        when none 会員.グループ is 先 {
          when any 会員.グループ is 先2 { fail 入っている }
          when none 会員.グループ is 先2 {
            add 先 to 会員.グループ; add 先2 to 会員.グループ
            call 上限() {
              when result 内 { result 入れた }
              when result 超え { fail 超えた }
            }
          }
        }
      }
    }
  }
` + src[j:]
	src = strings.Replace(src, "  decision 判定する() {", `  decision 上限() {
    describe "所属の上限を超えたか"
    result 内
    result 超え
  }
  decision 判定する() {`, 1)
	i = strings.Index(src, "      case any 会員.グループ is 先 { scenario 入っているグループには入れられない }")
	j = strings.Index(src, "usecase グループから外す")
	src = src[:i] + `      case 先 is 先2 { scenario 同じグループは2つ指定できない }
      case 先 is not 先2 {
        case any 会員.グループ is 先 { scenario 入っているグループには入れられない }
        case none 会員.グループ is 先 {
          case any 会員.グループ is 先2 { scenario 2つ目のグループに入っている }
          case none 会員.グループ is 先2 { scenario 会員をグループに入れる }
        }
      }
    }
  }
}
` + src[j:]
	src += "values 上限値 {\n  グループサーバー.上限 is 内 when count 会員.グループ <= 2\n  グループサーバー.上限 is 超え when not (count 会員.グループ <= 2)\n}\n"
	doc := collDoc(t, src)
	for _, want := range []string{"の追加のあとの「追加する会員」のグループが2件。「追加先のグループ」が「2つ目のグループ」とは別のレコード | 0件 |", "グループが3件。「追加先のグループ」が「2つ目のグループ」とは別のレコード | 1件 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
}

// 関連端の move のあとで読む逆方向の集合は、指す先の given の集合にレコードを足し引きする。2つの given が別のレコードかは、条件で言う。
const moveSpec = `actor 管理者
shape ネットワーク越し { fail 届かない not applied }
system S as ネットワーク越し {
  describe "サーバー"
  entity 会員 { external "この題材の操作では作らない"
    references 所属: グループ [0..1] "所属するグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    references 会員: 会員 [*] inverse 所属 "所属する会員"
  }
  decision 上限() {
    describe "上限を超えたか"
    result 内
    result 超え
  }
  entry 移す command by 管理者 {
    describe "会員を移す"
    given 会員: 会員 "移す会員"
    given 先: グループ "移す先"
    given 元: グループ "移す前のグループ"
    when 元 is 先 { fail 同じグループ }
    when 元 is not 先 {
      when 会員.所属 is not 元 { fail 所属が違う }
      when 会員.所属 is 元 {
        move 会員.所属: 元 to 先
        call 上限() {
          when result 内 { result 移した }
          when result 超え { fail 超えた }
        }
      }
    }
  }
}
values V {
  S.上限 is 内 when count 先.会員 <= 3
  S.上限 is 超え when not (count 先.会員 <= 3)
}
usecase U by 管理者 {
  from S.移す {
    case 元 is 先 { scenario 同じグループへは移せない }
    case 元 is not 先 {
      case 会員.所属 is not 元 { scenario 所属が違う }
      case 会員.所属 is 元 { scenario 移す }
    }
  }
}
`

func TestRelationCollectionAfterMove(t *testing.T) {
	for _, c := range []struct{ read, want string }{
		{"先", "「移す会員」の追加後の「移す先」の会員が3件。「移す前のグループ」が「移す先」とは別のレコード | 2件 |"},
		{"元", "「移す会員」の削除後の「移す前のグループ」の会員が0件。「移す前のグループ」が「移す先」とは別のレコード | 1件 |"},
	} {
		doc := renderTestDataScope(t, loadRefundWith(t, strings.ReplaceAll(moveSpec, "count 先.会員 <= 3", "count "+c.read+".会員 <= 3")), []string{"S"})
		if !strings.Contains(doc, c.want) {
			t.Errorf("行が無い: %s\n%s", c.want, doc)
		}
	}
}

// 名前が3つ以上の集合は、途中の関連端の先が、変化させた given と同じレコードかを、条件で決める。
const deepSpec = `actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system グループサーバー as ネットワーク越し {
  describe "会員とグループを管理するサーバー"
  entity 社員 { external "この題材の操作では作らない"
    references 本人: 会員 [1] "本人の会員"
  }
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
    references グループ: グループ [*] "会員が入っているグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
    references 会員: 会員 [*] inverse グループ "グループに入っている会員"
  }
  decision 上限() {
    describe "所属の上限を超えたか"
    result 内
    result 超え
  }
  decision 判定する() {
    describe "表彰するかを決める"
    result 表彰する
    result しない
  }
  entry 表彰する command by 管理者 {
    describe "ポイントの多い会員がいるグループを表彰する"
    given 対象: グループ "表彰するグループ"
    call 判定する() {
      when result 表彰する { result 表彰した }
      when result しない { fail 対象でない }
    }
  }
  entry グループに入れる command by 管理者 {
    describe "会員をグループに入れる"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    given 社員: 社員 "担当の社員"
    when 先.状態 is 削除済み { fail 削除済みのグループ }
    when 先.状態 is 有効 {
      when any 会員.グループ is 先 { fail 入っている }
      when none 会員.グループ is 先 {
        when 社員.本人 is not 会員 { fail 本人でない }
        when 社員.本人 is 会員 { add 先 to 会員.グループ; call 上限() { when result 内 { result 入れた } when result 超え { fail 超えた } } }
      }
    }
  }
  entry グループから外す command by 管理者 {
    describe "会員をグループから外す"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 入っていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 外した }
  }
  entry 会員がいないグループを消す command by 管理者 {
    describe "会員のいないグループを消す"
    given 消す: グループ "消すグループ"
    when 消す.状態 is 削除済み { fail 削除済みのグループ }
    when 消す.状態 is 有効 {
      when any 消す.会員 { fail 会員がいる }
      when none 消す.会員 { move 消す.状態: 有効 to 削除済み; result 消した }
    }
  }
}
usecase グループに入れる by 管理者 {
  from グループサーバー.グループに入れる {
    case 先.状態 is 削除済み { scenario 削除済みのグループには入れられない }
    case 先.状態 is 有効 {
      case any 会員.グループ is 先 { scenario 入っているグループには入れられない }
      case none 会員.グループ is 先 {
          case 社員.本人 is not 会員 { scenario 本人でなければ入れられない }
          case 社員.本人 is 会員 { scenario 会員をグループに入れる }
        }
    }
  }
}
usecase グループから外す by 管理者 {
  from グループサーバー.グループから外す {
    case none 会員.グループ is 元 { scenario 入っていないグループからは外せない }
    case any 会員.グループ is 元 { scenario 会員をグループから外す }
  }
}
usecase 会員がいないグループを消す by 管理者 {
  from グループサーバー.会員がいないグループを消す {
    case 消す.状態 is 削除済み { scenario 削除済みのグループは消せない }
    case 消す.状態 is 有効 {
      case any 消す.会員 { scenario 会員がいるグループは消せない }
      case none 消す.会員 { scenario 会員のいないグループを消す }
    }
  }
}

values 表彰 {
  item ポイント: int 0..1000 of グループサーバー.会員 { describe "会員のポイント"; example 50 }
  グループサーバー.判定する is 表彰する when any 対象.会員.ポイント >= 100
  グループサーバー.判定する is しない when not (any 対象.会員.ポイント >= 100)
}
usecase 表彰する by 管理者 {
  from グループサーバー.表彰する { scenario 表彰する }
}
values 上限値 {
  グループサーバー.上限 is 内 when count 社員.本人.グループ <= 3
  グループサーバー.上限 is 超え when not (count 社員.本人.グループ <= 3)
}
`

func TestRelationCollectionDeepAfterChange(t *testing.T) {
	want := "「追加先のグループ」の追加後の「担当の社員」の本人のグループが3件 | 2件 |"
	doc := collDoc(t, deepSpec)
	if !strings.Contains(doc, want) {
		t.Errorf("行が無い: %s\n%s", want, doc)
	}
	// 本人でない経路では、足しても件数は変わらない
	other := strings.NewReplacer("社員.本人 is not 会員", "社員.本人 is 会員", "社員.本人 is 会員", "社員.本人 is not 会員").Replace(deepSpec)
	doc = collDoc(t, other)
	if !strings.Contains(doc, "「担当の社員」の本人のグループが3件 | 3件 |") || strings.Contains(doc, want) {
		t.Errorf("本人でない経路の行:\n%s", doc)
	}
}

func TestRelationCollectionDeepUnsupported(t *testing.T) {
	body := "add 先 to 会員.グループ; call 上限()"
	i := strings.Index(deepSpec, "        when 社員.本人 is not 会員 {")
	j := strings.Index(deepSpec, "  entry グループから外す")
	noCond := deepSpec[:i] + "        " + body + " { when result 内 { result 入れた } when result 超え { fail 超えた } }\n      }\n    }\n  }\n" + deepSpec[j:]
	// 条件を外したので、usecase の case も外す
	i = strings.Index(noCond, "          case 社員.本人 is not 会員 {")
	j = i + strings.Index(noCond[i:], "\n        }\n")
	k := strings.LastIndex(noCond[:i], "{\n")
	noCond = noCond[:k] + "{ scenario 会員をグループに入れる }" + noCond[j+len("\n        }"):]
	moved := strings.Replace(deepSpec, body, "move 社員.本人: 会員 to 会員\n          "+body, 1)
	for name, src := range map[string]string{"条件が無い": noCond, "途中の関連端の move": moved} {
		f, errs := syntax.Parse("refund.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", name, errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		found := false
		for _, d := range diags {
			found = found || strings.Contains(d.Msg, "reads the records of a reference")
		}
		if !found {
			t.Errorf("%s: エラーが無い: %v", name, diags)
		}
	}
}
