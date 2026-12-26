package model

import "fmt"

// 1回だけ作る覚え書きの準備。
//
// 覚え書き（stateの居場所、表示の名前、トリガーごとの中身、スライスなど）は、furumospecの全体から1回だけ作り、
// あとは読むだけにする。並行に動く処理（フロー解析、グラフ、手順の探索）は、覚え書きを読むだけにして、作らない。
// 並行の処理の中で初めて作ると、ロックの無い書き込みになるため。
//
// 準備は2回に分ける。宣言だけで決まるものは、名前の解決のあと、フロー解析の前に作る。フロー解析の結果
// （トリガーが読むstateと変えるstate、goの文）を使うものは、フロー解析のあとに作る。
// 準備のあとに、同じ覚え書きを作ろうとしたら、mustNotPrepareがpanicする。準備に足し忘れた覚え書きを、
// 最初の実行で見つける。
type prepareLevel int

const (
	preparedNone  prepareLevel = iota
	preparedDecls              // 宣言だけで決まる覚え書きを作った
	preparedFlows              // フロー解析の結果を使う覚え書きも作った
)

// 宣言だけで決まる覚え書きを作る。名前の解決のあと、フロー解析の前に呼ぶ。
func (m *Model) prepareDecls() {
	m.stateInfos()
	m.stateLabels()
	m.screenStateKeys()
	m.screenOfState(nil, nil)
	m.systemOf(nil)
	m.returnCases()
	m.transTables()
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		m.topStates(sys)
		m.triggerInfos(sys)
	}
	m.prepared = preparedDecls
}

// フロー解析の結果を使う覚え書きを作る。フロー解析のあとに呼ぶ。
func (m *Model) prepareFlows() {
	m.navTargets()
	m.slices()
	m.closerTable()
	m.soleWhens()
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		// systemの直下のトリガーの go push。1回の呼び出しで、そのsystemの全部のトリガーについて作る
		m.pushIn(sys, nil)
		for _, sname := range sortedKeys(sys.Screens) {
			if scr := sys.Screens[sname]; sys.topOf(scr) == scr {
				m.returnable(sys, scr)
			}
		}
		for _, ename := range sortedKeys(sys.Entries) {
			m.entryMoves(sys.Entries[ename])
		}
	}
	m.prepared = preparedFlows
}

// 覚え書きを作る前に呼ぶ。その覚え書きの準備が済んでいれば、準備に足し忘れたものなので、panicする。
func (m *Model) mustNotPrepare(level prepareLevel, name string) {
	if m.prepared >= level {
		panic(fmt.Sprintf("model: %s is built after prepare. build it in prepareDecls or prepareFlows", name))
	}
}
