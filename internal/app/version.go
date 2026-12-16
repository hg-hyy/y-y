package app

import "github.com/egoist/mygo"

// Version is the build version shown by `yy --version` and `/doctor`. A
// release build sets it with -ldflags "-X yy/internal/app.Version=v0.1.0";
// a build made with `go tool mygo build` falls back to the version of
// mygo.json, which is also what the updater compares against, so the two
// cannot drift apart.
var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	if v := mygo.App.Version(); v != "" {
		Version = v
	}
}
