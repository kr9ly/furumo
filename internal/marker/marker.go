// ソースコードの中の、furumospecの項目を参照するマーカーを読み書きする。
//
// マーカーは、コメントの中に「furumo: 名前 #ハッシュ」と書く。コメントの記法は問わない。
// 空白は、どこにあっても読み飛ばす。マーカーのつもりで書いた行が読めないときは、黙って読み飛ばさず、理由を報告する。
package marker

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// マーカー1つ。
//
// Nameは、空白を取り除いた名前。Hashは、まだ書き込まれていなければ""。
// Problemは、マーカーのつもりで書いた行が読めない理由。読めていれば""。
type Marker struct {
	Path    string
	Line    int
	Name    string
	Hash    string
	Problem string
}

const word = "furumo"

var hashForm = regexp.MustCompile(`^[0-9a-f]{6}$`)

// コメントを閉じる記号。マーカーのあとに続いていれば、名前に含めない。
var closers = []string{"*/", "-->"}

// 名前から、空白とバッククォートを取り除く。マーカーの名前と、furumospecの項目の名前を比べるときに、両方に使う。
// furumospecでキーワードと同じ名前をバッククォートで囲んでも（`item`）、マーカーは囲んでも囲まなくても合う。
func Normalize(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '`' {
			return -1
		}
		return r
	}, name)
}

// 1行を、マーカーとして読む。マーカーのつもりで書いた行でなければ、okがfalse。
// head は「furumo:」まで、tail はコメントを閉じる記号。書き換えるときに、そのまま残す。
//
// マーカーのつもりで書いた行とは、コメントを始める記号と空白のすぐあとに「furumo」があり、
// そのあとに「:」か「#」が続く行。大文字と小文字、全角の「：」は、書き間違いとして報告する。
// 文の途中に出てくる「furumo:」は、マーカーではない。
func parse(line string) (head, name, hash, tail, problem string, ok bool) {
	i := strings.Index(strings.ToLower(line), word)
	if i < 0 {
		return
	}
	for _, r := range line[:i] {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return
		}
	}
	rest := strings.TrimLeftFunc(line[i+len(word):], unicode.IsSpace)
	colon := strings.HasPrefix(rest, ":")
	wide := strings.HasPrefix(rest, "：")
	if !colon && !wide && !strings.Contains(rest, "#") {
		return // 「furumoの見本」のような、ふつうの文
	}
	ok = true
	switch {
	case wide:
		problem = `"furumo" is followed by a full-width "：". use a half-width ":" instead`
		return
	case !colon:
		problem = `missing ":" after "furumo". write "furumo: name"`
		return
	case line[i:i+len(word)] != word:
		problem = `"furumo" must be lowercase`
		return
	}
	head = line[:len(line)-len(rest)+1]
	rest = strings.TrimSpace(rest[1:])
	for _, c := range closers {
		if strings.HasSuffix(rest, c) {
			tail = " " + c
			rest = strings.TrimSuffix(rest, c)
		}
	}
	rest = Normalize(rest)
	if j := strings.LastIndex(rest, "#"); j >= 0 {
		rest, hash = rest[:j], rest[j+1:]
	}
	name = rest
	switch {
	case name == "":
		problem = `missing a name. write "furumo: name"`
	case hash != "" && !hashForm.MatchString(hash):
		problem = `hash "#` + hash + `" has the wrong form. hashes aren't written by hand; delete everything after "#" and use -fill to write it`
	}
	return
}

// ディレクトリの下のファイルから、マーカーを集める。ファイルと行の順に返す。
//
// 読まないもの。名前が「.」で始まるディレクトリ、furumospec、Markdown、テキストでないファイル。
// Markdownを読まないのは、文書がマーカーの例を引用するから。引用した例が、マーカーとして数えられてしまう。
func Scan(dirs []string) ([]Marker, error) {
	var out []Marker
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() {
				if path != dir && strings.HasPrefix(e.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !e.Type().IsRegular() || strings.HasSuffix(path, ".furumospec") || strings.HasSuffix(path, ".md") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Contains(bytes.ToLower(data), []byte(word)) || bytes.IndexByte(data, 0) >= 0 {
				return nil
			}
			for i, line := range strings.Split(string(data), "\n") {
				if _, name, hash, _, problem, ok := parse(line); ok {
					out = append(out, Marker{Path: path, Line: i + 1, Name: name, Hash: hash, Problem: problem})
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// マーカーにハッシュを書き込む。行を「furumo: 名前 #ハッシュ」の形に整える。nameは、整えた形の名前。
// 「furumo:」より前と、コメントを閉じる記号は、変えない。
func Write(m Marker, name, hash string) error {
	data, err := os.ReadFile(m.Path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	if m.Line < 1 || m.Line > len(lines) {
		return os.ErrInvalid
	}
	line := lines[m.Line-1]
	cr := ""
	if strings.HasSuffix(line, "\r") {
		cr = "\r"
	}
	head, found, _, tail, problem, ok := parse(line)
	if !ok || problem != "" || found != m.Name {
		return os.ErrInvalid
	}
	lines[m.Line-1] = head + " " + name + " #" + hash + tail + cr
	info, err := os.Stat(m.Path)
	if err != nil {
		return err
	}
	return os.WriteFile(m.Path, []byte(strings.Join(lines, "\n")), info.Mode().Perm())
}
