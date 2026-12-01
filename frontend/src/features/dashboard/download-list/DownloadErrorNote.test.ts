import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { DownloadErrorNote } from "./DownloadErrorNote";

const render = (props: { code?: string; error: string }) =>
  renderToStaticMarkup(createElement(DownloadErrorNote, props));

describe("DownloadErrorNote", () => {
  it("shows the plain message and a Retry button", () => {
    const html = renderToStaticMarkup(
      createElement(DownloadErrorNote, {
        code: "network_down",
        error: "dial tcp 1.2.3.4:443: i/o timeout",
        onRetry: () => {},
      }),
    );
    expect(html).toContain("Connection lost.");
    expect(html).toContain("Retry");
    const fixed = renderToStaticMarkup(
      createElement(DownloadErrorNote, {
        code: "unknown",
        error: "seg",
        onFix: () => {},
      }),
    );
    expect(fixed).toContain("A segment failed.");
    expect(fixed).toContain("Fix");
    expect(html).toContain('title="dial tcp 1.2.3.4:443: i/o timeout"');
  });

  it("tells the user a blocked site is unreachable, not that the internet is down", () => {
    const html = render({ code: "site_unreachable", error: "dial tcp: i/o timeout" });
    expect(html).toContain("This site is unreachable.");
    expect(html).not.toMatch(/internet/i);
  });

  it("uses the unknown message when the code is missing", () => {
    expect(render({ error: "boom" })).toContain("Download failed.");
  });
});
