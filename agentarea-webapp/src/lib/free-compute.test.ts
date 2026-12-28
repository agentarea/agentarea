import { describe, expect, it } from "vitest";
import type { BalanceResponse } from "@/api/client/types.gen";
import { freeCompute, renewalDay } from "./free-compute";

const free = {
  left: "63.00",
  monthly: "100.00",
  renews_at: "2027-01-01T00:00:00Z",
};

function balance(over: Partial<BalanceResponse>): BalanceResponse {
  return {
    currency: "RUB",
    exhausted: true,
    locked: false,
    viewer_is_payer: true,
    amount: "0.00",
    free_compute: free,
    ...over,
  };
}

describe("freeCompute", () => {
  it("is what is left while the balance is empty", () => {
    expect(freeCompute(balance({}))).toMatchObject({
      left: 63,
      monthly: 100,
      used: false,
    });
  });

  it("is used up once billing locks the workspace", () => {
    const state = freeCompute(
      balance({ locked: true, free_compute: { ...free, left: "0.00" } })
    );
    expect(state?.used).toBe(true);
  });

  it("is used up behind a plan the deployment requires, whatever the balance holds", () => {
    const state = freeCompute(balance({ exhausted: false, locked: true }));
    expect(state?.used).toBe(true);
  });

  it("gives way to money in the balance and to a plan", () => {
    expect(freeCompute(balance({ exhausted: false }))).toBeNull();
    expect(freeCompute(balance({ free_compute: null }))).toBeNull();
  });
});

it("names the renewal day in UTC", () => {
  expect(renewalDay(new Date(free.renews_at), "en")).toBe("January 1");
});
