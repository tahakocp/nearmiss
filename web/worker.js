importScripts("wasm_exec.js");

const ready = (async () => {
  const go = new Go();
  const res = await WebAssembly.instantiateStreaming(fetch("nearmiss.wasm"), go.importObject);
  go.run(res.instance);
})();

onmessage = async (e) => {
  await ready;
  const { csv, start, hours, km } = e.data;
  let last = -1;
  const out = nearmissScreen(csv, start, hours, km, (f) => {
    const p = Math.floor(f * 100);
    if (p !== last) { last = p; postMessage({ progress: f }); }
  });
  postMessage({ result: JSON.parse(out) });
};
