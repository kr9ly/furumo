// furumospecの構文のリファレンス。furumo reference が出力する。
//
// furumospecがすでにあるリポジトリで、構文を引くためのもの。書き方の説明と例は docs/guide にある。
// ページの実体は、このディレクトリの README.md。リポジトリの上でも、そのまま読める。
// バイナリに埋め込むので、furumoを使う側のリポジトリに、文書を置かなくてよい。
//
// 構文の表の「書ける場所」は、テストが、パーサーの表（syntax.Places）と照合する。
package reference

import _ "embed"

//go:embed README.md
var page string

// Page は、リファレンスのページを返す。
func Page() string { return page }
