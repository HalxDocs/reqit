import { describe, it, expect } from "vitest";
import { rowsToHtml, renderTemplate } from "./visualizerRegistry";

describe("rowsToHtml escapes remote cell data", () => {
  it("neutralizes markup/script payloads in cells", () => {
    const html = rowsToHtml([{ x: `<img src=x onerror="alert(1)">`, y: "<script>alert(2)</script>" }]);
    expect(html).not.toContain("<img");
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;img src=x onerror=&quot;alert(1)&quot;&gt;");
    expect(html).toContain("&lt;script&gt;alert(2)&lt;/script&gt;");
  });

  it("still renders plain values and structure", () => {
    const html = rowsToHtml([{ a: 1, b: "two" }]);
    expect(html).toBe(
      `<tr><td style="padding:6px;border-top:1px solid #2A2A2A">1</td><td style="padding:6px;border-top:1px solid #2A2A2A">two</td></tr>`,
    );
  });
});

describe("renderTemplate", () => {
  it("escapes {{field}} substitutions", () => {
    const out = renderTemplate("<div>{{name}}</div>", { name: "<b>x</b>" }, "");
    expect(out).toBe("<div>&lt;b&gt;x&lt;/b&gt;</div>");
  });
});
