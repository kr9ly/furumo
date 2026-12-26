//go:build unix

package model

import (
	"syscall"
	"testing"
	"time"
)

// プロセスがここまでに使ったCPU時間（ユーザー時間とシステム時間の和）。
func cpuTime(t *testing.T) time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("CPU時間を読めない: %v", err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
