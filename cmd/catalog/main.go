// Command catalog maintains the same semantic IDs in both language files.
package main

import (
	"fmt"
	"github.com/pelletier/go-toml/v2"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func main() {
	keys := map[string]bool{}
	re := regexp.MustCompile(`(?:core\.(T|Count)\(r,\s*|\{\{t\s+)"([a-z_]+\.[a-z_]+)"`)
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
			keys[m[2]] = m[1] == "Count"
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	var ids []string
	for id := range keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(os.Args) > 1 && os.Args[1] == "extract" {
		for _, id := range ids {
			fmt.Println(id)
		}
		return
	}
	merge := len(os.Args) > 1 && os.Args[1] == "merge"
	for _, lang := range []string{"en-CA", "pt-BR"} {
		path := "internal/core/active." + lang + ".toml"
		data, e := os.ReadFile(path)
		if e != nil {
			panic(e)
		}
		var messages map[string]any
		if err := toml.Unmarshal(data, &messages); err != nil {
			panic(err)
		}
		for _, id := range ids {
			value, ok := messages[id]
			if !ok && merge {
				if keys[id] {
					messages[id] = map[string]string{"one": "", "other": ""}
				} else {
					messages[id] = ""
				}
				continue
			}
			if keys[id] {
				forms, _ := value.(map[string]any)
				for _, form := range []string{"one", "other"} {
					text, _ := forms[form].(string)
					if !strings.Contains(text, "{{.Count}}") || strings.Contains(strings.ReplaceAll(text, "{{.Count}}", ""), "{{") {
						panic(path + ": invalid plural " + id)
					}
				}
			} else if text, _ := value.(string); strings.TrimSpace(text) == "" || strings.Contains(text, "{{") {
				panic(path + ": missing or invalid " + id)
			}
		}
		for id := range messages {
			if _, ok := keys[id]; !ok {
				panic(path + ": stale " + id)
			}
		}
		if merge {
			b, e := toml.Marshal(messages)
			if e != nil {
				panic(e)
			}
			if e = os.WriteFile(path, b, 0644); e != nil {
				panic(e)
			}
		}
	}
	fmt.Println(len(keys), "message pairs")
}
