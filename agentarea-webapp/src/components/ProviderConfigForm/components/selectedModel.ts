import type { ModelSpec, ProviderSpec, SelectedModel } from "@/types/provider";

/** The model instance a picked catalog model becomes when the form is saved. */
export function toSelectedModel(
  provider: Pick<ProviderSpec, "name">,
  model: Pick<ModelSpec, "id" | "display_name" | "description">
): SelectedModel {
  return {
    modelSpecId: model.id,
    instanceName: `${provider.name} ${model.display_name}`,
    description: model.description || "",
    isPublic: false,
  };
}
