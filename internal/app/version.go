package app

// Version is the build version shown by `yy --version` and `/doctor`. A
// release build sets it with -ldflags "-X yy/internal/app.Version=v0.1.0".
var Version = "dev"
