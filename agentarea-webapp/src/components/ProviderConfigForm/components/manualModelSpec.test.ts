import { describe, expect, it } from "vitest";
import {
  manualModelSpecSchema,
  perMillionToPerToken,
  toModelSpecCreate,
  type ManualModelSpec,
} from "./manualModelSpec";

const BLANK: ManualModelSpec = {
  kind: "chat",
  model_name: "",
  context_window: "",
  input_per_million: "",
  output_per_million: "",
  price_per_image: "",
  price_per_second: "",
};

describe("perMillionToPerToken", () => {
  it("shifts a price per million tokens to a price per token in plain decimals", () => {
    expect(perMillionToPerToken("2.5")).toBe("0.0000025");
    expect(perMillionToPerToken("0.15")).toBe("0.00000015");
    expect(perMillionToPerToken("12")).toBe("0.000012");
    expect(perMillionToPerToken("1500000")).toBe("1.5");
  });

  it("keeps zero as an explicit free price", () => {
    expect(perMillionToPerToken("0")).toBe("0");
  });

  it("reads a blank field as no price", () => {
    expect(perMillionToPerToken("")).toBeNull();
    expect(perMillionToPerToken("  ")).toBeNull();
  });
});

describe("toModelSpecCreate", () => {
  it("maps the form to the contract with the price left unknown when not entered", () => {
    expect(
      toModelSpecCreate("spec-1", {
        ...BLANK,
        model_name: " llama3.1:8b ",
        context_window: "131072",
      })
    ).toEqual({
      provider_spec_id: "spec-1",
      model_name: "llama3.1:8b",
      display_name: "llama3.1:8b",
      kind: "chat",
      context_window: 131072,
      input_cost_per_token: null,
      output_cost_per_token: null,
    });
  });

  it("prices an image model per image and a video model per second, without a context window", () => {
    expect(
      toModelSpecCreate("spec-1", {
        ...BLANK,
        kind: "image",
        model_name: "seedream",
        price_per_image: " 0.04 ",
      })
    ).toEqual({
      provider_spec_id: "spec-1",
      model_name: "seedream",
      display_name: "seedream",
      kind: "image",
      output_cost_per_image: "0.04",
    });
    expect(
      toModelSpecCreate("spec-1", {
        ...BLANK,
        kind: "video",
        model_name: "veo",
        price_per_second: "",
      })
    ).toEqual({
      provider_spec_id: "spec-1",
      model_name: "veo",
      display_name: "veo",
      kind: "video",
      output_cost_per_video_per_second: null,
    });
  });
});

describe("manualModelSpecSchema", () => {
  const valid = (form: ManualModelSpec) =>
    manualModelSpecSchema.safeParse(form).success;

  it("needs a context window for a chat model only", () => {
    expect(valid({ ...BLANK, model_name: "m" })).toBe(false);
    expect(valid({ ...BLANK, model_name: "m", context_window: "8192" })).toBe(
      true
    );
    expect(valid({ ...BLANK, kind: "image", model_name: "m" })).toBe(true);
  });

  it("checks only the price the chosen kind uses", () => {
    expect(
      valid({
        ...BLANK,
        kind: "image",
        model_name: "m",
        price_per_image: "abc",
      })
    ).toBe(false);
    expect(
      valid({
        ...BLANK,
        kind: "video",
        model_name: "m",
        price_per_image: "abc",
        price_per_second: "0.1",
      })
    ).toBe(true);
  });
});
