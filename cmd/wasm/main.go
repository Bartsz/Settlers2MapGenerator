//go:build js && wasm

package main

import (
	"syscall/js"

	engine "settlers2-final-go/InternalMapManipulation"
)

func jsResult(key string, value any, err error) map[string]any {
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{key: value}
}

func generatePreview(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return map[string]any{"error": "missing payload"}
	}
	preview, err := engine.GeneratePreview([]byte(args[0].String()))
	if err != nil {
		return jsResult("", nil, err)
	}
	return jsResult("preview", string(preview), nil)
}

func generateSWD(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return map[string]any{"error": "missing payload"}
	}
	snap, err := engine.Generate([]byte(args[0].String()))
	if err != nil {
		return jsResult("", nil, err)
	}
	buf := js.Global().Get("Uint8Array").New(len(snap.SWD))
	js.CopyBytesToJS(buf, snap.SWD)
	return jsResult("swd", buf, nil)
}

func main() {
	js.Global().Set("settlersGeneratePreview", js.FuncOf(generatePreview))
	js.Global().Set("settlersGenerateSWD", js.FuncOf(generateSWD))
	select {}
}
