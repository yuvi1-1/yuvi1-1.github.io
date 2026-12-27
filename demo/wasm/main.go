//go:build js && wasm

// Command wasm exposes the demo cluster to the page as window.raftDemo.
package main

import (
	"syscall/js"

	"github.com/yuvi1-1/yuvi1-1.github.io/demo/cluster"
)

var c *cluster.Cluster

func events(ev []cluster.Event) any {
	out := make([]any, len(ev))
	for i, e := range ev {
		out[i] = e.Pack()
	}
	return out
}

func main() {
	api := map[string]any{
		"open": js.FuncOf(func(js.Value, []js.Value) any {
			var ev []cluster.Event
			c, ev = cluster.Opening()
			return events(ev)
		}),
		"advance": js.FuncOf(func(_ js.Value, a []js.Value) any { return events(c.Advance(int64(a[0].Int()))) }),
		"crash":   js.FuncOf(func(_ js.Value, a []js.Value) any { c.Crash(uint64(a[0].Int())); return nil }),
		"restart": js.FuncOf(func(_ js.Value, a []js.Value) any { c.Restart(uint64(a[0].Int())); return nil }),
		"status": js.FuncOf(func(js.Value, []js.Value) any {
			s := c.Status()
			return map[string]any{"leader": s.Leader, "term": s.Term, "up": s.Up, "acked": s.Acked, "lost": c.Lost() + uint64(len(c.Broken()))}
		}),
	}
	js.Global().Set("raftDemo", api)
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("raftready"))
	select {}
}
