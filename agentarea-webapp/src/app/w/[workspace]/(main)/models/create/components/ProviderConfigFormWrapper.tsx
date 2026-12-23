import { getTranslations } from "next-intl/server";
import type { ModelInstanceResponse } from "@/api/client/types.gen";
import PlanUsage from "@/components/PlanUsage";
import ProviderConfigForm from "@/components/ProviderConfigForm";
import {
  getProviderConfig,
  listModelInstances,
  listProviderSpecs,
} from "@/lib/api";

interface ProviderConfigFormWrapperProps {
  preselectedProviderId?: string;
  isEdit: boolean;
}

export default async function ProviderConfigFormWrapper({
  preselectedProviderId,
  isEdit,
}: ProviderConfigFormWrapperProps) {
  const t = await getTranslations("Models");

  // Load initial data if in edit mode
  let initialData = undefined;
  let existingModelInstances: ModelInstanceResponse[] = [];
  let onChatGptPlan = false;

  if (isEdit && preselectedProviderId) {
    try {
      const [configResponse, instancesResponse, specsResponse] =
        await Promise.all([
          getProviderConfig(preselectedProviderId),
          listModelInstances({
            provider_config_id: preselectedProviderId,
            is_active: true,
          }),
          listProviderSpecs(),
        ]);

      initialData = configResponse;
      onChatGptPlan =
        configResponse.has_credential &&
        specsResponse.data?.find(
          (spec) => spec.id === configResponse.provider_spec_id
        )?.auth === "chatgpt";
      existingModelInstances =
        (instancesResponse.data as ModelInstanceResponse[]) || [];
    } catch (error) {
      console.error("Failed to load provider config for editing:", error);
      return (
        <div className="py-10 text-center">
          <p className="text-status-danger">{t("error.loadingDataEdit")}</p>
        </div>
      );
    }
  }

  return (
    <div className="mx-auto w-full">
      <ProviderConfigForm
        preselectedProviderId={preselectedProviderId}
        isEdit={isEdit}
        isClear={true}
        initialData={initialData}
        existingModelInstances={existingModelInstances}
        planUsage={
          onChatGptPlan && preselectedProviderId ? (
            <PlanUsage configId={preselectedProviderId} />
          ) : undefined
        }
      />
    </div>
  );
}
