import { UiNode, isUiNodeInputAttributes } from "@ory/client-fetch"
import { defaultNodeSorter } from "./component"

const input = (group: string, name: string, type: string): UiNode => ({
  type: "input",
  group: group as UiNode["group"],
  messages: [],
  meta: {},
  attributes: { node_type: "input", name, type: type as never, disabled: false },
})

const names = (nodes: UiNode[]) =>
  [...nodes]
    .sort(defaultNodeSorter)
    .map((n) => (isUiNodeInputAttributes(n.attributes) ? n.attributes.name : ""))

describe("defaultNodeSorter", () => {
  test("a unified registration reads fields, then consent, then the button", () => {
    // The order Kratos v26 returns for registration.style: unified.
    const nodes = [
      input("oidc", "provider", "submit"),
      input("default", "traits.name.first", "text"),
      input("password", "password", "password"),
      input("default", "traits.name.last", "text"),
      input("default", "traits.email", "email"),
      input("default", "traits.consent_pdn", "checkbox"),
      input("password", "method", "submit"),
    ]
    expect(names(nodes)).toEqual([
      "provider",
      "traits.name.first",
      "traits.name.last",
      "traits.email",
      "password",
      "traits.consent_pdn",
      "method",
    ])
  })

  test("a unified login keeps identifier, password, button", () => {
    const nodes = [
      input("default", "identifier", "text"),
      input("password", "password", "password"),
      input("password", "method", "submit"),
    ]
    expect(names(nodes)).toEqual(["identifier", "password", "method"])
  })

  test("a captcha sits above the button", () => {
    const nodes = [
      input("default", "traits.email", "email"),
      input("password", "password", "password"),
      input("password", "method", "submit"),
      input("captcha", "transient_payload.captcha", "text"),
    ]
    expect(names(nodes)).toEqual([
      "traits.email",
      "password",
      "transient_payload.captcha",
      "method",
    ])
  })
})
