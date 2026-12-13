import { describe, expect, it } from "vitest";
import { isAuthFlowPath, isDeclaredCrawler } from "./crawler-gate";

describe("isAuthFlowPath", () => {
  it("covers the sign-in pages and the Kratos self-service paths", () => {
    expect(isAuthFlowPath("/auth/login")).toBe(true);
    expect(isAuthFlowPath("/auth/recovery")).toBe(true);
    expect(isAuthFlowPath("/self-service/login/browser")).toBe(true);
    expect(isAuthFlowPath("/self-service/recovery/browser")).toBe(true);
  });

  it("leaves every other path alone", () => {
    expect(isAuthFlowPath("/")).toBe(false);
    expect(isAuthFlowPath("/authors")).toBe(false);
    expect(isAuthFlowPath("/invite/abc")).toBe(false);
    expect(isAuthFlowPath("/skills/some-skill/")).toBe(false);
  });
});

describe("isDeclaredCrawler", () => {
  it("catches crawlers that link to their info page", () => {
    expect(
      isDeclaredCrawler(
        "Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; Reflectionbot/1.0; +https://reflection.ai/bot) Chrome/159.0.0.0 Safari/537.36"
      )
    ).toBe(true);
    expect(
      isDeclaredCrawler(
        "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
      )
    ).toBe(true);
  });

  it("lets browsers through, including a phone named like a bot", () => {
    expect(
      isDeclaredCrawler(
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
      )
    ).toBe(false);
    expect(
      isDeclaredCrawler(
        "Mozilla/5.0 (Linux; Android 13; CUBOT X70) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36"
      )
    ).toBe(false);
    expect(isDeclaredCrawler(null)).toBe(false);
  });
});
