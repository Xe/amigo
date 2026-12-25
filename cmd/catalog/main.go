// Command catalog extracts bilingual literals from Go and templ sources.
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/pelletier/go-toml/v2"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func main() {
	const literal = `("(?:[^"\\]|\\.)*")`
	re := regexp.MustCompile(`(?:core\.T\(\s*[^,]+,\s*|\{\{\s*t\s+)` + literal + `[,\s]+` + literal)
	en, pt := map[string]string{}, map[string]string{}
	err := filepath.Walk("internal", func(path string, info os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if !(strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".templ")) || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_templ.go") {
			return nil
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			a, e := strconv.Unquote(m[1])
			if e != nil {
				return e
			}
			b, e := strconv.Unquote(m[2])
			if e != nil {
				return e
			}
			if a == "" || b == "" {
				return fmt.Errorf("empty message in %s", path)
			}
			id := fmt.Sprintf("m%x", sha256.Sum256([]byte(a+"\x00"+b)))[:17]
			en[id] = a
			pt[id] = b
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	for lang, msg := range map[string]map[string]string{"en-CA": en, "pt-BR": pt} {
		path := "internal/core/active." + lang + ".toml"
		data, e := toml.Marshal(msg)
		if e != nil {
			panic(e)
		}
		if len(os.Args) > 1 && os.Args[1] == "check" {
			old, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(old, data) {
				panic("stale " + path)
			}
		} else if e = os.WriteFile(path, data, 0644); e != nil {
			panic(e)
		}
	}
	fmt.Println(len(en), "message pairs")
}
