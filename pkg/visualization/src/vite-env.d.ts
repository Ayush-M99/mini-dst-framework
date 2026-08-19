/// <reference types="vite/client" />

// Typed build-time configuration. VITE_BACKEND selects which backend the
// bundle talks to: the Go server (default) or the WebAssembly engine that
// runs in the browser for the static public deployment.
interface ImportMetaEnv {
  readonly VITE_BACKEND?: 'server' | 'wasm';
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
