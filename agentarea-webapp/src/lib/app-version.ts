export const APP_VERSION = process.env.NEXT_PUBLIC_APP_VERSION ?? "unknown";

/** The tag of the agentarea-platform image built with this web app; empty in a build that was not told it. */
export const PLATFORM_IMAGE_TAG =
  process.env.NEXT_PUBLIC_PLATFORM_IMAGE_TAG ?? "";
