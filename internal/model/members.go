package model

import (
	"slices"
	"strings"
)

// 待っている呼び出しのキーの名前に入れる、集合に入っている件の区切り。件の名前を含むので、件の入れ替え（perm.go）で、
// 一緒に入れ替わる。
const membersSep = "\x06"

// 集合に入っている件が同じ組み合わせ。flags は、入っている件を持つキー。
type memberGroup struct {
	flags []string
	envs  envSet
}

func (m memberGroup) name() string {
	return membersSep + strings.Join(m.flags, ",") + membersSep
}

// 組み合わせを、集合に入っている件で分ける。
func (g *graph) byMembers(envs envSet) []memberGroup {
	var keys []string
	for key, v := range g.f.vars {
		if strings.HasPrefix(v.st.Name, memberState) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	var out []memberGroup
	at := map[string]int{}
	for _, k := range sortedKeys(envs) {
		e := envs[k]
		var flags []string
		for _, key := range keys {
			if v, ok := e.get(key); ok && v == 1 {
				flags = append(flags, key)
			}
		}
		sig := strings.Join(flags, ",")
		i, ok := at[sig]
		if !ok {
			i = len(out)
			at[sig] = i
			out = append(out, memberGroup{flags: flags, envs: envSet{}})
		}
		out[i].envs.add(e)
	}
	return out
}

// 組み合わせ e に、続きが読む、集合に入っている件を戻す。
func withFlags(e env, flags []string) env {
	for _, key := range flags {
		e = e.with(key, 1)
	}
	return e
}

// 件の名前を入れ替えたあとの、集合に入っている件の並びを、登録したときと同じ順にする。
func sortMembers(name string) string {
	if !strings.Contains(name, membersSep) {
		return name
	}
	parts := strings.Split(name, membersSep)
	for i := 1; i < len(parts); i += 2 {
		keys := strings.Split(parts[i], ",")
		slices.Sort(keys)
		parts[i] = strings.Join(keys, ",")
	}
	return strings.Join(parts, membersSep)
}

// 報告の文に使う、集合に入っている件を除いた名前。
func withoutMembers(name string) string {
	if !strings.Contains(name, membersSep) {
		return name
	}
	parts := strings.Split(name, membersSep)
	out := ""
	for i := 0; i < len(parts); i += 2 {
		out += parts[i]
	}
	return out
}
