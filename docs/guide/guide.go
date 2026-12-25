// furumospecを書くAIのための説明。furumo guide が出力する。
//
// 最初のページ（README.md）は、概要と目次だけ。書き方と例は、話題ごとのページに書く。
// 読む側は、最初のページを読んで、要る話題のページを、要るときに読む。
// ページの実体は、このディレクトリのMarkdownのファイル。リポジトリの上でも、そのまま読める。
// バイナリに埋め込むので、furumoを使う側のリポジトリに、文書を置かなくてよい。
//
// ページの中の例は、テストが、いまのfurumoで通ることを検証する。
// 「```furumospec」の例は、それだけで完結したfurumospec。checkがエラーを報告しないこと。
// 「```furumospec excerpt」の例は、同じページの完結した例から抜き出したもの。その行が、完結した例の中にあること。
package guide

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed *.md
var pages embed.FS

// 最初のページの名前。GitHubでディレクトリを開いたときに表示されるように、README にする。
const Index = "README"

// エージェント向けの指示に貼る文。話題のページではない。正はルートのREADME.mdの文で、同じであることをテストが検証する。
const Snippet = "agents-snippet"

// Page は、話題のページを返す。nameが空なら、最初のページ。
func Page(name string) (string, error) {
	if name == "" {
		name = Index
	}
	data, err := pages.ReadFile(name + ".md")
	if err != nil || name == Snippet {
		return "", fmt.Errorf("no topic %q. topics: %s", name, strings.Join(Topics(), ", "))
	}
	return string(data), nil
}

// Topics は、最初のページのほかの、話題の名前を返す。名前の順。
func Topics() []string {
	entries, _ := pages.ReadDir(".")
	var out []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		if name != Index && name != Snippet {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// SnippetText は、エージェント向けの指示に貼る文を返す。
func SnippetText() string {
	data, _ := pages.ReadFile(Snippet + ".md")
	return string(data)
}
