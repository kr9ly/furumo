package model

import "github.com/kr9ly/furumo/internal/syntax"

// 値の層（values のブロック）。いまは読むだけで、検査しない。
// 読めるが検査しないことを、ブロックごとに指摘で知らせる。黙って通すと、検査されたと読み違えるため。
func (m *Model) addValues(v *syntax.Values) {
	m.notef(v, "values %q is read but not checked yet", v.Name)
}
