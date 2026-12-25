package model

import (
	"math/rand"
	"regexp"
	"regexp/syntax"
	"strings"
	"testing"
	"unicode"
)

// 正規表現の題材。Unicodeのクラスと (?i) は、区間への展開を誤りやすいので、それぞれ持つ。
var regexSubjects = []string{
	`[0-9]{3}-?[0-9]{4}`,
	`0[0-9]{9,10}`,
	`.{1,50}`,
	`(?s).{0,5}`,
	`[^a-z]+`,
	`\d+\.\d{2}`,
	`\w{2,4}\s?\w*`,
	`(ab|cd|e)*f`,
	`(?:x|yz){2,3}`,
	`a?b?c?`,
	`\p{Han}{1,3}`,
	`[\p{Hiragana}\p{Katakana}ー]+`,
	`\p{Greek}+[^\p{Greek}]`,
	`\P{L}*`,
	`(?i)abc`,
	`(?i)[a-c]x`,
	`(?i)straße`,
	`(?i)ǅ+`,
	`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`,
	``,
	`[^\n]*`,
	`(a|b){0,3}c{2}`,
	`[\x{10FFFF}\x00]+`,
}

// 正規表現の自動機械が、Goの regexp と同じ文字列に当てはまる。
func TestRegexAgainstGo(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, src := range regexSubjects {
		re, msg := parseRegex(src)
		if msg != "" {
			t.Fatalf("%q: %s", src, msg)
		}
		alpha, ok := buildAlphabet(regexClasses(re, nil))
		if !ok {
			t.Fatalf("%q: alphabet", src)
		}
		d, ok := buildDFA(re, alpha)
		if !ok {
			t.Fatalf("%q: states", src)
		}
		gore := regexp.MustCompile(`\A(?:` + src + `)\z`)
		pool := charPool(re)
		check := func(s string) {
			if got, want := d.matches(alpha, s), gore.MatchString(s); got != want {
				t.Fatalf("%q on %q: dfa %v, go %v", src, s, got, want)
			}
		}
		check("")
		// 当てはまる文字列を自動機械から作り、1文字を消す、足す、境界の文字に替える
		for i := 0; i < 300; i++ {
			s := walkAccept(d, alpha, rng, 1+rng.Intn(60))
			check(s)
			rs := []rune(s)
			for k := 0; k < 4 && len(rs) > 0; k++ {
				j := rng.Intn(len(rs))
				check(string(append(append([]rune{}, rs[:j]...), rs[j+1:]...)))
				c := pool[rng.Intn(len(pool))]
				check(string(append(append(append([]rune{}, rs[:j]...), c), rs[j:]...)))
				r2 := append([]rune{}, rs...)
				r2[j] = c
				check(string(r2))
			}
		}
		// 境界の文字だけの、いろいろな長さの文字列（繰り返しの下端と上端の前後）
		for n := 0; n <= 62; n++ {
			for k := 0; k < 3; k++ {
				var sb strings.Builder
				for j := 0; j < n; j++ {
					sb.WriteRune(pool[rng.Intn(len(pool))])
				}
				check(sb.String())
			}
			for _, c := range pool {
				check(strings.Repeat(string(c), n))
			}
		}
	}
}

// 正規表現に出る文字の区間の端と、その隣の文字。改行と、大文字小文字の組も入れる。
func charPool(re *syntax.Regexp) []rune {
	pool := []rune{'\n', 'a', 'A', '0', ' ', 'あ', '漢', 0x10FFFF}
	for _, cl := range regexClasses(re, nil) {
		for i := 0; i+1 < len(cl); i += 2 {
			for _, r := range []rune{cl[i] - 1, cl[i], cl[i+1], cl[i+1] + 1} {
				if r >= 0 && r <= unicode.MaxRune && !(r >= 0xD800 && r <= 0xDFFF) {
					pool = append(pool, r)
				}
			}
		}
	}
	return pool
}

// 自動機械を、受理に届く遷移だけたどって、文字列を作る。届かなければ、途中で止めた文字列。
func walkAccept(d *vDFA, a *vAlpha, rng *rand.Rand, n int) string {
	// 受理に届く状態
	live := make([]bool, d.n)
	for i := range live {
		live[i] = d.acc[i]
	}
	for changed := true; changed; {
		changed = false
		for s := 0; s < d.n; s++ {
			if live[s] {
				continue
			}
			for k := 0; k < d.k; k++ {
				if live[d.step(int32(s), int32(k))] {
					live[s], changed = true, true
					break
				}
			}
		}
	}
	var sb strings.Builder
	st := int32(0)
	for i := 0; i < n; i++ {
		if d.acc[st] && rng.Intn(4) == 0 {
			break
		}
		var cands []int32
		for k := 0; k < d.k; k++ {
			if live[d.step(st, int32(k))] {
				cands = append(cands, int32(k))
			}
		}
		if len(cands) == 0 {
			break
		}
		k := cands[rng.Intn(len(cands))]
		sb.WriteRune(symRune(a, k, rng))
		st = d.step(st, k)
	}
	return sb.String()
}

// 記号に入る文字を1つ選ぶ。サロゲートの区間は避ける。
func symRune(a *vAlpha, k int32, rng *rand.Rand) rune {
	var cands []rune
	for i, s := range a.sym {
		if s != k {
			continue
		}
		hi := rune(unicode.MaxRune)
		if i+1 < len(a.lo) {
			hi = a.lo[i+1] - 1
		}
		for _, r := range []rune{a.lo[i], hi, a.lo[i] + rune(rng.Intn(int(hi-a.lo[i])+1))} {
			if !(r >= 0xD800 && r <= 0xDFFF) {
				cands = append(cands, r)
			}
		}
	}
	if len(cands) == 0 {
		return 'x'
	}
	return cands[rng.Intn(len(cands))]
}

// 全体に当てはめるので書かない構文は、エラーにする。
func TestRegexRejected(t *testing.T) {
	cases := map[string]string{
		`^abc`:    `has an anchor (^, $, \A, \z)`,
		`abc$`:    `has an anchor`,
		`\Aabc`:   `has an anchor`,
		`ab\b`:    `has a word boundary (\b, \B)`,
		`a\Bb`:    `has a word boundary`,
		`a*?b`:    `has a non-greedy repetition`,
		`a{1,3}?`: `has a non-greedy repetition`,
		`(?m)ab`:  `has the flag m`,
		`(ab`:     `could not read the regular expression "(ab": error parsing regexp: missing closing )`,
	}
	for src, want := range cases {
		_, msg := parseRegex(src)
		if !strings.Contains(msg, want) {
			t.Errorf("%q: %q, want %q", src, msg, want)
		}
	}
	if _, msg := parseRegex(`(?s).+`); msg != "" {
		t.Errorf("(?s): %s", msg)
	}
}

// 状態と記号の上限を超えたら、作らない。
func TestRegexLimits(t *testing.T) {
	re, _ := parseRegex(`[ab]*a[ab]{12}`)
	alpha, _ := buildAlphabet(regexClasses(re, nil))
	if _, ok := buildDFA(re, alpha); ok {
		t.Fatalf("states: built")
	}
	var classes [][]rune
	for i := 0; i < maxAlphabet+1; i++ {
		classes = append(classes, []rune{rune(2 * i), rune(2 * i)})
	}
	if _, ok := buildAlphabet(classes); ok {
		t.Fatalf("alphabet: built")
	}
}
