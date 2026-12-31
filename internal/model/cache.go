package model

import (
	"bytes"
	"fmt"
	"sync"
	"sync/atomic"
)

// スライスごとの結果の置き場。鍵は cachekey.go、値の形は cachecodec.go。
type resultStore interface {
	get(key string) ([]byte, bool)
	put(key string, data []byte)
}

type memoryStore struct{ m sync.Map }

func (s *memoryStore) get(key string) ([]byte, bool) {
	v, ok := s.m.Load(key)
	if !ok {
		return nil, false
	}
	return v.([]byte), true
}

func (s *memoryStore) put(key string, data []byte) { s.m.Store(key, data) }

var (
	cacheStore  resultStore
	verifyCache bool
	// テストが読む。置き場の結果を使ったスライスと、グラフを作ったスライスの数
	cacheHits, cacheMisses atomic.Int64
)

// VerifyCache は、テストが立てる。結果をメモリに置き、当たっても、グラフを作り直して結果が同じかを検証する。違えばpanicする。
func VerifyCache(on bool) {
	verifyCache = on
	cacheStore = nil
	if on {
		cacheStore = &memoryStore{}
	}
}

// スライス1つの、置き場の状態。
type cacheEntry struct {
	key    string
	saved  []byte       // 置き場にあった内容。無ければ nil
	result *sliceResult // 置き場の内容を読んだもの
}

// グラフを作る前に、置き場を引く。作らなくてよいスライスの添字は、false。
func (m *Model) lookupCache(sls []*slice) (need []bool) {
	need = make([]bool, len(sls))
	for i := range need {
		need[i] = true
	}
	if cacheStore == nil {
		return need
	}
	m.cacheRefs = m.refTable()
	parts, ok := m.keyParts(m.cacheRefs)
	if !ok {
		return need
	}
	m.cached = make([]cacheEntry, len(sls))
	for i, sl := range sls {
		e := &m.cached[i]
		if e.key = m.sliceKey(parts, sl); e.key == "" {
			continue
		}
		data, ok := cacheStore.get(e.key)
		if !ok {
			cacheMisses.Add(1)
			continue
		}
		r, ok := m.decodeResult(m.cacheRefs, data)
		if !ok {
			cacheMisses.Add(1)
			continue
		}
		cacheHits.Add(1)
		e.saved, e.result = data, r
		need[i] = verifyCache
	}
	return need
}

// 置き場の結果に無い値を求めるときに、グラフを作る。
func (m *Model) loadGraph(sl *slice) *graph {
	m.buildGraphs()
	if g := m.graphs[sl]; g != nil {
		return g
	}
	g := m.buildGraph(sl)
	if g.memoFail != "" {
		panic(g.memoFail)
	}
	m.graphs[sl] = g
	return g
}

// 検査の最後に、求めた結果を置き場に書く。
func (m *Model) saveCache() {
	if cacheStore == nil || m.cached == nil {
		return
	}
	for i, r := range m.sliceResults {
		e := m.cached[i]
		if e.key == "" {
			continue
		}
		data, ok := m.encodeResult(m.cacheRefs, r)
		if ok && !bytes.Equal(data, e.saved) {
			cacheStore.put(e.key, data)
		}
	}
}

// 検証のモードで、置き場の結果と、作り直した結果を比べる。
func (m *Model) checkCached(e cacheEntry, fresh *sliceResult) {
	for st := range e.result.nest {
		fresh.nestOf(st)
	}
	data, ok := m.encodeResult(m.cacheRefs, fresh)
	if ok && !bytes.Equal(data, e.saved) {
		panic(fmt.Sprintf("cached result differs from the graph:\nsaved %s\nfresh %s", e.saved, data))
	}
}
