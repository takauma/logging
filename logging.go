package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Logger ロガー構造体. 複数のゴルーチンから同時に使えます.
type Logger struct {
	config *Config
	path   string // ログファイルのパス（拡張子まで）. NewLogger で一度だけ組み立てる.

	mu      sync.Mutex // ファイルへの書き込みと退避を1つずつ行う.
	file    *os.File   // 開いているログファイル. まだ開いていない・閉じたあとは nil.
	day     time.Time  // file に書き込んでいる日（その日の0時0分）.
	failing bool       // ファイルへの書き込みに失敗している最中か（エラーを繰り返し報告しないため）.
}

// NewLogger ロガーを取得します.
//
// ファイルに出力する設定のときは、ここでログファイルを開きます（前日以前のログファイルが
// 残っていれば、先に退避します）. フォルダがない・書き込めないなどで開けないときは、
// ログが出ないまま動き続けないよう、panic します.
func NewLogger(config *Config) *Logger {
	l := &Logger{
		config: config,
		path:   filepath.Join(config.filePath, config.fileName) + fileExt,
	}
	if l.writesFile() {
		if err := l.prepareFile(now()); err != nil {
			panic(fmt.Sprintf("logging: ログファイルを開けません: %v", err))
		}
	}
	return l
}

// Debug Debugレベルでログを出力します.
func (l *Logger) Debug(message ...interface{}) {
	l.output(DEBUG, message)
}

// Info Infoレベルでログを出力します.
func (l *Logger) Info(message ...interface{}) {
	l.output(INFO, message)
}

// Warn Warnレベルでログを出力します.
func (l *Logger) Warn(message ...interface{}) {
	l.output(WARN, message)
}

// Error Errorレベルでログを出力します.
func (l *Logger) Error(message ...interface{}) {
	l.output(ERROR, message)
}

// Close ログファイルを閉じます.
//
// プログラムを終了するときに呼んでください（呼ばなくても、プロセスが終われば OS が閉じます）.
// 閉じたあとにログを出力すると、ログファイルを開き直して書き込みます.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

// output レベルに応じて、ログをコンソールとファイルに出力します.
func (l *Logger) output(level Level, message []interface{}) {
	console := checkLevel(level, l.config.levelConsole)
	file := checkLevel(level, l.config.levelFile)
	if !console && !file {
		return
	}
	line := formatLine(now(), level, message)
	if console {
		os.Stdout.WriteString(line)
	}
	if file {
		l.writeFile(line)
	}
}

// writesFile ファイルに出力する設定か（ファイルのレベルが NONE でないか）を返します.
func (l *Logger) writesFile() bool {
	return checkLevel(ERROR, l.config.levelFile)
}

// writeFile ログをファイルに書き込みます.
//
// 運用中に書き込めなくなったとき（ディスクがいっぱい、退避の失敗など）は、アプリを止めずに
// 標準エラーへ知らせて、そのログのファイル出力だけをあきらめます. 失敗が続いている間は
// 最初の1回だけ知らせ、書き込めるようになったらそのことも知らせます.
func (l *Logger) writeFile(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.prepareFile(now())
	if err == nil {
		_, err = l.file.WriteString(line)
	}
	if err != nil {
		if !l.failing {
			fmt.Fprintf(os.Stderr, "logging: ログファイルの書き込みに失敗しました。ログ出力をスキップします: %v\n", err)
		}
		l.failing = true
		return
	}
	if l.failing {
		fmt.Fprintf(os.Stderr, "logging: ログファイルへの書き込みが回復しました: %s\n", l.path)
		l.failing = false
	}
}

// prepareFile 書き込めるようにログファイルを開きます（mu を持って呼びます）.
//
// 日付が変わっていたら、それまでのログファイルを「名前_YYYYMMDD.log」に退避してから、
// 新しいログファイルを作ります. Windows では開いたままのファイルは名前を変えられないので、
// 必ず閉じてから退避します.
func (l *Logger) prepareFile(t time.Time) error {
	today := startOfDay(t)
	if l.file != nil {
		if !l.day.Before(today) {
			return nil // 今日のファイルを開いている
		}
		// 日付が変わった: 閉じて、書き込んでいた日の名前で退避する.
		l.file.Close()
		l.file = nil
		if err := os.Rename(l.path, l.archivePath(l.day)); err != nil {
			return fmt.Errorf("前日のログファイルを退避できません: %w", err)
		}
	} else if info, err := os.Stat(l.path); err == nil && info.ModTime().Before(today) {
		// 前回の起動などで残った前日以前のログファイル: 最終更新日の名前で退避する.
		if err := os.Rename(l.path, l.archivePath(info.ModTime())); err != nil {
			return fmt.Errorf("前日のログファイルを退避できません: %w", err)
		}
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	l.file = f
	l.day = today
	return nil
}

// archivePath 退避先のパス「名前_YYYYMMDD.log」を返します.
// 同じ名前のファイルがすでにあるときは、上書きしないよう「名前_YYYYMMDD_2.log」のように番号を付けます.
func (l *Logger) archivePath(day time.Time) string {
	base := strings.TrimSuffix(l.path, fileExt) + day.Format("_20060102")
	p := base + fileExt
	for i := 2; fileExist(p); i++ {
		p = fmt.Sprintf("%s_%d%s", base, i, fileExt)
	}
	return p
}

// fileExt ログファイルの拡張子.
const fileExt = ".log"

// now 今の時刻を返します（日付の変わり目の動きを確かめるときに差し替えられるようにしています）.
var now = time.Now

// startOfDay その日の0時0分を返します.
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// pkgPrefix このパッケージの関数名の先頭部分（例: "github.com/takauma/logging."）.
// 呼び出し元を探すときに、このパッケージの中の関数を飛ばすために使います.
// （初期化の循環を避けるため、pkgPrefix を使わない startOfDay の名前から求めます.）
var pkgPrefix = func() string {
	name := runtime.FuncForPC(reflect.ValueOf(startOfDay).Pointer()).Name()
	return strings.TrimSuffix(name, "startOfDay")
}()

// formatLine 出力する1行「日時 レベル 関数名:行番号 メッセージ」を作ります.
//
// メッセージは、引数を空白で区切ってつなげたものです（fmt.Sprintln と同じ区切り方）.
// 関数名と行番号は、このパッケージの外でログ出力を呼んだ場所です.
func formatLine(t time.Time, level Level, message []interface{}) string {
	msg := strings.TrimSuffix(fmt.Sprintln(message...), "\n")
	fn, line := caller()
	return fmt.Sprintf("%s %-5s %s:%d %s\n", t.Format("2006-01-02 15:04:05.000"), getLevelString(level), fn, line, msg)
}

// caller このパッケージの外でログ出力を呼んだ関数名（フルパス）と行番号を返します.
// 見つからないときは "???" と 0 を返します.
func caller() (string, int) {
	pcs := make([]uintptr, 16)
	n := runtime.Callers(3, pcs) // runtime.Callers・caller・formatLine は飛ばす
	frames := runtime.CallersFrames(pcs[:n])
	for {
		f, more := frames.Next()
		if !strings.HasPrefix(f.Function, pkgPrefix) {
			return f.Function, f.Line
		}
		if !more {
			return "???", 0
		}
	}
}
