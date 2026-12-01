import { describe, expect, it } from "vitest";
import { isSafeKey } from "./safeRecord";

describe("isSafeKey", () => {
  it("rejects prototype-polluting keys", () => {
    expect(isSafeKey("__proto__")).toBe(false);
    expect(isSafeKey("constructor")).toBe(false);
    expect(isSafeKey("prototype")).toBe(false);
  });

  it("accepts normal property keys", () => {
    expect(isSafeKey("status")).toBe(true);
    expect(isSafeKey("created_at__gte")).toBe(true);
    expect(isSafeKey("category")).toBe(true);
  });
});
