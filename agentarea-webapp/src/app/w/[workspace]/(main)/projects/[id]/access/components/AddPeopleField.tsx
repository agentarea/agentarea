"use client";

import { useMemo, useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { Loader2, UserPlus } from "lucide-react";
import FormLabel from "@/components/FormLabel/FormLabel";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandGroup,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { Input } from "@/components/ui/input";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/components/ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { formatApiError } from "@/lib/api-errors";
import { addFolderPermissionAction } from "../actions";

export type PersonOption = {
  id: string;
  name: string | null;
  email: string | null;
};

type Role = "viewer" | "editor";
type Feedback = { kind: "error" | "invited"; text: string } | null;

const ROLES: Role[] = ["viewer", "editor"];
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const MAX_SUGGESTIONS = 6;

const personLabel = (person: PersonOption) =>
  person.name ?? person.email ?? person.id;

/** A member picked from the list, or an email typed in full. */
export default function AddPeopleField({
  projectId,
  people,
}: {
  projectId: string;
  people: PersonOption[];
}) {
  const t = useTranslations("ProjectAccess");
  const [query, setQuery] = useState("");
  const [chosenId, setChosenId] = useState<string | null>(null);
  const [role, setRole] = useState<Role>("viewer");
  const [open, setOpen] = useState(false);
  const [feedback, setFeedback] = useState<Feedback>(null);
  const [pending, startTransition] = useTransition();

  const needle = query.trim().toLowerCase();
  const suggestions = useMemo(() => {
    if (!needle || chosenId) return [];
    return people
      .filter((person) =>
        [person.name, person.email, person.id]
          .filter(Boolean)
          .join(" ")
          .toLowerCase()
          .includes(needle)
      )
      .slice(0, MAX_SUGGESTIONS);
  }, [people, needle, chosenId]);

  const byEmail = people.find(
    (person) => person.email?.toLowerCase() === needle
  );
  const subject = chosenId
    ? { id: chosenId }
    : byEmail
      ? { id: byEmail.id }
      : EMAIL_PATTERN.test(query.trim())
        ? { email: query.trim() }
        : null;

  const choose = (person: PersonOption) => {
    setChosenId(person.id);
    setQuery(personLabel(person));
    setOpen(false);
  };

  const add = () => {
    if (!subject) return;
    setFeedback(null);
    startTransition(async () => {
      try {
        const res = await addFolderPermissionAction(projectId, subject, role);
        if (res.error) {
          setFeedback({ kind: "error", text: res.error });
          return;
        }
        setFeedback(
          res.invited ? { kind: "invited", text: t("invitedNotice") } : null
        );
        setQuery("");
        setChosenId(null);
      } catch (err) {
        console.error("Failed to add folder access", err);
        setFeedback({
          kind: "error",
          text: `${t("addFailed")}: ${formatApiError(err)}`,
        });
      }
    });
  };

  return (
    <div className="space-y-2">
      <FormLabel htmlFor="folder-access-add" icon={UserPlus}>
        {t("addPeople")}
      </FormLabel>
      <div className="flex flex-wrap items-center gap-2">
        <Popover open={open && suggestions.length > 0} onOpenChange={setOpen}>
          <PopoverAnchor asChild>
            <div className="min-w-[220px] max-w-md flex-1">
              <Input
                id="folder-access-add"
                className="h-8 text-compact"
                autoComplete="off"
                placeholder={t("addPlaceholder")}
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setChosenId(null);
                  setOpen(true);
                }}
                onFocus={() => setOpen(true)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && subject && !pending) {
                    e.preventDefault();
                    add();
                  }
                }}
              />
            </div>
          </PopoverAnchor>
          <PopoverContent
            align="start"
            className="w-[--radix-popover-trigger-width] p-0"
            onOpenAutoFocus={(e) => e.preventDefault()}
          >
            <Command shouldFilter={false}>
              <CommandList>
                <CommandGroup>
                  {suggestions.map((person) => (
                    <CommandItem
                      key={person.id}
                      value={person.id}
                      onSelect={() => choose(person)}
                    >
                      <span className="flex min-w-0 flex-col">
                        <span className="truncate text-compact">
                          {personLabel(person)}
                        </span>
                        {person.email &&
                          person.email !== personLabel(person) && (
                            <span className="truncate text-caption text-muted-foreground">
                              {person.email}
                            </span>
                          )}
                      </span>
                    </CommandItem>
                  ))}
                </CommandGroup>
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
        <Select value={role} onValueChange={(next) => setRole(next as Role)}>
          <SelectTrigger
            className="h-8 w-[140px] shrink-0 text-compact"
            aria-label={t("roleLabel")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {ROLES.map((value) => (
              <SelectItem key={value} value={value} className="text-compact">
                {t(`role.${value}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button
          size="sm"
          className="h-8"
          onClick={add}
          disabled={!subject || pending}
        >
          {pending && <Loader2 className="animate-spin" />}
          {t("add")}
        </Button>
      </div>
      <p className="note">{t("addHint")}</p>
      {feedback?.kind === "error" && (
        <p className="form-error" role="alert">
          {feedback.text}
        </p>
      )}
      {feedback?.kind === "invited" && (
        <p className="text-caption text-muted-foreground" role="status">
          {feedback.text}
        </p>
      )}
    </div>
  );
}
