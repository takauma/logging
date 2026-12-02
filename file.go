package logging

import "os"

// fileExist ファイルが存在するかチェックします.
func fileExist(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
