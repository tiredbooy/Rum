import { describe, expect, it } from "vitest";
import { ruleFor } from "./site-rules";

describe("ruleFor", () => {
  it("matches the host", () => {
    const rules = [{ host: "cdn.example", folder: "/v", night: true }];
    expect(ruleFor("https://cdn.example/a.zip", rules)?.folder).toBe("/v");
    expect(ruleFor("https://other.example/a.zip", rules)).toBeUndefined();
  });
});
