/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** "1" starts the in-browser mock API (development only). */
  readonly VITE_MOCK_API?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
