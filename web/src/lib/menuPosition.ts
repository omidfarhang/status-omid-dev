export type MenuCoords = {
  top: number;
  left: number;
  placement: "bottom" | "top";
};

type Opts = {
  anchor: DOMRect;
  /** Measured or estimated menu box. */
  menu: { width: number; height: number };
  gap?: number;
  padding?: number;
};

/** Fixed-position coords that stay inside the viewport; flips above when needed. */
export function computeMenuPosition({
  anchor,
  menu,
  gap = 8,
  padding = 8,
}: Opts): MenuCoords {
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const width = Math.min(menu.width, Math.max(0, vw - padding * 2));
  const height = Math.min(menu.height, Math.max(0, vh - padding * 2));

  let left = anchor.right - width;
  left = Math.min(Math.max(padding, left), vw - width - padding);

  const spaceBelow = vh - anchor.bottom - gap - padding;
  const spaceAbove = anchor.top - gap - padding;
  const placeBelow = spaceBelow >= height || spaceBelow >= spaceAbove;

  let top = placeBelow ? anchor.bottom + gap : anchor.top - gap - height;
  top = Math.min(Math.max(padding, top), vh - height - padding);

  return { top, left, placement: placeBelow ? "bottom" : "top" };
}
