"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { startConnect } from "@/lib/api";
import { CONNECT_COOKIE } from "./cookie";
import { openedOn } from "./host";

export type StartState = { status: "idle" | "gone" | "failed" };

/**
 * The visitor pressed the button: their browser keeps a secret the finish asks
 * for, so a sign-in someone else started cannot be finished here.
 */
export async function startConnectAction(
  _previous: StartState,
  form: FormData
): Promise<StartState> {
  const token = form.get("token");
  if (typeof token !== "string") return { status: "gone" };
  const result = await startConnect(token, await openedOn());
  if (!result.data) {
    if (result.status === 404) return { status: "gone" };
    console.error("[connect] start refused:", result.error);
    return { status: "failed" };
  }
  (await cookies()).set(CONNECT_COOKIE, result.data.browser_secret, {
    path: "/connect",
    httpOnly: true,
    // The provider sends the browser back with a top-level navigation.
    sameSite: "lax",
    secure: process.env.NODE_ENV === "production",
    maxAge: 10 * 60,
  });
  redirect(result.data.authorize_url);
}
