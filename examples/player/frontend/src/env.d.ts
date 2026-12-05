/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Production-only: origin of the Hestia server when it differs from the page. */
  readonly VITE_HESTIA_BASE_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
