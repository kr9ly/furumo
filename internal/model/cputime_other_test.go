//go:build !unix

package model

import (
	"testing"
	"time"
)

var cpuTimeStart = time.Now()

// CPU時間を読めないOSでは、壁時計で代える。
func cpuTime(t *testing.T) time.Duration {
	return time.Since(cpuTimeStart)
}
