package model

import (
	"strings"
	"testing"
)

// 状態を変えないトリガーは、状態のグラフのノードの全部から読む。読む値が同じノードは覚え書きを使うので、
// 検証のモード（VerifyGraphMemo）で、実行し直した結果と記録が同じことを確かめる。ここでは、覚え書きに当たる
// ノード（読まない state だけが違う）があり、そこで食い違いが記録される。
func TestReadersMemo(t *testing.T) {
	var msgs []string
	for _, d := range build(t, `shape 内部 { fail 対象外 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 端末 { state 状態: 登録済み { describe "登録済み" } | 停止 { describe "停止" } }
  entity キー {
    state 使用: 未使用 { describe "未使用" } | 使用済み { describe "使用済み" }
    references 端末: 端末 [1] "端末"
  }
  entry 発行する command by アプリ {
    describe "発行する"
    given キー: キー "キー"
    given 端末: 端末 "端末"
    when 端末.状態 is 停止 { fail 対象外 }
    when 端末.状態 is 登録済み { move キー.端末: null to 端末; result 発行した }
  }
  entry 使う command by アプリ {
    describe "使う"
    given キー: キー "キー"
    move キー.使用: 未使用 | 使用済み to 使用済み
    result 使った
  }
  entry 停止する command by アプリ {
    describe "停止する"
    given 端末: 端末 "端末"
    move 端末.状態: 登録済み | 停止 to 停止
    result 停止した
  }
  entry 照会する query by アプリ {
    describe "照会する"
    given キー: キー "キー"
    when キー.端末.状態 is 登録済み { result 有効 }
    when キー.端末.状態 is 停止 { result 無効 }
  }
}
actor アプリ
`) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, `has multiplicity 1`) {
		t.Errorf("指していない端末を読むエラーが出ない:\n%s", all)
	}
}
