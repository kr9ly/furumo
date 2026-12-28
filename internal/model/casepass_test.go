package model

import (
	"sort"
	"strings"
	"testing"
)

// caseの並びが聞く分岐を通らない経路は、その並びを素通りして、次の文へ進む（2026-12-28）。
const passApp = `system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state a: a1 | a2
    state b: b1 | b2
    state c: c1 | c2
    on 押す by 利用者 {
      when a is a1 { ignore }
      when a is a2 {
        when b is b1 { ignore }
        when b is b2 { ignore }
      }
    }
    on 選ぶ by 利用者 {
      when c is c1 {
        when b is b1 { ignore }
        when b is b2 { ignore }
      }
      when c is c2 {
        when a is a1 { ignore }
        when a is a2 { ignore }
      }
    }
    on 続ける by 利用者 {
      when a is a1 { ignore }
      when a is a2 {
        when b is b1 {
          when c is c1 { ignore }
          when c is c2 { ignore }
        }
        when b is b2 { ignore }
      }
    }
  }
}
`

// 経路の数（scenarioの名前ごと）と、どのscenarioにも入らない分岐先。
func passCoverage(t *testing.T, src string) (map[string]int, []string) {
	t.Helper()
	m := buildSrc(t, world+passApp+src)
	paths := map[string]int{}
	var missing []string
	for _, c := range m.Coverage() {
		for _, s := range c.Scenarios {
			paths[s.Name] += s.Paths
		}
		for _, p := range c.Points {
			for _, v := range p.Missing {
				missing = append(missing, p.Subject+" "+v)
			}
		}
	}
	sort.Strings(missing)
	return paths, missing
}

func TestCasePass(t *testing.T) {
	cases := []struct {
		name, src string
		paths     map[string]int
		missing   []string
	}{
		// 経路 a1 は、b の分岐を通らない。b を聞く並びを素通りして、あとの a を聞く並びに入る
		{"違うstateを聞くcaseを1つの並びに書く", `usecase U { from A.S.押す
			case b is b1 { scenario 甲 }
			case a is a1 { scenario 乙 } }`,
			map[string]int{"甲": 1, "乙": 1}, []string{"b b2"}},
		// 経路 a1 は、b の分岐を通らずに終わる。並びを素通りして、あとのscenarioに入る
		{"分岐を通らない経路が、並びのあとのscenarioに入る", `usecase U { from A.S.押す
			case b is b1 { scenario 甲 }
			case b is b2 { }
			scenario 乙 }`,
			map[string]int{"甲": 1, "乙": 2}, nil},
		// 経路 c2, a2 は、あとの並びが聞く a の分岐を、caseに無い値で先に通った。どのscenarioにも入らない
		{"あとの並びが聞く分岐を、caseに無い値で通った", `usecase U { from A.S.選ぶ
			case b is b1 { scenario 甲 }
			case b is b2 { scenario 乙 }
			case a is a1 { }
			scenario 丙 }`,
			map[string]int{"甲": 1, "乙": 1, "丙": 1}, []string{"a a2"}},
	}
	for _, c := range cases {
		paths, missing := passCoverage(t, c.src)
		for name, n := range c.paths {
			if paths[name] != n {
				t.Errorf("%s: %q の経路 = %d, want %d（%v）", c.name, name, paths[name], n, paths)
			}
		}
		if strings.Join(missing, ",") != strings.Join(c.missing, ",") {
			t.Errorf("%s: どのscenarioにも入らない分岐先 = %v, want %v", c.name, missing, c.missing)
		}
	}
}

// 素通りした並びが聞く分岐を、あとで通った経路は、どのscenarioにも入らない。
// 経路 a2, b1 は、a を聞く並びに入るために b を聞く並びを素通りしたあと、b の分岐を通る。
// 経路は a を b より先に読むので、b を聞く並びには、どの経路も入らない。
func TestCasePassThenTaken(t *testing.T) {
	var msgs []string
	for _, d := range build(t, world+passApp+`usecase U { from A.S.続ける
		case b is b2 { scenario 甲 }
		case a is a2 {
			case c is c1 { scenario 乙 }
			case c is c2 { scenario 丙 }
		}
		case a is a1 { scenario 丁 } }`) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		`no path matches this case. no path beyond the cases so far takes the branch where "c" is "c1"`,
		`no path matches this case. no path beyond the cases so far takes the branch where "c" is "c2"`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("%q が報告されない。報告:\n%s", want, all)
		}
	}
	if strings.Contains(all, `"a" is "a1"`) {
		t.Errorf("通る経路のあるcaseが報告された:\n%s", all)
	}
}

// 1つの並びに、同じstateのcaseを、違うstateのcaseをはさんで2か所に書くと、あとの並びには入らない。
// 経路は、先に読む並びの分岐で、caseに無い分岐先に入る。
func TestCasePassSameStateTwice(t *testing.T) {
	var msgs []string
	for _, d := range build(t, world+passApp+`usecase U { from A.S.押す
		case a is a1 { scenario 甲 }
		case b is b1 { scenario 乙 }
		case a is a2 { scenario 丙 } }`) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	if want := `no path matches this case. no path beyond the cases so far takes the branch where "a" is "a2"`; !strings.Contains(all, want) {
		t.Errorf("%q が報告されない。報告:\n%s", want, all)
	}
}
