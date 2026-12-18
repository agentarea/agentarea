"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { CustomOAuthAppFields } from "@/components/CustomOAuthAppFields";
import { Button } from "@/components/ui/button";
import { CopyableText } from "@/components/ui/copyable-text";
import { StatusIndicator } from "@/components/ui/status-indicator";
import type { CustomOAuthAppCredentials } from "@/lib/oauth-app";
import { isSafeRedirectUrl } from "@/lib/safe-redirect";
import {
  listWorkspaceSecretsAction,
  oauthAuthorizeAction,
  oauthPreflightAction,
} from "@/lib/server-actions";
import { AppInstallAction } from "./components/AppInstallAction";
import { InstallationAccess } from "./components/InstallationAccess";
import {
  authorizeTargetOf,
  buildAuthorizeRequest,
  canAuthorize,
  canUseOwnApp,
  clientIdTail,
  deriveOAuthConnectState,
  preflightAfterAuthorizeError,
  preflightTargetOf,
  scopeChoice,
  type OAuthConnectState,
  type OAuthPreflight,
} from "./oauth-connect-state";
import { OAuthScopePicker } from "./OAuthScopePicker";

/**
 * The single place a connection — a remote MCP server or a catalog API — is
 * signed in to.
 *
 * It asks the API what is possible before rendering anything: a provider with
 * neither the operator's OAuth app nor dynamic client registration gets a
 * client ID/secret form, a provider with no OAuth at all gets an explanation,
 * and only a provider that can actually complete the flow gets a bare Connect
 * button — with a way to use the person's own app over the operator's.
 */
/**
 * What is being authorized: an existing connection, a catalog spec whose
 * connection is created only once the user commits to Connect, or a catalog
 * HTTP API template the API materializes on Connect.
 */
export type OAuthConnectTarget =
  | { kind: "instance"; instanceId: string }
  | { kind: "spec"; serverId: string; ensureInstance: () => Promise<string> }
  | { kind: "catalog"; itemId: string }
  | { kind: "api_connection"; connectionId: string };

function targetId(target: OAuthConnectTarget): string {
  switch (target.kind) {
    case "instance":
      return target.instanceId;
    case "spec":
      return target.serverId;
    case "catalog":
      return target.itemId;
    case "api_connection":
      return target.connectionId;
  }
}

export function OAuthConnectPanel({
  target,
  isUrlType,
  onStateChange,
  onConnectStart,
  compact,
  bare,
  returnPath,
  title,
  actionLabel,
  onAuthorizeError,
  preflight: givenPreflight,
  installNext,
}: {
  target: OAuthConnectTarget;
  isUrlType: boolean;
  /** Lets the page describe the connection ("reachable, not authorized"). */
  onStateChange?: (state: OAuthConnectState) => void;
  /** A new attempt supersedes the page's report of the previous one. */
  onConnectStart?: () => void;
  compact?: boolean;
  /** Inside a surface that already frames it: no box of its own, full-width action. */
  bare?: boolean;
  /** Page on this origin the provider sends the user back to; default: origin. */
  returnPath?: string;
  /** Heading of the sign-in step before it is authorized; default: generic. */
  title?: string;
  /** The action before it is authorized; default: "Connect with OAuth". */
  actionLabel?: string;
  /** Authorization could not start; `code` is the API's problem code. */
  onAuthorizeError?: (code: string | null) => void;
  /** The page already asked the API; the panel then does not ask again. */
  preflight?: OAuthPreflight;
  /** Just signed in through an app with an install page: picking what it reaches comes next. */
  installNext?: boolean;
}) {
  const t = useTranslations("MCPServersPage.instanceDetail.oauth");
  const [fetchedPreflight, setPreflight] = useState<OAuthPreflight | null>(
    null
  );
  const preflight = fetchedPreflight ?? givenPreflight ?? null;
  const hasGivenPreflight = givenPreflight !== undefined;
  const [preflightError, setPreflightError] = useState<string | null>(null);
  const [credentials, setCredentials] =
    useState<CustomOAuthAppCredentials | null>(null);
  const [useOwnApp, setUseOwnApp] = useState(false);
  const [pickedScopes, setPickedScopes] = useState<{
    key: string;
    scopes: string[];
  } | null>(null);
  const [isConnecting, setIsConnecting] = useState(false);
  const [connectError, setConnectError] = useState<string | null>(null);
  const targetKind = target.kind;
  const targetKey = targetId(target);

  useEffect(() => {
    if (!isUrlType || hasGivenPreflight) return;
    let active = true;
    oauthPreflightAction(preflightTargetOf(targetKind, targetKey)).then(
      ({ data, error }) => {
        if (!active) return;
        if (error || !data) {
          setPreflightError(error || t("preflightFailed"));
          return;
        }
        setPreflight(data);
      }
    );
    return () => {
      active = false;
    };
  }, [targetKind, targetKey, isUrlType, hasGivenPreflight, t]);

  const state = deriveOAuthConnectState({
    isUrlType,
    preflight,
    error: preflightError,
    useOwnApp,
  });
  const choice = scopeChoice(preflight);
  const choiceKey = choice ? `${targetKey}\n${choice.offered.join(" ")}` : "";
  const scopes = choice
    ? pickedScopes?.key === choiceKey
      ? pickedScopes.scopes
      : choice.initial
    : null;

  const onStateChangeRef = useRef(onStateChange);
  onStateChangeRef.current = onStateChange;
  useEffect(() => {
    onStateChangeRef.current?.(
      deriveOAuthConnectState({
        isUrlType,
        preflight,
        error: preflightError,
        useOwnApp,
      })
    );
  }, [isUrlType, preflight, preflightError, useOwnApp]);

  const handleConnect = useCallback(async () => {
    if (!canAuthorize({ state, credentials, scopes })) return;

    setIsConnecting(true);
    setConnectError(null);
    onConnectStart?.();
    const returnTo = `${window.location.origin}${returnPath ?? ""}`;
    try {
      const request = buildAuthorizeRequest({
        target:
          target.kind === "spec"
            ? { instance_id: await target.ensureInstance() }
            : authorizeTargetOf(target.kind, targetKey),
        state,
        credentials,
        scopes,
        returnTo,
      });
      if (!request) return;
      const { data, error, code } = await oauthAuthorizeAction(request);
      if (error || !data?.authorize_url) {
        const message = error || t("startFailed");
        setConnectError(message);
        setPreflight(preflightAfterAuthorizeError(preflight, code, message));
        onAuthorizeError?.(code);
        return;
      }
      const authorizeUrl = data.authorize_url;
      if (!isSafeRedirectUrl(authorizeUrl)) {
        setConnectError(t("startFailed"));
        return;
      }
      window.location.href = authorizeUrl;
    } catch (error) {
      setConnectError(
        error instanceof Error ? error.message : t("startFailed")
      );
    } finally {
      setIsConnecting(false);
    }
  }, [
    credentials,
    scopes,
    state,
    t,
    target,
    targetKey,
    onConnectStart,
    onAuthorizeError,
    returnPath,
    preflight,
  ]);

  if (state.kind === "hidden") return null;

  if (state.kind === "loading") {
    return (
      <Row bare={bare}>
        <StatusIndicator
          kind="running"
          size="sm"
          className="mt-0.5 shrink-0"
          iconClassName="h-4 w-4"
          aria-label={t("checkingTitle")}
          title={t("checkingTitle")}
        />
        <div className="min-w-0">
          <p className="text-body font-medium">{t("checkingTitle")}</p>
          <p className="text-caption text-muted-foreground">{t("checkingDetail")}</p>
        </div>
      </Row>
    );
  }

  if (state.kind === "unsupported") {
    return (
      <Row bare={bare}>
        <StatusIndicator
          kind="attention"
          size="sm"
          className="mt-0.5 shrink-0"
          aria-label={state.reason}
          title={state.reason}
        />
        <div className="min-w-0">
          <p className="text-body font-medium">{t("unsupportedTitle")}</p>
          <p className="text-caption text-muted-foreground">{state.reason}</p>
        </div>
      </Row>
    );
  }

  const connectLabel = state.connected
    ? t("reconnect")
    : (actionLabel ?? t("connect"));
  const canConnect = canAuthorize({ state, credentials, scopes });
  // Signed in already: signing in again is a quiet option, never the page's
  // main action, or a fresh connection looks unfinished.
  const quiet = state.kind === "ready" && state.connected;
  const buttonSize = bare ? (quiet ? "sm" : "lg") : compact ? "xs" : "sm";
  const scopePicker = choice && scopes && (
    <OAuthScopePicker
      offered={choice.offered}
      selected={scopes}
      onChange={(picked) => setPickedScopes({ key: choiceKey, scopes: picked })}
      disabled={isConnecting}
    />
  );

  if (state.kind === "ready") {
    const ownApp = state.credentialSource === "custom";
    const detail = ownApp
      ? state.clientId
        ? t("ownAppInUse", { client: clientIdTail(state.clientId) })
        : t("ownAppInUseFromSecret")
      : state.connected
        ? t("authorizedDetail")
        : t("readyDetail");
    const button = (
      <Button
        size={buttonSize}
        variant={state.connected ? "outline" : "default"}
        className={bare && !quiet ? "w-full" : undefined}
        onClick={handleConnect}
        isLoading={isConnecting}
        disabled={isConnecting || !canConnect}
      >
        {connectLabel}
      </Button>
    );
    const ownAppLink = canUseOwnApp(preflight) && (
      <Button
        variant="link"
        size="xs"
        className="h-auto px-0 text-muted-foreground"
        onClick={() => setUseOwnApp(true)}
        disabled={isConnecting}
      >
        {ownApp ? t("replaceOwnApp") : t("useOwnApp")}
      </Button>
    );
    return (
      <div className={bare ? "space-y-4" : "space-y-2"}>
        <Row bare={bare}>
          {state.connected ? (
            <StatusIndicator
              kind="active"
              size="sm"
              className="mt-0.5 shrink-0"
              iconClassName="h-4 w-4"
              aria-label={t("authorizedTitle")}
              title={t("authorizedTitle")}
            />
          ) : (
            <StatusIndicator
              kind="draft"
              size="sm"
              className="mt-0.5 shrink-0"
              iconClassName="h-4 w-4"
              aria-label={title ?? t("readyTitle")}
              title={title ?? t("readyTitle")}
            />
          )}
          <div className="min-w-0 flex-1">
            <p className="text-body font-medium">
              {state.connected
                ? t("authorizedTitle")
                : (title ?? t("readyTitle"))}
            </p>
            <p className="text-caption text-muted-foreground">{detail}</p>
          </div>
          {!bare && button}
        </Row>
        {scopePicker}
        {bare && (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            {button}
            {ownAppLink}
          </div>
        )}
        {state.installUrl && (
          <AppInstallAction url={state.installUrl} prominent={installNext} />
        )}
        {state.installation &&
          preflight &&
          (target.kind === "instance" || target.kind === "api_connection") && (
            <InstallationAccess
              target={
                target.kind === "instance"
                  ? { instance_id: targetKey }
                  : { openapi_connection_id: targetKey }
              }
              binding={state.installation.binding}
              onBound={(binding) =>
                setPreflight({ ...preflight, installation_binding: binding })
              }
            />
          )}
        {!bare && ownAppLink && <div>{ownAppLink}</div>}
        {connectError && <ErrorLine message={connectError} />}
      </div>
    );
  }

  return (
    <div
      className={
        bare
          ? "space-y-3"
          : "space-y-3 rounded-lg border border-border/60 bg-muted/30 px-3 py-3"
      }
    >
      <div className="flex items-start gap-2">
        <StatusIndicator
          kind="attention"
          size="sm"
          className="mt-0.5 shrink-0"
          aria-label={state.reason}
          title={state.reason}
        />
        <div className="min-w-0">
          <p className="text-body font-medium">
            {state.replacesOwnApp
              ? t("replaceOwnAppTitle")
              : state.optional
                ? t("ownAppTitle")
                : state.connected
                  ? t("needsAppTitleConnected")
                  : t("needsAppTitle")}
          </p>
          <p className="text-caption text-muted-foreground">
            {state.replacesOwnApp
              ? t("replaceOwnAppDetail")
              : state.optional
                ? t("ownAppDetail")
                : state.reason}
          </p>
        </div>
      </div>
      {state.redirectUri && (
        <div className="space-y-1">
          <p className="text-caption font-medium">{t("redirectUriLabel")}</p>
          <CopyableText text={state.redirectUri} />
        </div>
      )}
      <CustomOAuthAppFields
        loadSecrets={listWorkspaceSecretsAction}
        onChange={setCredentials}
        disabled={isConnecting}
      />
      {scopePicker}
      <div className={bare ? "flex flex-col gap-2" : "flex items-center gap-2"}>
        <Button
          size={buttonSize}
          className={bare ? "w-full" : undefined}
          onClick={handleConnect}
          isLoading={isConnecting}
          disabled={isConnecting || !canConnect}
        >
          {connectLabel}
        </Button>
        {!canAuthorize({ state, credentials }) && (
          <span className="text-caption text-muted-foreground">
            {t("needsAppHint")}
          </span>
        )}
        {state.optional && (
          <Button
            variant="link"
            size="xs"
            className="h-auto px-0 text-muted-foreground"
            onClick={() => setUseOwnApp(false)}
            disabled={isConnecting}
          >
            {state.replacesOwnApp ? t("keepOwnApp") : t("usePlatformApp")}
          </Button>
        )}
      </div>
      {connectError && <ErrorLine message={connectError} />}
    </div>
  );
}

function Row({
  bare,
  children,
}: {
  bare?: boolean;
  children: React.ReactNode;
}) {
  return (
    <div
      className={
        bare
          ? "flex items-start gap-2"
          : "flex items-start gap-2 rounded-lg border border-border/60 bg-muted/30 px-3 py-2.5"
      }
    >
      {children}
    </div>
  );
}

function ErrorLine({ message }: { message: string }) {
  return (
    <p role="alert" className="text-caption text-status-danger">
      {message}
    </p>
  );
}
