// Copyright © 2025 Ory Corp
// SPDX-License-Identifier: Apache-2.0

import {
  isUiNodeInputAttributes,
  UiNode,
  UiNodeInputAttributes,
  UiText,
} from "@ory/client-fetch"
import { uiTextToFormattedMessage } from "./i18n"
import { useIntl } from "react-intl"
import { OryFlowContainer } from "./flowContainer"

/**
 * Drops the input nodes with the given names from the flow, so the form neither
 * renders nor submits them.
 */
export function withoutInputNodes<T extends OryFlowContainer>(
  container: T,
  names: readonly string[] | undefined,
): T {
  if (!names?.length || !("ui" in container.flow)) {
    return container
  }
  const hidden = new Set(names)
  const { ui } = container.flow
  return {
    ...container,
    flow: {
      ...container.flow,
      ui: {
        ...ui,
        nodes: ui.nodes.filter(
          ({ attributes }) =>
            !(isUiNodeInputAttributes(attributes) && hidden.has(attributes.name)),
        ),
      },
    },
  }
}

export function findScreenSelectionButton(
  nodes: UiNode[],
): { attributes: UiNodeInputAttributes } | undefined {
  return nodes.find(
    (node) =>
      node.attributes.node_type === "input" &&
      node.attributes.type === "submit" &&
      node.attributes.name === "screen",
  ) as { attributes: UiNodeInputAttributes }
}

export function isDynamicText(
  text: UiText,
): text is UiText & { context: { name: string } } {
  return (
    text.id === 1070002 &&
    !!text.context &&
    "name" in text.context &&
    typeof text.context["name"] === "string"
  )
}

export function resolveLabel(text: UiText, intl: ReturnType<typeof useIntl>) {
  if (isDynamicText(text)) {
    const field = text.context.name
    return intl.formatMessage({
      id: `forms.label.${field}`,
      defaultMessage: text.text,
    })
  }
  return uiTextToFormattedMessage(text, intl)
}
