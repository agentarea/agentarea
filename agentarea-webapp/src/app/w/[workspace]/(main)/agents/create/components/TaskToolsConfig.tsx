"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { ListTodo, MessageSquare } from "lucide-react";
import type {
  TaskDefinitionResponse,
  TaskToolConfig,
} from "@/api/client/types.gen";
import AccordionControl from "@/components/AccordionControl";
import { AgentAvatar } from "@/components/AgentAvatar";
import ConfigSheet from "@/components/ConfigSheet";
import FormLabel from "@/components/FormLabel/FormLabel";
import SavedTasksScene from "@/components/illustrations/SavedTasksScene";
import { PickerPanel } from "@/components/ResourcePicker/PickerPanel";
import { ResourcePickerList } from "@/components/ResourcePicker/ResourcePicker";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useWorkspaceRouter } from "@/hooks/useWorkspaceNavigation";
import { SelectedItemRow, SelectedItems } from "./SelectedItemRow";

type TaskToolsConfigProps = {
  /** The workspace's saved tasks; null when the list failed to load. */
  definitions: TaskDefinitionResponse[] | null;
  agents: { id: string; name: string }[];
  tasks: TaskToolConfig[];
  onTasksChange: (tasks: TaskToolConfig[]) => void;
};

/** The saved tasks this agent runs itself, each a tool with a policy of its own. */
export default function TaskToolsConfig({
  definitions,
  agents,
  tasks,
  onTasksChange,
}: TaskToolsConfigProps) {
  const t = useTranslations("AgentsPage.taskToolsConfig");
  const router = useWorkspaceRouter();
  const [accordionValue, setAccordionValue] = useState("tasks");
  const [query, setQuery] = useState("");
  const [openIds, setOpenIds] = useState<string[]>([]);

  const idOf = (task: TaskToolConfig) => task.settings.task_definition_id;
  const definitionOf = (task: TaskToolConfig) =>
    definitions?.find((definition) => definition.id === idOf(task));
  // A saved task is drawn by the agent that runs it.
  const avatar = (
    definition: TaskDefinitionResponse | undefined,
    name: string,
    size: "sm" | "md"
  ) => (
    <AgentAvatar
      agent={
        agents.find((agent) => agent.id === definition?.agent_id) ?? {
          id: definition?.agent_id ?? name,
          name,
        }
      }
      size={size}
    />
  );
  const patch = (id: string, settings: Partial<TaskToolConfig["settings"]>) =>
    onTasksChange(
      tasks.map((task) =>
        idOf(task) === id
          ? { ...task, settings: { ...task.settings, ...settings } }
          : task
      )
    );
  const remove = (id: string) =>
    onTasksChange(tasks.filter((task) => idOf(task) !== id));

  return (
    <AccordionControl
      id="tasks"
      count={tasks.length}
      accordionValue={accordionValue}
      setAccordionValue={setAccordionValue}
      title={
        <FormLabel icon={ListTodo} className="cursor-pointer">
          {t("title")}
        </FormLabel>
      }
      noteInline
      note={t("note")}
      mainControl={
        <ConfigSheet
          title={t("title")}
          description={t("sheetDescription")}
          triggerText={t("add")}
          className="ml-auto"
          triggerVariant="primaryOutline"
          panel
        >
          <PickerPanel
            title={t("title")}
            description={t("sheetDescription")}
            onSearch={setQuery}
          >
            <ResourcePickerList
              query={query}
              heading={t("available")}
              items={definitions ?? []}
              selectedIds={tasks.map(idOf)}
              onAdd={(definition) =>
                onTasksChange([
                  ...tasks,
                  {
                    type: "task",
                    name: definition.name,
                    settings: { task_definition_id: definition.id },
                  },
                ])
              }
              onRemove={(definition) => remove(definition.id)}
              extractTitle={(definition) => definition.name}
              extractSubtitle={(definition) => definition.description}
              renderAvatar={(definition) =>
                avatar(definition, definition.name, "md")
              }
              loading={false}
              failed={definitions === null}
              onRefresh={() => router.refresh()}
              emptyVisual={<SavedTasksScene />}
              emptyTitle={t("noTasks")}
            />
          </PickerPanel>
        </ConfigSheet>
      }
    >
      <SelectedItems count={tasks.length} empty={t("empty")}>
        {tasks.map((task) => {
          const id = idOf(task);
          const definition = definitionOf(task);
          const name = definition?.name ?? task.name;
          const held = task.settings.requires_user_confirmation ?? false;
          return (
            <SelectedItemRow
              key={id}
              open={openIds.includes(id)}
              onOpenChange={(open) =>
                setOpenIds((ids) =>
                  open ? [...ids, id] : ids.filter((other) => other !== id)
                )
              }
              avatar={avatar(definition, name, "sm")}
              title={name}
              badge={
                held && (
                  <Badge variant="outline" className="shrink-0 self-center">
                    {t("approvalBadge")}
                  </Badge>
                )
              }
              subtitle={
                task.settings.description_override?.trim() ||
                definition?.description
              }
              removeLabel={t("remove", { name })}
              onRemove={() => remove(id)}
            >
              <div className="space-y-2">
                <FormLabel htmlFor={`task-${id}-when`} icon={MessageSquare}>
                  {t("when")}
                </FormLabel>
                <Textarea
                  id={`task-${id}-when`}
                  className="h-[100px] resize-none"
                  value={task.settings.description_override ?? ""}
                  placeholder={definition?.description}
                  onChange={(event) =>
                    patch(id, {
                      description_override: event.target.value || null,
                    })
                  }
                />
              </div>
              <div className="flex items-center justify-between gap-3">
                <label
                  htmlFor={`task-${id}-approval`}
                  className="text-control font-medium"
                >
                  {t("approval")}
                </label>
                <Switch
                  id={`task-${id}-approval`}
                  checked={held}
                  onCheckedChange={(checked) =>
                    patch(id, { requires_user_confirmation: checked })
                  }
                />
              </div>
            </SelectedItemRow>
          );
        })}
      </SelectedItems>
    </AccordionControl>
  );
}
