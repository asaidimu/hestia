import { createContext, useContext } from "react";
import type { Backend } from "../services/hestia";

export const BackendContext = createContext<Backend | null>(null);

export function useBackend(): Backend {
  const backend = useContext(BackendContext);
  if (!backend) throw new Error("useBackend must be used inside a signed-in session");
  return backend;
}
