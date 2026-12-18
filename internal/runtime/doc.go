// Package runtime holds yy's agent-independent runtime kernel: the pieces
// that classify a turn, format tool arguments and numbers, evaluate the
// calculator, read web pages and run web searches. It never imports the app,
// the views or the platform layer, so both the headless entry and the
// windowed app can use it.
package runtime
