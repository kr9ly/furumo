package model

import "github.com/kr9ly/furumo/internal/syntax"

// 値に transient を書いたか。2つ目からは checkTransients がエラーにする。
func isTransient(v *syntax.Value) bool {
	return transientOf(v) != nil
}

func transientOf(v *syntax.Value) *syntax.Transient {
	for _, it := range v.Items {
		if t, ok := it.(*syntax.Transient); ok {
			return t
		}
	}
	return nil
}

// transient を、1つの値に2回書いたらエラーにする。
func (m *Model) checkTransients() {
	for _, st := range m.states {
		for _, v := range st.Values {
			seen := false
			for _, it := range v.Items {
				if t, ok := it.(*syntax.Transient); ok {
					if seen {
						m.errf(t, "transient is written twice in %q", v.Name)
					}
					seen = true
				}
			}
		}
	}
}
