//go:build js && wasm

// Command term is the dict demo: a shell in the page with dict in it.
//
// The demo is a terminal rather than a search box because dict is a
// terminal program, and what is worth showing is the thing it is good
// at — that a misspelling still finds the word, and that the answer
// arrives without anything being installed or fetched. A search box
// would demonstrate a search box.
//
// This build embeds the small half of the corpus (see the dictlite tag in
// package data): the full word list and the three specialist
// dictionaries. GCIDE and WordNet are the other 24.7 MB, which is the
// right trade for a binary installed once and the wrong one for a page
// someone is deciding whether to care about — so they are not embedded,
// they are served beside the page and read a dictzip chunk at a time.
// See web/fetch. The page therefore answers the same words as the
// installed binary while downloading almost none of it.
package main

import (
	"strings"
	"syscall/js"

	"github.com/0magnet/afero"

	"github.com/0magnet/websh/shell"
	"github.com/0magnet/websh/shell/browser"
	"github.com/0magnet/websh/web"

	"github.com/0magnet/dict/web/app"
)

func main() {
	container := js.Global().Get("document").Call("getElementById", "terminal")

	vfs := afero.NewMemMapFs()
	if err := shell.Seed(vfs); err != nil {
		js.Global().Get("console").Call("error", "seed filesystem: "+err.Error())
	}

	browser.Register()
	app.Register()

	sess, err := web.NewSession(container, web.Options{
		FS:   vfs,
		Host: "you@dict",
		// Unifont last, so that `dict :unicode` can draw what it names.
		// It is the only font that covers Unicode, being a 16-pixel
		// bitmap font with a glyph for nearly every assigned code point,
		// and at the end of the stack it is reached only by characters
		// the system monospace does not have -- which is the entire
		// difference between a character table and a screen of boxes.
		// The faces are declared in index.html, which also waits for
		// them before starting this.
		FontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace, Unifont",
	})
	if err != nil {
		js.Global().Get("console").Call("error", "dict term: "+err.Error())
		return
	}

	// The page opens with dict running, since the picker is what it is for:
	// Ctrl+C leaves it for the prompt, where every other subcommand and flag
	// is typed, and typing dict brings it back. ?run= replaces that with
	// commands of the link's own, submitted as though typed, so a link can show
	// a result.
	cmds := linked()
	if len(cmds) == 0 {
		cmds = []string{"dict"}
	}
	for _, c := range cmds {
		sess.Submit(c)
	}

	select {}
}

// linked reads ?run=, splitting on ';' so a link can run more than one.
func linked() []string {
	loc := js.Global().Get("location")
	if !loc.Truthy() {
		return nil
	}
	p := js.Global().Get("URLSearchParams").New(loc.Get("search"))
	if !p.Truthy() {
		return nil
	}
	v := p.Call("get", "run")
	if v.Type() != js.TypeString || v.String() == "" {
		return nil
	}
	var out []string
	for _, c := range strings.Split(v.String(), ";") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}
