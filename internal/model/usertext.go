package model

import (
	"regexp"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// エラーと警告の文に混ざった内部の名前を、利用者の書き方に直す。文は、全部 errf を通るので、ここだけで直す。
// 内部の名前は、制御文字で始まる（レコードの存在の state と値、集合に入るかの state、名前の無いレコード）
var (
	existIs     = regexp.MustCompile(`"([^"]*)\.` + syntax.ExistState + `" is "(` + syntax.ExistNo + `|` + syntax.ExistYes + `)"`)
	existPath   = regexp.MustCompile(`\.` + syntax.ExistState)
	memberName  = regexp.MustCompile(memberState + `([^:"]*):\d+`)
	existValues = strings.NewReplacer(syntax.ExistNo, "null", syntax.ExistYes, "not null")
)

func userText(msg string) string {
	if !strings.ContainsFunc(msg, func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' }) {
		return msg
	}
	msg = existIs.ReplaceAllStringFunc(msg, func(s string) string {
		m := existIs.FindStringSubmatch(s)
		op := " is null"
		if m[2] == syntax.ExistYes {
			op = " is not null"
		}
		return `"` + m[1] + `"` + op
	})
	msg = existPath.ReplaceAllString(msg, "")
	msg = memberName.ReplaceAllString(msg, "$1")
	return existValues.Replace(msg)
}
