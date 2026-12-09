import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AllTasksList } from "../components/AllWorkspacesLists";
import { AllWorkspacesPage } from "../components/AllWorkspacesPage";

export const metadata: Metadata = {
  title: "Tasks",
};

export default async function AllTasksPage() {
  const t = await getTranslations("AllWorkspacesPage");
  return (
    <AllWorkspacesPage title={t("tasks")}>
      <AllTasksList />
    </AllWorkspacesPage>
  );
}
