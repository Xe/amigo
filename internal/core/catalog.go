package core

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"github.com/pelletier/go-toml/v2"
)

//go:embed active.*.toml
var catalogs embed.FS

func init() {
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	for _, lang := range []string{"en-CA", "pt-BR"} {
		if _, err := bundle.LoadMessageFileFS(catalogs, "active."+lang+".toml"); err != nil {
			panic(err)
		}
	}
}
func messageID(en, pt string) string {
	return fmt.Sprintf("m%x", sha256.Sum256([]byte(en+"\x00"+pt)))[:17]
}
