importScripts('./wasm_exec.js');

const ready = (async () => {
  const go = new Go();
  let result;
  if (WebAssembly.instantiateStreaming) {
    try {
      result = await WebAssembly.instantiateStreaming(fetch('./settlers2.wasm'), go.importObject);
    } catch (_) {
      const bytes = await (await fetch('./settlers2.wasm')).arrayBuffer();
      result = await WebAssembly.instantiate(bytes, go.importObject);
    }
  } else {
    const bytes = await (await fetch('./settlers2.wasm')).arrayBuffer();
    result = await WebAssembly.instantiate(bytes, go.importObject);
  }
  go.run(result.instance);
})();

self.onmessage = async (event) => {
  const { id, action, payload } = event.data;
  try {
    await ready;
    if (action === 'preview') {
      const res = self.settlersGeneratePreview(payload);
      if (res.error) self.postMessage({ id, error: res.error });
      else self.postMessage({ id, preview: res.preview });
      return;
    }
    if (action === 'swd') {
      const res = self.settlersGenerateSWD(payload);
      if (res.error) self.postMessage({ id, error: res.error });
      else self.postMessage({ id, swd: res.swd }, [res.swd.buffer]);
      return;
    }
    self.postMessage({ id, error: 'Unknown worker action: ' + action });
  } catch (err) {
    self.postMessage({ id, error: err && err.message ? err.message : String(err) });
  }
};
