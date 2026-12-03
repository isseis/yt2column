/** One sRGB channel of a #rrggbb colour, from 0 to 1. */
function channel(colour: string, start: number): number {
  return parseInt(colour.slice(start, start + 2), 16) / 255;
}

/** The WCAG 2.2 linear form of one sRGB channel. */
function linear(value: number): number {
  return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
}

/**
 * The relative luminance WCAG 2.2 defines for a #rrggbb colour.
 * Rejects any string outside #rrggbb (case-insensitive) instead of returning NaN.
 */
export function luminance(colour: string): number {
  if (!/^#[0-9a-fA-F]{6}$/.test(colour)) {
    throw new Error(`colour "${colour}" is not a #rrggbb hex string`);
  }
  return (
    0.2126 * linear(channel(colour, 1)) +
    0.7152 * linear(channel(colour, 3)) +
    0.0722 * linear(channel(colour, 5))
  );
}

/** The contrast ratio WCAG 2.2 defines for two #rrggbb colours. */
export function contrast(first: string, second: string): number {
  const lighter = Math.max(luminance(first), luminance(second));
  const darker = Math.min(luminance(first), luminance(second));
  return (lighter + 0.05) / (darker + 0.05);
}
