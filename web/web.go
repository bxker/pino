// Package web holds the app that runs in the browser, built into the server.
package web

import (
	"embed"
	"io/fs"
)

//go:embed app
var files embed.FS

// App is the app's files, with index.html at the top.
func App() fs.FS {
	app, err := fs.Sub(files, "app")
	if err != nil {
		panic(err) // only for an invalid name
	}
	return app
}
