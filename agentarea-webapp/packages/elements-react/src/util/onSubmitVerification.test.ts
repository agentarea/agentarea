import { FlowType, VerificationFlow } from "@ory/client-fetch"
import { describe, expect, it, vi } from "vitest"
import { OryElementsConfiguration } from "../context"
import { onSubmitVerification } from "./onSubmitVerification"

const flow = (state: string, action: string) =>
  ({
    id: "f1",
    state,
    type: "browser",
    ui: { action, method: "GET", nodes: [] },
  }) as unknown as VerificationFlow

function submit(returned: VerificationFlow) {
  const config = {
    sdk: {
      frontend: {
        updateVerificationFlowRaw: async () => ({ value: async () => returned }),
      },
    },
  } as unknown as OryElementsConfiguration
  const onRedirect = vi.fn()
  const setFlowContainer = vi.fn()
  return onSubmitVerification(
    {
      flow: flow("sent_email", "http://kratos/self-service/verification?flow=f1"),
      flowType: FlowType.Verification,
    },
    config,
    { onRedirect, setFlowContainer, body: { method: "code", code: "123456" } },
  ).then(() => ({ onRedirect, setFlowContainer }))
}

describe("onSubmitVerification", () => {
  it("goes to the return address once the code is accepted", async () => {
    const { onRedirect, setFlowContainer } = await submit(
      flow("passed_challenge", "http://localhost:3000/workplace"),
    )
    expect(onRedirect).toHaveBeenCalledWith("http://localhost:3000/workplace", true)
    expect(setFlowContainer).not.toHaveBeenCalled()
  })

  it("stays on the form while the code is still awaited", async () => {
    const next = flow("sent_email", "http://kratos/self-service/verification?flow=f1")
    const { onRedirect, setFlowContainer } = await submit(next)
    expect(onRedirect).not.toHaveBeenCalled()
    expect(setFlowContainer).toHaveBeenCalledWith({ flow: next, flowType: FlowType.Verification })
  })
})
