package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed launcher/* admin/* shared/*
var assets embed.FS

func Handler(directory string) http.Handler {
	sub, _ := fs.Sub(assets, directory)
	return http.FileServer(http.FS(sub))
}

func ReadFile(name string) ([]byte, error) {
	return assets.ReadFile(name)
}
