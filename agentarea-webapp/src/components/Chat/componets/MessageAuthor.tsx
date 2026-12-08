"use client";

import { useEffect, useState } from "react";
import { PersonAvatar } from "@/components/PersonAvatar";
import { principalNamesAction } from "@/lib/server-actions";

// One lookup per person per page: every message of a conversation shares it.
const pending = new Map<string, Promise<string | null>>();

function nameOf(id: string): Promise<string | null> {
  let lookup = pending.get(id);
  if (!lookup) {
    lookup = principalNamesAction([id])
      .then((names) => names[id] ?? null)
      .catch((error: unknown) => {
        console.error("Failed to resolve a message author", error);
        pending.delete(id);
        return null;
      });
    pending.set(id, lookup);
  }
  return lookup;
}

/** The name of the person `id` names, once resolved. */
export function usePrincipalName(id: string | null | undefined) {
  const [name, setName] = useState<string | null>(null);
  useEffect(() => {
    if (!id) return;
    let live = true;
    nameOf(id).then((resolved) => live && setName(resolved));
    return () => {
      live = false;
    };
  }, [id]);
  return name;
}

/** A person's avatar as their messages carry it. */
export function AuthorAvatar({
  id,
  name,
}: {
  id: string;
  name: string | null;
}) {
  return <PersonAvatar id={id} name={name} size={24} />;
}
