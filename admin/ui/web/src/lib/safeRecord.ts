const UNSAFE_KEYS = new Set(["__proto__", "constructor", "prototype"]);

/**
 * Returns true when `key` is safe to assign as a property on a plain object
 * without risking prototype pollution.
 */
export function isSafeKey(key: string): boolean {
  return !UNSAFE_KEYS.has(key);
}
