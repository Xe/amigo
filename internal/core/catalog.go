package core

import (
	"embed"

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
