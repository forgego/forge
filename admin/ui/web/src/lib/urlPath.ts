/**
 * Validates and URL-encodes a single path segment so user-controlled values
 * cannot traverse or rewrite API request paths.
 */
export function pathSegment(value: string | number): string {
  const segment = String(value);
  if (segment === "" || segment === "." || segment === "..") {
    throw new Error("invalid path segment");
  }
  return encodeURIComponent(segment);
}
