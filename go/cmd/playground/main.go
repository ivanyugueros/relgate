//go:build js && wasm

package main

import (
	"encoding/json"
	"github.com/ivanyugueros/relgate/go"
	"syscall/js"
)

func evaluate(_ js.Value, args []js.Value) any {
	e, err := relgate.Compile(args[0].String(), args[1].String())
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	var attrs map[string]string
	if err = json.Unmarshal([]byte(args[5].String()), &attrs); err != nil {
		return map[string]any{"error": "Invalid attributes"}
	}
	d := e.Explain(args[2].String(), args[3].String(), args[4].String(), attrs)
	b, _ := json.Marshal(d)
	return js.Global().Get("JSON").Call("parse", string(b))
}
func main() {
	js.Global().Set("relgate", js.FuncOf(evaluate))
	select {}
}
