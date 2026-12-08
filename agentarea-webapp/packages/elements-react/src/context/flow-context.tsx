// Copyright © 2024 Ory Corp
// SPDX-License-Identifier: Apache-2.0

import {
  Dispatch,
  PropsWithChildren,
  createContext,
  useContext,
  useState,
} from "react"
import { OryFlowContainer } from "../util/flowContainer"
import { withoutInputNodes } from "../util/nodes"
import { FormState, FormStateAction, useFormStateReducer } from "./form-state"

/**
 * Returns an object that contains the current flow and the flow type, as well as the configuration.
 *
 * @returns The current flow container
 * @group Hooks
 */
export function useOryFlow() {
  const ctx = useContext(OryFlowContext)
  if (!ctx) {
    throw new Error("useOryFlow must be used within a OryFlowProvider")
  }

  return ctx
}

/**
 * Function to set the flow container.
 * @interface
 */
export type FlowContainerSetter = Dispatch<OryFlowContainer>

/**
 * The return value of the OryFlowContext.
 */
export type FlowContextValue = OryFlowContainer & {
  /**
   * Function to set the flow container.
   */
  setFlowContainer: FlowContainerSetter

  /**
   * The current form state.
   * @see FormState
   */
  formState: FormState

  /**
   * Dispatch function to update the form state.
   */
  dispatchFormState: Dispatch<FormStateAction>

  /**
   * Value of the social auth button currently pending redirect.
   */
  pendingSocialNodeValue: string | null

  /**
   * Updates the currently pending social auth button.
   */
  setPendingSocialNodeValue: Dispatch<string | null>
}

// This is fine, because we don't export the context itself and guard from it being null in useOryFlow
const OryFlowContext = createContext<FlowContextValue>(null!)

/**
 * Props type for the OryFlowProvider component.
 *
 * @hidden
 * @inline
 */
export type OryFlowProviderProps = PropsWithChildren<
  OryFlowContainer & {
    /**
     * Names of input nodes the form never shows, in the first flow and in
     * every flow a submit returns.
     */
    hiddenNodes?: readonly string[]
  }
>

/**
 *
 * @param props - The properties for the OryFlowProvider component.
 * @returns
 */
export function OryFlowProvider({
  children,
  hiddenNodes,
  ...container
}: OryFlowProviderProps) {
  const initial = withoutInputNodes(container as OryFlowContainer, hiddenNodes)
  const [flowContainer, setFlowContainer] = useState(initial)
  const [formState, dispatchFormState] = useFormStateReducer(initial)
  const [pendingSocialNodeValue, setPendingSocialNodeValue] = useState<string | null>(null)

  return (
    <OryFlowContext.Provider
      value={
        {
          ...flowContainer,
          setFlowContainer: (next) => {
            const shown = withoutInputNodes(next, hiddenNodes)
            setFlowContainer(shown)
            dispatchFormState({
              type: "action_flow_update",
              flow: shown,
            })
          },
          formState,
          dispatchFormState,
          pendingSocialNodeValue,
          setPendingSocialNodeValue,
        } as FlowContextValue
      }
    >
      {children}
    </OryFlowContext.Provider>
  )
}
