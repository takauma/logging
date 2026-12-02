# logging

Go のシンプルなログ出力ライブラリです。コンソールとファイルに、それぞれ別のレベルでログを出力します。

- コンソールとファイルで、出力するログレベルを分けられる
- ログを出力した関数名と行番号を自動で付ける
- 日付が変わると、前日のログファイルを `名前_YYYYMMDD.log` に退避する
- 複数のゴルーチンから同時に使える
- 設定の間違い（ファイル名が空、フォルダがない など）は、起動時に止めて知らせる

## インストール

```sh
go get github.com/takauma/logging
```

Go 1.22.2 以降が必要です。

## 使い方

```go
package main

import (
	"errors"

	"github.com/takauma/logging"
)

func main() {
	// logs/app.log に DEBUG 以上、コンソールに INFO 以上を出力する
	logger := logging.NewLogger(logging.NewConfig("logs", "app", logging.DEBUG, logging.INFO))
	defer logger.Close()

	logger.Info("サーバーを起動しました", "port", 8080)
	logger.Debug("設定を読み込みました", map[string]int{"workers": 4})
	logger.Warn("接続をやり直します", 3, "回目")
	logger.Error("データベースに接続できません:", errors.New("connection refused"))
}
```

`logs/app.log` には次のように出力されます（コンソールには DEBUG の行を除いた同じ内容が出力されます）。

```
2026-12-02 13:04:56.246 INFO  main.main:14 サーバーを起動しました port 8080
2026-12-02 13:04:56.247 DEBUG main.main:15 設定を読み込みました map[workers:4]
2026-12-02 13:04:56.247 WARN  main.main:16 接続をやり直します 3 回目
2026-12-02 13:04:56.247 ERROR main.main:17 データベースに接続できません: connection refused
```

形式は `日時（ミリ秒まで） レベル 関数名:行番号 メッセージ` です。
メッセージは、渡した引数を空白で区切ってつなげたものになります。

## 設定

```go
logging.NewConfig(filePath, fileName string, levelFile, levelConsole logging.Level) *logging.Config
```

| 引数 | 説明 |
| --- | --- |
| `filePath` | ログファイルを置くフォルダ。空のときは今のフォルダ |
| `fileName` | ログファイルの名前（拡張子 `.log` は付けない）。空にはできない |
| `levelFile` | ファイルに出力する最低のレベル |
| `levelConsole` | コンソール（標準出力）に出力する最低のレベル |

### ログレベル

`DEBUG` < `INFO` < `WARN` < `ERROR` < `NONE` の順で、指定したレベル以上のログが出力されます。
`NONE` を指定すると、その出力先には何も出力しません（ファイルの場合は、ログファイルも作りません）。

## ログファイルの退避

ログファイルは日ごとに分けられます。日付が変わって最初のログを書くとき（または、起動時に前日以前のログファイルが残っていたとき）は、
それまでのログファイルを `名前_YYYYMMDD.log` に名前を変えて残し、新しいログファイルを作ります。
同じ名前の退避ファイルがすでにあるときは、上書きせずに `名前_YYYYMMDD_2.log` のように番号を付けます。

## エラーのときの動き

| 状況 | 動き |
| --- | --- |
| `fileName` が空 | `NewConfig` で panic する |
| ログファイルを開けない（フォルダがない、書き込む権限がない など） | `NewLogger` で panic する |
| 運用中にログファイルに書き込めなくなった（ディスクがいっぱい など） | アプリは止めずに、標準エラーに知らせて、そのログのファイル出力だけを飛ばす。書き込めるようになったら、そのことも標準エラーに知らせる |

設定の間違いを起動時に止めるのは、ログが出ていないことに気づかないまま運用してしまうのを防ぐためです。

## 終了するとき

ログファイルは開いたままにして書き込みます。プログラムを終了するときは `Close` を呼んでください
（呼ばなくても、プロセスが終われば OS が閉じます）。`Close` のあとにログを出力すると、ログファイルを開き直して書き込みます。

## ライセンス

[MIT License](LICENSE)
