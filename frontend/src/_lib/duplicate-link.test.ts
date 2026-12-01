import { describe, expect, it } from "vitest";
import { findDuplicate } from "./duplicate-link";

describe("findDuplicate", () => {
  it("matches an existing URL and ignores a new one", () => {
    const jobs = [{ id: "1", url: "https://a/file", status: "completed", filename: "file" }];
    expect(findDuplicate(["https://a/file"], jobs)?.id).toBe("1");
    expect(findDuplicate(["https://b/other"], jobs)).toBeUndefined();
  });
});
