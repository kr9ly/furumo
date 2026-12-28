// furumospecから生成する文書の、形式に依らない表現と、形式ごとのアダプター。
//
// 文書の中身は、表、グラフ、文の並びとして作る。どの形式で出力するかは、アダプターが決める。
// 表とグラフは、別々にアダプターを選べる。グラフは、読みやすい形式が場合によって違うので、
// 形式を足すときは、GraphRendererを1つ書いて登録する。
package view

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// 文書1つ。誰が何のために読むのかを、必ず書く。書けない文書は、作らない。
// ReadersとPurposeは、文書を作る側の規律として持つ。Markdownには出さない。JSONには出る。
type Doc struct {
	ID      string `json:"id"` // ファイルの名前にする
	Title   string `json:"title"`
	Readers string `json:"readers"`
	Purpose string `json:"purpose"`
	// 表題のすぐ後ろに置く文。
	Intro  []string `json:"intro,omitempty"`
	Blocks []Block  `json:"blocks"`
}

// 文書の中のまとまり1つ。文、表、グラフ、木のどれかを持つ。
type Block struct {
	Title string   `json:"title,omitempty"`
	Text  []string `json:"text,omitempty"`
	Table *Table   `json:"table,omitempty"`
	Graph *Graph   `json:"graph,omitempty"`
	Tree  []Branch `json:"tree,omitempty"`
	// Orderedは、Treeの一番上の階層を、番号つきの一覧にする。手順を書くときに使う。
	Ordered bool      `json:"ordered,omitempty"`
	Seq     *Sequence `json:"sequence,omitempty"`
	// このまとまりの中の、小さなまとまり。見出しを1段下げて出す。
	Sub []Block `json:"sub,omitempty"`
	// 目次で、このまとまりの見出しの下に、番号なしで並べるもの（表に載っているシナリオの名前）。
	// 目次は、見出しを全部、番号と一緒に載せる。これは、見出しの代わりではなく、見出しに足すもの（2026-12-24）。
	Toc []TocEntry `json:"toc,omitempty"`
}

// 目次の1行。Hrefがあれば、そこへのリンク。Selfなら、その項目を持つまとまりの見出しへのリンク。
// どちらも無ければ、リンクにしない。
type TocEntry struct {
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
	Self  bool   `json:"self,omitempty"`
}

// 参加者のあいだのやりとりを、起きた順に並べたもの。シーケンス図にする。
type Sequence struct {
	Participants []Participant `json:"participants"`
	Steps        []Step        `json:"steps"`
}

// シーケンスの参加者。Actorは、人。
type Participant struct {
	Name  string `json:"name"`
	Actor bool   `json:"actor,omitempty"`
}

// シーケンスの1つの段階。Kindは、次のどれか。
// "call"（呼び出し）、"return"（結果。Failならエラー）、"send"（結果を待たない呼び出し）、
// "show"（Fromの参加者が、Toの利用者に見せるもの）、"cond"（Fromの参加者が、条件を見て分かれた点）、
// "self"（Fromの参加者が、自分で始める処理）、"note"（Fromの参加者についての、そのほかの注記）。
// 図では、種類ごとに形を変える。全部を同じ注記にすると、条件と表示の区別が、文字を読まないとつかない。
type Step struct {
	From  string `json:"from"`
	To    string `json:"to,omitempty"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Fail  bool   `json:"fail,omitempty"`
	// Changeは、変更点の文書で、この段階がどう変わったか。"追加"か"削除"。変わっていなければ""。
	// 文の先頭に、ラベルとして書く。
	Change string `json:"change,omitempty"`
}

// 木の節1つ。入れ子の構造を表す。Markdownでは、入れ子の箇条書きにする。
type Branch struct {
	Label    string   `json:"label"`
	Children []Branch `json:"children,omitempty"`
}

type Table struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	// セルごとの、リンクの先。同じ文書の中なら「#」と見出しから作った名前、ほかのファイルならその名前。
	// キーは、行と列の番号。CSVでは、文字だけを出す。
	Links map[[2]int]string `json:"-"`
}

type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// グラフのノード。Kindは、ノードの種類。""、"initial"（開始）、"anywhere"（どの画面からでも起きる操作の遷移元）、
// "external"（環境が起こす）、"exit"（終了）。
//
// ノードは、中に行を持てる。Linesは、そのノードについての説明の行。Rowsは、そこからエッジが出る行。
// 画面遷移図では、screenを1つのノードにして、Linesに見えるものを、Rowsに利用者がすることを書く。
// エッジのラベルに書いていたものがノードの中に入るので、ノードとエッジが多い図でも読める。
type Node struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Group string   `json:"group,omitempty"`
	Kind  string   `json:"kind,omitempty"`
	Lines []string `json:"lines,omitempty"`
	Rows  []Row    `json:"rows,omitempty"`
}

// ノードの中の行1つ。Noteは、エッジにしない遷移先。「戻る」のように、遷移先のノードを描かないときに使う。
type Row struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Note  string `json:"note,omitempty"`
}

// グラフのエッジ。Kindは、エッジの種類。""か、"dashed"（別の種類の遷移）。
// FromRowは、エッジが出る行。ノードそのものから出るなら""。
type Edge struct {
	From    string `json:"from"`
	FromRow string `json:"fromRow,omitempty"`
	To      string `json:"to"`
	Label   string `json:"label,omitempty"`
	Kind    string `json:"kind,omitempty"`
}

// 表を、文字列にするアダプター。Fenceは、Markdownに埋め込むときのコードブロックの言語。""なら、そのまま埋め込む。
type TableRenderer interface {
	Fence() string
	Render(t *Table) string
}

// グラフを、文字列にするアダプター。
type GraphRenderer interface {
	Fence() string
	Render(g *Graph) string
}

// シーケンスを、文字列にするアダプター。
type SeqRenderer interface {
	Fence() string
	Render(s *Sequence) string
}

var (
	tableRenderers = map[string]TableRenderer{}
	graphRenderers = map[string]GraphRenderer{}
	seqRenderers   = map[string]SeqRenderer{}
)

// アダプターを登録する。
func RegisterTable(name string, r TableRenderer) { tableRenderers[name] = r }
func RegisterGraph(name string, r GraphRenderer) { graphRenderers[name] = r }
func RegisterSeq(name string, r SeqRenderer)     { seqRenderers[name] = r }

// 登録されているアダプターの名前を返す。
func TableFormats() []string { return names(tableRenderers) }
func GraphFormats() []string { return names(graphRenderers) }
func SeqFormats() []string   { return names(seqRenderers) }

func names[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// 出力の形式。文書は、Markdownで出す。Table、Graph、Seqは、その中の表、グラフ、流れを書く、アダプターの名前。
//
// 既定は、表が"md"、グラフと流れが"mermaid"。コマンドから選べるのは、表の"csv"だけ。
// グラフの"text"と、流れの"steps"は、テストが使う。期待する出力を、読める文で書くため。
// 形式を足すときは、アダプターを1つ書いて、登録する。文書を作る側は、変えない。
type Options struct {
	Table string
	Graph string
	Seq   string
}

// 見出しへのリンクの先を作る。GitHubと同じ作り方。小文字にして、文字と数字とハイフン以外を落とし、空白をハイフンにする。
func slug(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

func writeTree(b *strings.Builder, list []Branch, indent string, ordered bool) {
	for i, br := range list {
		if ordered {
			fmt.Fprintf(b, "%s%d. %s\n", indent, i+1, br.Label)
			writeTree(b, br.Children, indent+"   ", false)
			continue
		}
		fmt.Fprintf(b, "%s- %s\n", indent, br.Label)
		writeTree(b, br.Children, indent+"  ", false)
	}
}

// 文書を出力する。戻り値は、ファイルの拡張子と、中身。
func Render(d Doc, o Options) (string, []byte, error) {
	tr, ok := tableRenderers[o.Table]
	if !ok {
		return "", nil, fmt.Errorf("表の形式「%s」は無い。%s", o.Table, strings.Join(TableFormats(), "、"))
	}
	gr, ok := graphRenderers[o.Graph]
	if !ok {
		return "", nil, fmt.Errorf("グラフの形式「%s」は無い。%s", o.Graph, strings.Join(GraphFormats(), "、"))
	}

	sr, ok := seqRenderers[o.Seq]
	if !ok {
		return "", nil, fmt.Errorf("シーケンスの形式「%s」は無い。%s", o.Seq, strings.Join(SeqFormats(), "、"))
	}
	var b strings.Builder
	// 表題のあと、すぐに中身を書く。読む人、目的、読み方の説明は、書かない。
	// 説明が要る文書は、説明を足すのではなく、中身を、見れば分かる形に直す。
	fmt.Fprintf(&b, "# %s\n", d.Title)
	for _, line := range d.Intro {
		fmt.Fprintf(&b, "\n%s\n", line)
	}
	embed := func(fence, body string) {
		body = strings.TrimRight(body, "\n")
		if fence == "" {
			fmt.Fprintf(&b, "\n%s\n", body)
			return
		}
		fmt.Fprintf(&b, "\n```%s\n%s\n```\n", fence, body)
	}
	var write func(blk Block, heading, number string)
	write = func(blk Block, heading, number string) {
		if blk.Title != "" {
			fmt.Fprintf(&b, "\n%s %s %s\n", heading, number, blk.Title)
		}
		for _, line := range blk.Text {
			fmt.Fprintf(&b, "\n%s\n", line)
		}
		if blk.Table != nil {
			embed(tr.Fence(), tr.Render(blk.Table))
		}
		if blk.Graph != nil {
			embed(gr.Fence(), gr.Render(blk.Graph))
		}
		if len(blk.Tree) > 0 {
			b.WriteString("\n")
			writeTree(&b, blk.Tree, "", blk.Ordered)
		}
		if blk.Seq != nil {
			embed(sr.Fence(), sr.Render(blk.Seq))
		}
		k := 0
		for _, sub := range blk.Sub {
			if sub.Title != "" {
				k++
			}
			write(sub, heading+"#", fmt.Sprintf("%s%d.", number, k))
		}
	}
	// 見出しに番号を振る。目次に載る見出しが2つ以上あれば、冒頭に目次を置く。
	titled := 0
	for _, blk := range d.Blocks {
		if blk.Title != "" {
			titled++
		}
	}
	// 目次は、見出しの全部の階層を載せる。
	subs := 0
	for _, blk := range d.Blocks {
		for _, sub := range blk.Sub {
			if sub.Title != "" {
				subs++
			}
		}
	}
	if titled+subs > 1 {
		b.WriteString("\n## 目次\n\n")
		var toc func(list []Block, number, indent string)
		toc = func(list []Block, number, indent string) {
			n := 0
			for _, blk := range list {
				if blk.Title == "" {
					continue
				}
				n++
				num := fmt.Sprintf("%s%d.", number, n)
				title := num + " " + blk.Title
				fmt.Fprintf(&b, "%s- [%s](#%s)\n", indent, title, slug(title))
				toc(blk.Sub, num, indent+"  ")
				for _, e := range blk.Toc {
					if e.Self {
						e.Href = "#" + slug(title)
					}
					if e.Href == "" {
						fmt.Fprintf(&b, "%s  - %s\n", indent, e.Label)
					} else {
						fmt.Fprintf(&b, "%s  - [%s](%s)\n", indent, strings.NewReplacer("[", "\\[", "]", "\\]").Replace(e.Label), e.Href)
					}
				}
			}
		}
		toc(d.Blocks, "", "")
	}
	n := 0
	for _, blk := range d.Blocks {
		if blk.Title != "" {
			n++
		}
		write(blk, "##", fmt.Sprintf("%d.", n))
	}
	return "md", []byte(b.String()), nil
}
