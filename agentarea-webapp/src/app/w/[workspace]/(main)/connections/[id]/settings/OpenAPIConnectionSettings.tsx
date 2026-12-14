"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { KeyRound, SlidersHorizontal } from "lucide-react";
import type { ConnectionUpdate } from "@/api/client/types.gen";
import FormError from "@/components/FormError";
import NoticeBanner from "@/components/NoticeBanner";
import {
  EmptyRow,
  FactRow,
  SectionCard,
  SectionCardHead,
} from "@/components/Overview/OverviewCard";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { apiErrorMessage, formatApiError } from "@/lib/api-errors";
import { ConnectionCostSection } from "../../components/ConnectionCostSection";
import { ConnectionNameSection } from "../../components/ConnectionNameSection";
import {
  cleanHeaderRows,
  CustomHeadersEditor,
  toHeaderRows,
} from "../../components/CustomHeadersEditor";
import { CustomHeadersList } from "../../components/CustomHeadersList";
import {
  cleanQueryParamRows,
  CustomQueryParamsEditor,
  toQueryParamRows,
} from "../../components/CustomQueryParamsEditor";
import type { HeaderRow } from "../../components/HeaderRows";
import type { SecretRow } from "../../components/SecretRows";
import { SectionEditAction } from "../../components/SectionEditAction";
import { OAuthConnectPanel } from "../../OAuthConnectPanel";
import type { OpenAPIConnection } from "../../types";
import { signInFinishedAction, updateConnectionAction } from "../actions";

type Section = "headers" | "queryParams";

export default function OpenAPIConnectionSettings({
  connection,
}: {
  connection: OpenAPIConnection;
}) {
  const t = useTranslations("MCPServersPage.openapiDetail");
  const tDetail = useTranslations("MCPServersPage.instanceDetail");
  const tConn = useTranslations("OpenAPIConnection");
  const tReadOnly = useTranslations("MCPServersPage.readOnly");
  const router = useWorkspaceRouter();
  const searchParams = useSearchParams();
  // One draft per section, null while it is not being edited: the two edit
  // independently, so opening one never discards what is typed in the other.
  const [headersDraft, setHeadersDraft] = useState<HeaderRow[] | null>(null);
  const [queryDraft, setQueryDraft] = useState<SecretRow[] | null>(null);
  const [saving, setSaving] = useState<Section | null>(null);
  const [error, setError] = useState<string | null>(null);
  // The callback's query is dropped from the URL right away, so the failure is
  // captured once and stays on the page.
  const [oauthError] = useState<string | null>(() =>
    searchParams.get("oauth") === "error"
      ? searchParams.get("reason") || "unknown"
      : null
  );

  // A sign-in that just finished: "created" when it made this connection
  // from the catalog, so the page cannot be mistaken for an older one.
  // An API-key connect lands with created=key: no sign-in happened.
  const [justConnected] = useState<
    "created" | "createdKey" | "signedIn" | null
  >(() =>
    searchParams.get("created") === "1"
      ? "created"
      : searchParams.get("created") === "key"
        ? "createdKey"
        : searchParams.get("oauth") === "success"
          ? "signedIn"
          : null
  );

  useEffect(() => {
    if (justConnected) void signInFinishedAction(connection.id);
  }, [justConnected, connection.id]);

  useEffect(() => {
    if (searchParams.get("oauth") || searchParams.get("created")) {
      router.replace(`/connections/${connection.id}/settings`, {
        scroll: false,
      });
    }
  }, [searchParams, connection.id, router]);

  const save = async (
    section: Section,
    body: NonNullable<ConnectionUpdate["openapi"]>,
    close: () => void
  ) => {
    const failedKey =
      section === "headers" ? "saveHeadersFailed" : "saveQueryParamsFailed";
    setSaving(section);
    setError(null);
    try {
      const result = await updateConnectionAction(connection.id, {
        openapi: body,
      });
      if (result.error) {
        setError(apiErrorMessage(result, t(`errors.${failedKey}`)));
        return;
      }
      close();
      router.refresh();
    } catch (err) {
      console.error("Failed to save OpenAPI connection", err);
      setError(`${t(`errors.${failedKey}`)}: ${formatApiError(err)}`);
    } finally {
      setSaving(null);
    }
  };

  const headers = connection.custom_headers ?? [];
  const queryParams = connection.custom_query_params ?? [];
  // A catalog API signed in to with OAuth, or still waiting for its first sign-in;
  // an API-key one has neither.
  const signsInWithOAuth =
    Boolean(connection.registry_item_id) &&
    (Boolean(connection.auth_config_id) || connection.status === "pending");
  // The API says whether the caller may change it; without it the page only shows.
  const canEdit = connection.can_edit ?? false;
  const offersSignIn = canEdit && signsInWithOAuth && !justConnected;

  return (
    <div className="h-full overflow-y-auto bg-muted/20 px-4 py-5 font-inter">
      <div className="mx-auto flex w-full max-w-[1120px] flex-col gap-4">
        {oauthError && (
          <FormError>{t("oauthError", { reason: oauthError })}</FormError>
        )}
        {error && <FormError>{error}</FormError>}
        {justConnected && !oauthError && (
          <NoticeBanner
            title={t(
              justConnected === "signedIn" ? "signedInTitle" : "createdTitle",
              { name: connection.name }
            )}
          >
            {t(`${justConnected}Detail`)}
          </NoticeBanner>
        )}
        {!canEdit && (
          <NoticeBanner title={tReadOnly("title")}>
            {connection.managed_by === "platform"
              ? tReadOnly("platformDescription")
              : tReadOnly("description")}
          </NoticeBanner>
        )}

        {canEdit && (
          <ConnectionNameSection
            connectionId={connection.id}
            name={connection.name}
          />
        )}

        {/* Just signed in: the banner says it is connected, and no sign-in
            is offered until the page is opened again. */}
        {(offersSignIn || connection.account) && (
          <SectionCard>
            <SectionCardHead
              icon={<KeyRound />}
              title={tDetail("authorization.title")}
            />
            {connection.account && (
              <FactRow
                title={tDetail("authorization.signedInAs", {
                  account: connection.account,
                })}
              />
            )}
            {offersSignIn && (
              <div className="space-y-2 px-[15px] py-3">
                <OAuthConnectPanel
                  target={{
                    kind: "api_connection",
                    connectionId: connection.id,
                  }}
                  isUrlType
                  bare
                />
              </div>
            )}
          </SectionCard>
        )}

        <SectionCard>
          <SectionCardHead
            icon={<KeyRound />}
            title={t("headersTitle")}
            count={headers.length}
            action={
              canEdit && (
                <SectionEditAction
                  open={headersDraft !== null}
                  hasRows={headers.length > 0}
                  busy={saving === "headers"}
                  onOpen={() => {
                    setError(null);
                    setHeadersDraft(toHeaderRows(headers));
                  }}
                  onCancel={() => setHeadersDraft(null)}
                  onSave={() =>
                    save(
                      "headers",
                      { custom_headers: cleanHeaderRows(headersDraft ?? []) },
                      () => setHeadersDraft(null)
                    )
                  }
                  saveLabel={tConn("saveHeaders")}
                />
              )
            }
          />
          {headersDraft !== null ? (
            <div className="px-[15px] py-3">
              <CustomHeadersEditor
                rows={headersDraft}
                onChange={setHeadersDraft}
                stored={headers}
              />
            </div>
          ) : headers.length > 0 ? (
            <CustomHeadersList headers={headers} />
          ) : (
            <EmptyRow text={t("noCustomHeaders")} />
          )}
        </SectionCard>

        <SectionCard>
          <SectionCardHead
            icon={<SlidersHorizontal />}
            title={t("queryParamsTitle")}
            count={queryParams.length}
            action={
              canEdit && (
                <SectionEditAction
                  open={queryDraft !== null}
                  hasRows={queryParams.length > 0}
                  busy={saving === "queryParams"}
                  onOpen={() => {
                    setError(null);
                    setQueryDraft(toQueryParamRows(queryParams));
                  }}
                  onCancel={() => setQueryDraft(null)}
                  onSave={() =>
                    save(
                      "queryParams",
                      {
                        custom_query_params: cleanQueryParamRows(
                          queryDraft ?? []
                        ),
                      },
                      () => setQueryDraft(null)
                    )
                  }
                  saveLabel={tConn("saveQueryParams")}
                />
              )
            }
          />
          {queryDraft !== null ? (
            <div className="px-[15px] py-3">
              <CustomQueryParamsEditor
                rows={queryDraft}
                onChange={setQueryDraft}
                stored={queryParams}
              />
            </div>
          ) : queryParams.length > 0 ? (
            <CustomHeadersList headers={queryParams} />
          ) : (
            <EmptyRow text={t("noCustomQueryParams")} />
          )}
        </SectionCard>

        <ConnectionCostSection
          cost={connection.cost}
          managedBy={connection.managed_by}
          readOnly={!canEdit}
          onSave={(cost) => updateConnectionAction(connection.id, { cost })}
          onSaved={() => router.refresh()}
        />
      </div>
    </div>
  );
}
