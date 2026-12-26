"use client";

import { useState } from "react";
import { useFormatter, useTranslations } from "next-intl";
import { Boxes, Plus, Trash2 } from "lucide-react";
import BaseModal from "@/components/BaseModal";
import EmptyState from "@/components/EmptyState";
import RetryEmptyState from "@/components/EmptyState/RetryEmptyState";
import FormError from "@/components/FormError";
import { HarnessIcon, harnessOf } from "@/components/harnesses";
import MachinesScene from "@/components/illustrations/MachinesScene";
import Table, { type Column } from "@/components/Table/Table";
import { TableRowAction } from "@/components/Table/TableRowAction";
import { Button } from "@/components/ui/button";
import { StatusIndicator } from "@/components/ui/status-indicator";
import Link from "@/components/WorkspaceLink";
import { relativeTime } from "@/lib/dates";
import { getRunnerStatusPresentation } from "@/lib/status";
import InfrastructureBlock from "../InfrastructureBlock";
import { revokeMachineAction } from "./actions";
import AddMachineDialog from "./AddMachineDialog";
import type { Machine } from "./machine";

/** How many of a machine's clients and connections a row names. */
const SHOWN_USES = 3;

function MachineStatus({ machine }: { machine: Machine }) {
  const t = useTranslations("Infrastructure.machines");
  const format = useFormatter();
  const status = getRunnerStatusPresentation(machine.connected);
  const seen =
    machine.lastSeenAt && relativeTime(format, machine.lastSeenAt, new Date());

  return (
    <StatusIndicator kind={status.kind}>
      <span suppressHydrationWarning>
        {machine.connected
          ? t("online")
          : `${t("offline")}, ${seen ? t("seen", { when: seen }) : t("neverSeen")}`}
      </span>
    </StatusIndicator>
  );
}

function MachineRuns({ machine }: { machine: Machine }) {
  const t = useTranslations("Infrastructure.machines");

  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-caption text-muted-foreground">
      {machine.hostsMcp && (
        <span className="flex items-center gap-1.5">
          <Boxes aria-hidden className="h-3.5 w-3.5 shrink-0" />
          {t("mcpServers")}
        </span>
      )}
      {machine.harnesses.map((kind) => (
        <span key={kind} className="flex items-center gap-1.5">
          <HarnessIcon kind={kind} className="h-3.5 w-3.5 shrink-0" />
          {harnessOf(kind).label}
        </span>
      ))}
    </span>
  );
}

function MachineUses({ machine }: { machine: Machine }) {
  const t = useTranslations("Infrastructure.machines");
  const hidden = machine.uses.length - SHOWN_USES;

  if (machine.uses.length === 0) {
    return (
      <span className="text-caption text-muted-foreground">{t("nothing")}</span>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-caption">
      {machine.uses.slice(0, SHOWN_USES).map((use) => (
        <Link
          key={use.key}
          href={use.href}
          className="max-w-[180px] truncate hover:underline"
        >
          {use.name}
        </Link>
      ))}
      {hidden > 0 && (
        <span className="text-muted-foreground">
          {t("more", { count: hidden })}
        </span>
      )}
    </span>
  );
}

function RevokeMachine({
  machine,
  onError,
}: {
  machine: Machine;
  onError: (message: string | null) => void;
}) {
  const t = useTranslations("Infrastructure.machines.revoke");
  const format = useFormatter();
  const { name, stops } = machine;

  const revoke = async () => {
    onError(null);
    const result = await revokeMachineAction(machine.id);
    if (!result.ok) onError(result.message);
  };

  return (
    <BaseModal
      type="delete"
      title={t("title")}
      description={
        stops.length > 0
          ? t("descriptionInUse", {
              name,
              uses: format.list(stops),
            })
          : t("description", { name })
      }
      confirmLabel={t("action")}
      onConfirm={revoke}
    >
      <TableRowAction variant="destructiveOutline" icon={<Trash2 />}>
        {t("action")}
      </TableRowAction>
    </BaseModal>
  );
}

export type MachineList =
  | { ok: true; machines: Machine[] }
  | { ok: false; message: string };

/**
 * The workspace's own machines: whether each is online, what it can run and
 * what runs on it. It draws a failed load too: the dialog that shows a
 * machine's one-time command reloads the page while it waits, and must
 * outlive a reload that fails.
 */
export default function MachinesClient({ list }: { list: MachineList }) {
  const t = useTranslations("Infrastructure.machines");
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const columns: Column<Machine>[] = [
    {
      header: t("table.name"),
      accessor: "name",
      cellClassName: "max-w-[280px]",
      render: (_, machine) => (
        <span className="block truncate text-control font-medium">
          {machine?.name}
        </span>
      ),
    },
    {
      header: t("table.status"),
      accessor: "connected",
      headerClassName: "w-[220px]",
      cellClassName: "whitespace-nowrap",
      render: (_, machine) => machine && <MachineStatus machine={machine} />,
    },
    {
      header: t("table.runs"),
      accessor: "harnesses",
      render: (_, machine) => machine && <MachineRuns machine={machine} />,
    },
    {
      header: t("table.uses"),
      accessor: "uses",
      render: (_, machine) => machine && <MachineUses machine={machine} />,
    },
    {
      header: "",
      accessor: "actions",
      headerClassName: "w-0",
      cellClassName: "text-right",
      render: (_, machine) =>
        machine && <RevokeMachine machine={machine} onError={setError} />,
    },
  ];

  return (
    <InfrastructureBlock
      section="machines"
      controls={
        list.ok && (
          <Button
            className="shrink-0"
            size="xs"
            onClick={() => setAdding(true)}
          >
            <Plus />
            {t("add")}
          </Button>
        )
      }
    >
      <div className="space-y-3">
        {error && <FormError>{error}</FormError>}
        {!list.ok ? (
          <RetryEmptyState title={t("loadFailed")} description={list.message} />
        ) : list.machines.length === 0 ? (
          <EmptyState
            title={t("empty.title")}
            description={t("empty.description")}
            visual={<MachinesScene />}
            action={{ label: t("add"), onClick: () => setAdding(true) }}
          />
        ) : (
          <Table data={list.machines} columns={columns} />
        )}
      </div>

      {/* Mounted per opening, so each machine gets a token of its own. */}
      {adding && (
        <AddMachineDialog
          machines={list.ok ? list.machines : []}
          onClose={() => setAdding(false)}
        />
      )}
    </InfrastructureBlock>
  );
}
