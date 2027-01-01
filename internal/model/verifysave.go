package model

// SaveVerify は、テストが使う。6つの検証モードのいまの値を覚え、その値に戻す関数を返す。
func SaveVerify() (restore func()) {
	memo, cache, store := verifyGraphMemo, verifyCache, cacheStore
	stepLog, stepKey, cannot, guide := verifyStepLog, verifyStepKey, verifyE2ECannot, verifyE2EGuide
	return func() {
		verifyGraphMemo, verifyCache, cacheStore = memo, cache, store
		verifyStepLog, verifyStepKey, verifyE2ECannot, verifyE2EGuide = stepLog, stepKey, cannot, guide
	}
}

// SuspendVerify は、テストが使う。6つの検証モードを全部切り、切る前の値に戻す関数を返す。
func SuspendVerify() (restore func()) {
	restore = SaveVerify()
	VerifyGraphMemo(false)
	VerifyCache(false)
	VerifyStepLog(false)
	VerifyStepKey(false)
	VerifyE2ECannot(false)
	VerifyE2EGuide(false)
	return restore
}
