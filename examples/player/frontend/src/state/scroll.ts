import { createContext, type RefObject } from "react";

/** The element that scrolls the page content, so lists can virtualise against it. */
export const ScrollContext = createContext<RefObject<HTMLElement | null> | null>(null);
