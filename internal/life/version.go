package life

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"strings"
)

//go:embed *.go
var source embed.FS

// Version 是模拟层源码的摘要：代码一变它就变，不依赖版本控制。
func Version() string {
	h := sha256.New()
	files, err := source.ReadDir(".")
	if err != nil {
		panic(err)
	}
	for _, f := range files { // ReadDir 已按文件名排序
		if strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		b, err := source.ReadFile(f.Name())
		if err != nil {
			panic(err)
		}
		fmt.Fprintf(h, "%s %d\n%s", f.Name(), len(b), b)
	}
	return fmt.Sprintf("life-%x", h.Sum(nil)[:6])
}
