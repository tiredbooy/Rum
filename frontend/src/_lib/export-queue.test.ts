import { describe, expect, it } from "vitest";
import { rumGetCommand } from "./export-queue";

describe("rumGetCommand", () => {
  it("quotes URLs for the CLI", () => {
    expect(rumGetCommand(["https://a/x", "https://b/y's"])).toBe(
      "rum get 'https://a/x' 'https://b/y'\\''s'",
    );
    expect(rumGetCommand([])).toBe("");
  });
});
