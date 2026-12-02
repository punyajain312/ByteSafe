import type { CSSProperties } from "react";

import type { FileKind } from "./types";

/** Sets --tone to the colour of a kind of file, for .tone-soft and friends. */
export function kindTone(kind: FileKind): CSSProperties {
  return { "--tone": `var(--kind-${kind})` } as CSSProperties;
}
