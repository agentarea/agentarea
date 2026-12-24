import { describe, expect, it } from "vitest";
import { parseFrontmatter } from "./frontmatter";

describe("parseFrontmatter", () => {
  it("splits the header from the instructions", () => {
    const parsed = parseFrontmatter("---\nname: seo\n---\n# Steps\n");
    expect(parsed.frontmatter).toEqual({ name: "seo" });
    expect(parsed.rawFrontmatter).toBe("name: seo");
    expect(parsed.body).toBe("# Steps\n");
  });

  it("keeps a file without a header, and one whose header is not YAML, readable", () => {
    expect(parseFrontmatter("# Steps").body).toBe("# Steps");
    const broken = parseFrontmatter("---\na: [b\n---\nbody");
    expect(broken.frontmatter).toEqual({});
    expect(broken.body).toBe("body");
  });
});
