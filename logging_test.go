package logging_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/takauma/logging"
)

// readFile ファイルの中身を読みます.
func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// captureStdout f を実行している間に標準出力へ書かれた内容を返します.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	f()
	os.Stdout = old
	w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

// expectPanic f が panic し、そのメッセージに want が含まれることを確かめます.
func expectPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("panic しませんでした")
		}
		if !strings.Contains(fmt.Sprint(r), want) {
			t.Fatalf("panic のメッセージ = %q, %q を含むはず", r, want)
		}
	}()
	f()
}

func TestFormat(t *testing.T) {
	dir := t.TempDir()
	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.DEBUG, logging.NONE))
	defer l.Close()
	l.Info("hello", "[x]", 1) // メッセージが "[" で始まっても欠けない
	l.Warn("[start]")

	got := readFile(t, filepath.Join(dir, "app.log"))
	re := regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3} (INFO |WARN ) github\.com/takauma/logging_test\.TestFormat:\d+ (.*)$`)
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("行数 = %d, 2 のはず:\n%s", len(lines), got)
	}
	for i, want := range []string{"hello [x] 1", "[start]"} {
		m := re.FindStringSubmatch(lines[i])
		if m == nil {
			t.Fatalf("%d 行目の形式が違う: %q", i+1, lines[i])
		}
		if m[2] != want {
			t.Errorf("%d 行目のメッセージ = %q, %q のはず", i+1, m[2], want)
		}
	}
}

func TestLevels(t *testing.T) {
	dir := t.TempDir()
	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.WARN, logging.ERROR))
	defer l.Close()
	out := captureStdout(t, func() {
		l.Debug("d")
		l.Info("i")
		l.Warn("w")
		l.Error("e")
	})
	file := readFile(t, filepath.Join(dir, "app.log"))
	if strings.Contains(file, " d\n") || strings.Contains(file, " i\n") || !strings.Contains(file, " w\n") || !strings.Contains(file, " e\n") {
		t.Errorf("ファイルには WARN 以上だけが出るはず:\n%s", file)
	}
	if strings.Contains(out, " w\n") || !strings.Contains(out, " e\n") {
		t.Errorf("コンソールには ERROR だけが出るはず:\n%s", out)
	}
}

func TestFileLevelNoneDoesNotCreateFile(t *testing.T) {
	dir := t.TempDir()
	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.NONE, logging.NONE))
	l.Error("e")
	l.Close()
	if _, err := os.Stat(filepath.Join(dir, "app.log")); !os.IsNotExist(err) {
		t.Errorf("ファイルに出力しない設定ではログファイルを作らないはず: %v", err)
	}
}

func TestEmptyFileNamePanics(t *testing.T) {
	for _, name := range []string{"", "  ", "/"} {
		expectPanic(t, "ファイル名が空", func() {
			logging.NewConfig(t.TempDir(), name, logging.DEBUG, logging.NONE)
		})
	}
}

func TestUnwritableFolderPanics(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-folder")
	expectPanic(t, "ログファイルを開けません", func() {
		logging.NewLogger(logging.NewConfig(missing, "app", logging.DEBUG, logging.NONE))
	})
}

func TestEmptyPathUsesCurrentFolder(t *testing.T) {
	dir := t.TempDir()
	wd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	l := logging.NewLogger(logging.NewConfig("", "/app", logging.DEBUG, logging.NONE))
	l.Info("x")
	l.Close()
	if !strings.Contains(readFile(t, filepath.Join(dir, "app.log")), " x\n") {
		t.Error("パスが空なら今のフォルダの app.log に出るはず")
	}
}

func TestRotateOldFileOnStart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	if err := os.WriteFile(path, []byte("old\n"), 0644); err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().AddDate(0, 0, -1)
	if err := os.Chtimes(path, yesterday, yesterday); err != nil {
		t.Fatal(err)
	}

	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.DEBUG, logging.NONE))
	l.Info("new")
	l.Close()

	archived := filepath.Join(dir, "app"+yesterday.Format("_20060102")+".log")
	if got := readFile(t, archived); got != "old\n" {
		t.Errorf("前日のログは %s に退避されるはず: %q", archived, got)
	}
	if got := readFile(t, path); strings.Contains(got, "old") || !strings.Contains(got, " new\n") {
		t.Errorf("今日のログファイルには新しいログだけが入るはず: %q", got)
	}
}

func TestRotateWhenDayChanges(t *testing.T) {
	dir := t.TempDir()
	day1 := time.Date(2026, 1, 1, 23, 59, 0, 0, time.Local)
	day2 := day1.Add(2 * time.Minute)
	clock := day1
	defer logging.SetNowForTest(func() time.Time { return clock })()

	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.DEBUG, logging.NONE))
	defer l.Close()
	l.Info("first")
	clock = day2
	l.Info("second")

	if got := readFile(t, filepath.Join(dir, "app_20260101.log")); !strings.Contains(got, " first\n") || strings.Contains(got, "second") {
		t.Errorf("1日目のログだけが app_20260101.log に退避されるはず: %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "app.log")); !strings.Contains(got, " second\n") || strings.Contains(got, "first") {
		t.Errorf("2日目のログだけが app.log に入るはず: %q", got)
	}
}

func TestArchiveDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	day1 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	clock := day1
	defer logging.SetNowForTest(func() time.Time { return clock })()
	// 同じ日付の退避先がすでにある
	if err := os.WriteFile(filepath.Join(dir, "app_20260101.log"), []byte("earlier\n"), 0644); err != nil {
		t.Fatal(err)
	}

	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.DEBUG, logging.NONE))
	defer l.Close()
	l.Info("first")
	clock = day1.AddDate(0, 0, 1)
	l.Info("second")

	if got := readFile(t, filepath.Join(dir, "app_20260101.log")); got != "earlier\n" {
		t.Errorf("既存の退避ファイルを上書きしてはいけない: %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "app_20260101_2.log")); !strings.Contains(got, " first\n") {
		t.Errorf("番号付きの名前で退避されるはず: %q", got)
	}
}

func TestConcurrent(t *testing.T) {
	dir := t.TempDir()
	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.DEBUG, logging.NONE))
	const workers, each = 20, 100
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if i%2 == 0 {
					l.Info("worker", w, i)
				} else {
					l.Warn("worker", w, i)
				}
			}
		}(w)
	}
	wg.Wait()
	l.Close()

	lines := strings.Split(strings.TrimSuffix(readFile(t, filepath.Join(dir, "app.log")), "\n"), "\n")
	if len(lines) != workers*each {
		t.Fatalf("行数 = %d, %d のはず", len(lines), workers*each)
	}
	for _, line := range lines {
		isInfo := strings.Contains(line, " INFO  ")
		even := regexp.MustCompile(` worker \d+ \d*[02468]$`).MatchString(line)
		if isInfo != even { // レベルが別のゴルーチンのものと混ざっていない
			t.Fatalf("レベルとメッセージが合っていない: %q", line)
		}
	}
}

func TestReopenAfterClose(t *testing.T) {
	dir := t.TempDir()
	l := logging.NewLogger(logging.NewConfig(dir, "app", logging.DEBUG, logging.NONE))
	l.Info("a")
	l.Close()
	l.Info("b") // 閉じたあとでも書き込める
	l.Close()
	got := readFile(t, filepath.Join(dir, "app.log"))
	if !strings.Contains(got, " a\n") || !strings.Contains(got, " b\n") {
		t.Errorf("閉じたあとのログも追記されるはず: %q", got)
	}
}
