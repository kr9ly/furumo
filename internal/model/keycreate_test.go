package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// レコードの数の上限で探索しなかったエッジがあっても、始まりの値のままの食い違いは、状態遷移グラフで検査する。
// create で多重度 1 の関連端を結ぶ題材は、上限に当たるので、前は、書き直せない食い違いを報告した。
func TestCreatedReferenceAtStart(t *testing.T) {
	var msgs []string
	for _, d := range build(t, sampleSources(t, "testdata/keycreate")["key.furumospec"]) {
		if !d.Note {
			msgs = append(msgs, d.Msg)
		}
	}
	for _, msg := range msgs {
		t.Errorf("エラーが出る: %s", msg)
	}
}

// create が作るレコードは、どの given のレコードとも同じにしない。作るレコードの呼び名は、作成の行に1回だけ書く。
func TestCreatedRecordIsDistinct(t *testing.T) {
	m := loadDirFiles(t, "testdata/keycreate")
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, bad := range []string{"「認証キーを再発行する端末」のいまの認証キーになる", "が作成される: 「新しく発行する認証キー」", "「認証キーを再発行する端末」のいまの認証キーだった認証キー: 無効な認証キー、端末"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q が出力にある:\n%s", bad, doc)
		}
	}
	if !strings.Contains(doc, "「新しく発行する認証キー」が作成される: 有効な認証キー") {
		t.Errorf("作成の行が無い:\n%s", doc)
	}
}
