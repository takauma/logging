package logging

import "time"

// SetNowForTest テストのために今の時刻を差し替えます. 戻り値の関数を呼ぶと元に戻ります.
func SetNowForTest(f func() time.Time) (restore func()) {
	old := now
	now = f
	return func() { now = old }
}
