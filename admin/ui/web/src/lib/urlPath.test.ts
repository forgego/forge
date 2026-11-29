import { describe, expect, it } from "vitest";
import { pathSegment } from "./urlPath";

describe("pathSegment", () => {
  it("leaves plain segments unchanged and stringifies numbers", () => {
    expect(pathSegment("products")).toBe("products");
    expect(pathSegment(42)).toBe("42");
  });

  it("encodes path separators and traversal segments", () => {
    expect(pathSegment("a/b")).toBe("a%2Fb");
    expect(pathSegment("../x")).toBe("..%2Fx");
  });

  it("throws on empty or dot-only segments", () => {
    expect(() => pathSegment("")).toThrowError("invalid path segment");
    expect(() => pathSegment(".")).toThrowError("invalid path segment");
    expect(() => pathSegment("..")).toThrowError("invalid path segment");
  });
});
