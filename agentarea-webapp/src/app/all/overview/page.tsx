import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AllWorkspacesPage } from "../components/AllWorkspacesPage";
import { AllWorkspacesOverview } from "./AllWorkspacesOverview";
import { ArchivedWorkspaces } from "./ArchivedWorkspaces";

export const metadata: Metadata = {
  title: "Overview",
};

export default async function AllOverviewPage() {
  const t = await getTranslations("AllWorkspacesPage");
  return (
    <AllWorkspacesPage title={t("overview")}>
      <AllWorkspacesOverview />
      <ArchivedWorkspaces />
    </AllWorkspacesPage>
  );
}
