package model

// ユースケースのトリガーのあとの続き（戻った画面の読み込み直し）の中で、トリガーを受けた画面へもう1度移るテストケースを
// 探す（2026-12-29）。読み込み直しの結果は、データで決まらなければ、手順で読んだときと同じ結果か、最初に書いた結果を選ぶ
// （ガイドの usecase）。ログインの画面でログインし直して戻ると、手順で読んだ「ログイン期限切れ」をもう1度選び、
// ログインの画面へまた移る。テストケースは、そこで終わらない手順になる。選び方は変えず、check が警告して、確かめる結果を
// case に書くように促す。判定は、経路の記録の画面の遷移（go の文）で行う。
//
// 返すのは、最後に結果を受け取った呼び出し（system と名前）と、その結果と、もう1度移った画面。見つからなければ ok が false。
func reenteredScreen(sq sequence, c caseOf) (call [2]string, result, screen string, ok bool) {
	path := sq.from.Path
	if len(path) < 3 || c.p.tailAt <= 0 || c.p.tailAt > len(c.rowTrace) {
		return call, "", "", false
	}
	trig := path[len(path)-2]
	for _, ev := range c.rowTrace[c.p.tailAt:] {
		if ev.inner {
			continue
		}
		switch {
		case ev.kind == "call" && ev.from == sq.system && ev.callee != "":
			call, result = [2]string{ev.to, ev.callee}, ""
		case ev.kind == "return" && ev.to == sq.system:
			result = ev.label
		case ev.kind == "note" && ev.from == sq.system && ev.went != nil && ev.went.To == "screen" && ev.went.Mode != "" && ev.went.Screen == trig:
			if call[1] == "" || result == "" {
				return call, "", "", false
			}
			return call, result, trig, true
		}
	}
	return call, "", "", false
}
