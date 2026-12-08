import { z } from "zod";
import type { ModelSpecCreate } from "@/api/client/types.gen";

const DECIMAL = /^\d+(\.\d+)?$/;
const WHOLE = /^[1-9]\d*$/;

export const MANUAL_MODEL_KINDS = ["chat", "image", "video"] as const;
export type ManualModelKind = (typeof MANUAL_MODEL_KINDS)[number];

const price = (value: string) =>
  value.trim() === "" || DECIMAL.test(value.trim());

// Only the fields the chosen kind shows are checked: a value typed under
// another kind stays in the form but is not sent.
export const manualModelSpecSchema = z
  .object({
    kind: z.enum(MANUAL_MODEL_KINDS),
    model_name: z.string().trim().min(1),
    context_window: z.string(),
    input_per_million: z.string(),
    output_per_million: z.string(),
    price_per_image: z.string(),
    price_per_second: z.string(),
  })
  .superRefine((form, ctx) => {
    const fail = (path: keyof typeof form) =>
      ctx.addIssue({ code: "custom", path: [path] });
    if (form.kind === "chat") {
      if (!WHOLE.test(form.context_window.trim())) fail("context_window");
      if (!price(form.input_per_million)) fail("input_per_million");
      if (!price(form.output_per_million)) fail("output_per_million");
    }
    if (form.kind === "image" && !price(form.price_per_image))
      fail("price_per_image");
    if (form.kind === "video" && !price(form.price_per_second))
      fail("price_per_second");
  });

export type ManualModelSpec = z.input<typeof manualModelSpecSchema>;

// Moves the decimal point six places left on the string itself: a float would
// print 0.15e-6 as "1.5e-7", which the contract's decimal pattern rejects.
export function perMillionToPerToken(perMillion: string): string | null {
  const value = perMillion.trim();
  if (value === "") return null;
  const [whole, fraction = ""] = value.split(".");
  const digits = `${whole.padStart(7, "0")}${fraction}`;
  const point = digits.length - fraction.length - 6;
  const result = `${digits.slice(0, point)}.${digits.slice(point)}`
    .replace(/^0+(?=\d)/, "")
    .replace(/\.?0+$/, "");
  return result === "" ? "0" : result;
}

function priceOrNull(value: string): string | null {
  const trimmed = value.trim();
  return trimmed === "" ? null : trimmed;
}

export function toModelSpecCreate(
  providerSpecId: string,
  form: ManualModelSpec
): ModelSpecCreate {
  const modelName = form.model_name.trim();
  const base = {
    provider_spec_id: providerSpecId,
    model_name: modelName,
    display_name: modelName,
    kind: form.kind,
  };
  if (form.kind === "image") {
    return {
      ...base,
      output_cost_per_image: priceOrNull(form.price_per_image),
    };
  }
  if (form.kind === "video") {
    return {
      ...base,
      output_cost_per_video_per_second: priceOrNull(form.price_per_second),
    };
  }
  return {
    ...base,
    context_window: Number(form.context_window),
    input_cost_per_token: perMillionToPerToken(form.input_per_million),
    output_cost_per_token: perMillionToPerToken(form.output_per_million),
  };
}
