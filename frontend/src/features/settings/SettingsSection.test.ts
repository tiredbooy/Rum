import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { SettingsSection } from "./SettingsSection";

describe("SettingsSection", () => {
  it("renders eager cards immediately", () => {
    const html = renderToStaticMarkup(
      createElement(SettingsSection, { eager: true, children: createElement("p", null, "General") }),
    );
    expect(html).toContain("General");
  });

  it("keeps a placeholder until the card is near the viewport", () => {
    const html = renderToStaticMarkup(
      createElement(SettingsSection, { children: createElement("p", null, "Night plan") }),
    );
    expect(html).not.toContain("Night plan");
    expect(html).toContain("aria-hidden");
  });
});
