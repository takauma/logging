package logging

import "strings"

// Config ログ設定構造体.
type Config struct {
	filePath     string
	fileName     string
	levelFile    Level
	levelConsole Level
}

// NewConfig ログ設定を作成します.
//
// filePath はログファイルを置くフォルダです. 空のときは今のフォルダに置きます.
// fileName はログファイルの名前（拡張子 .log は付けない）です.
// fileName が空のとき（空白や "/" だけのときも含む）は、設定の漏れに気づかないまま
// ログが出ない状態で動き続けないよう、panic します.
func NewConfig(filePath, fileName string, levelFile, levelConsole Level) *Config {
	name := strings.TrimLeft(strings.TrimSpace(fileName), `/\`)
	if name == "" {
		panic("logging: ログのファイル名が空です。NewConfig の fileName を指定してください")
	}
	return &Config{
		filePath:     filePath,
		fileName:     name,
		levelFile:    levelFile,
		levelConsole: levelConsole,
	}
}
