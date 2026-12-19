//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/ivanyugueros/relgate/go"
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

func convert(_ js.Value, args []js.Value) any {
	if args[0].String() == "json" {
		encode := relgate.TypedJSON
		if relgate.IsBlockPolicy(args[1].String()) {
			encode = relgate.BlockJSON
		}
		data, err := encode(args[1].String(), args[2].String())
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"policy": data, "tuples": ""}
	}
	p, t, err := relgate.SnapshotText(args[1].String())
	if err == nil && relgate.IsBlockPolicy(p) {
		p, err = relgate.FormatBlocks(p)
	}
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"policy": p, "tuples": t}
}

func main() {
	js.Global().Set("convertSnapshot", js.FuncOf(convert))
	js.Global().Set("relgate", js.FuncOf(evaluate))
	select {}
}
