import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AllInboxList } from "../components/AllWorkspacesLists";
import { AllWorkspacesPage } from "../components/AllWorkspacesPage";

export const metadata: Metadata = {
  title: "Inbox",
};

export default async function AllInboxPage() {
  const t = await getTranslations("AllWorkspacesPage");
  return (
    <AllWorkspacesPage title={t("inbox")}>
      <AllInboxList />
    </AllWorkspacesPage>
  );
}
