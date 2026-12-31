import { describe, expect, it } from "vitest";
import type { BalanceResponse } from "@/api/client/types.gen";
import { freeCompute, onlyOwnModelsRun, renewalDay } from "./free-compute";

function balance(over: Partial<BalanceResponse>, left = "63.40") {
  return {
    currency: "RUB",
    exhausted: true,
    locked: false,
    viewer_is_payer: true,
    amount: "0.00",
    free_compute: {
      left,
      monthly: "100.00",
      renews_at: "2027-01-01T00:00:00Z",
    },
    ...over,
  } satisfies BalanceResponse;
}

describe("freeCompute", () => {
  it("is the share of the month used", () => {
    expect(freeCompute(balance({}))).toMatchObject({
      percent: 37,
      used: false,
    });
  });

  it("reads 100% only once nothing is left", () => {
    expect(freeCompute(balance({}, "0.01"))?.percent).toBe(99);
    expect(freeCompute(balance({}, "0.00"))).toMatchObject({
      percent: 100,
      used: true,
    });
  });

  it("is absent where none is given", () => {
    expect(freeCompute(balance({ free_compute: null }))).toBeNull();
  });
});

describe("onlyOwnModelsRun", () => {
  it("holds with neither a plan nor money", () => {
    expect(onlyOwnModelsRun(balance({}))).toBe(true);
    expect(onlyOwnModelsRun(balance({ exhausted: false }))).toBe(false);
    expect(onlyOwnModelsRun(balance({ free_compute: null }))).toBe(false);
  });
});

it("names the renewal day in UTC", () => {
  expect(renewalDay(new Date("2027-01-01T00:00:00Z"), "en")).toBe("January 1");
});
