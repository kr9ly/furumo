package model

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ディスクの置き場。ファイルは「ディレクトリ/鍵の先頭2文字/鍵」。中身は、結果のSHA-256と、結果。
const (
	cacheUnused = 5 * 24 * time.Hour // この期間使っていないファイルは消す
	trimEvery   = 24 * time.Hour     // 消すファイルを探すのは、この間隔で1回
	touchEvery  = time.Hour          // 使った時刻（mtime）を書き直す間隔
	trimMark    = "trim.txt"
)

type diskStore struct{ dir string }

func (s diskStore) path(key string) string { return filepath.Join(s.dir, key[:2], key) }

func (s diskStore) get(key string) ([]byte, bool) {
	p := s.path(key)
	file, err := os.ReadFile(p)
	// 途中で切れたファイルや、書き換わったファイルは、JSONとして読めても中身が欠けることがあるので、ハッシュで確かめる
	if err != nil || len(file) < sha256.Size {
		return nil, false
	}
	data := file[sha256.Size:]
	if sum := sha256.Sum256(data); !bytes.Equal(sum[:], file[:sha256.Size]) {
		return nil, false
	}
	if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > touchEvery {
		now := time.Now()
		os.Chtimes(p, now, now)
	}
	return data, true
}

// 書けなくても、次の実行で作り直すだけなので、エラーは返さない。読む側が途中のファイルを読まないように、別名で書いて付け替える。
func (s diskStore) put(key string, data []byte) {
	p := s.path(key)
	if os.MkdirAll(filepath.Dir(p), 0o700) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(p), "tmp-*")
	if err != nil {
		return
	}
	sum := sha256.Sum256(data)
	_, err = f.Write(append(sum[:], data...))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
}

// UseDiskCache は、スライスごとの結果を dir に置く。2つ目の戻り値で、前の置き場に戻す。dir を作れなければ、置き場を
// 変えずにエラーを返す。
func UseDiskCache(dir string) (func(), error) {
	prev := cacheStore
	restore := func() { cacheStore = prev }
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return restore, err
	}
	trimCache(dir)
	cacheStore = diskStore{dir}
	return restore, nil
}

func trimCache(dir string) {
	mark := filepath.Join(dir, trimMark)
	if info, err := os.Stat(mark); err == nil && time.Since(info.ModTime()) < trimEvery {
		return
	}
	removeCacheFiles(dir, time.Now().Add(-cacheUnused))
	os.WriteFile(mark, nil, 0o600)
}

// CleanCache は、dir に置いた結果を全部消す。
func CleanCache(dir string) error {
	err := removeCacheFiles(dir, time.Time{})
	if rerr := os.Remove(filepath.Join(dir, trimMark)); err == nil && !os.IsNotExist(rerr) {
		err = rerr
	}
	return err
}

// dir の下の、置き場が作った形のファイルのうち、before より前に使ったものを消す。before がゼロなら全部。
// 置き場のディレクトリは利用者が指定できるので、ほかのファイルは消さない。
func removeCacheFiles(dir string, before time.Time) error {
	subs, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var first error
	for _, sub := range subs {
		if !sub.IsDir() || len(sub.Name()) != 2 || !isHex(sub.Name()) {
			continue
		}
		d := filepath.Join(dir, sub.Name())
		files, err := os.ReadDir(d)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		for _, f := range files {
			name := f.Name()
			if !(len(name) == 64 && isHex(name)) && !strings.HasPrefix(name, "tmp-") {
				continue
			}
			if !before.IsZero() {
				if info, err := f.Info(); err != nil || info.ModTime().After(before) {
					continue
				}
			}
			if err := os.Remove(filepath.Join(d, name)); err != nil && !os.IsNotExist(err) && first == nil {
				first = err
			}
		}
		os.Remove(d) // 空なら消える
	}
	return first
}

func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
