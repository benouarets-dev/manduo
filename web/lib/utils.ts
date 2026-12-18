export { cn } from "cn"

/** Weiches Scrollen, außer das System wünscht reduzierte Bewegung (WCAG 2.3.3). */
export function scrollBehavior(): ScrollBehavior {
  return typeof window !== "undefined" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
    ? "auto"
    : "smooth"
}
