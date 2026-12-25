---
title: Call models from your app
type: guide
description: "Use the workspace's models from your own code with any OpenAI client, on one API key that reaches nothing else."
prerequisites:
  - /guides/agents/choose-a-model
related:
  - /guides/mcp/issue-access-tokens
  - /guides/governance/set-a-budget
  - /guides/mcp/build-a-live-page
last_updated: 2026-12-25
---

Do this when your app needs a model's answer, not an agent's work. The
workspace's chat models answer in the OpenAI chat format, so you keep the client
you have and change its base URL and key. Provider keys stay in AgentArea, and
every call counts against the workspace's spend.

## Prerequisites

<Info>
- A workspace with at least one active chat model.
- Server-side code to hold the key. In a browser anyone can read it and spend
  your money.
</Info>

## Steps

<Steps titleSize="h3">
  <Step title="Create a key that reaches only the models">
    In **Settings → API keys**, create a key with **Models only** on. Over the API:

    ```bash
    curl -s -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/api-keys/" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" \
      -H "Content-Type: application/json" \
      -d '{"name": "my-app", "models_only": true}'
    ```

    An ordinary key works too, but it carries your access to the whole
    workspace. A models-only key starts with `sk_aam_` and is
    refused everywhere else: 403 on the REST API, 401 over MCP and A2A.
  </Step>

  <Step title="Pick a model">
    ```bash
    curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/llm/models" \
      -H "Authorization: Bearer $AGENTAREA_API_KEY" | jq '.data[] | {id, name, model}'
    ```

    Pass any of the three as `model`. The `id` never changes meaning. When
    several models share a name, the name means the one added first.
  </Step>

  <Step title="Call it">
    ```ts
    import OpenAI from "openai";

    const llm = new OpenAI({
      apiKey: process.env.AGENTAREA_API_KEY,
      baseURL: `${process.env.AGENTAREA_URL}/v1/workspaces/${process.env.WORKSPACE}/llm`,
    });

    const stream = await llm.chat.completions.create({
      model: "kimi-k2.6",
      messages: [{ role: "user", content: "Name three uses for a paperclip." }],
      stream: true,
    });
    for await (const chunk of stream) {
      process.stdout.write(chunk.choices[0]?.delta?.content ?? "");
    }
    ```

    The Vercel AI SDK takes the same base URL and key through
    `createOpenAICompatible`.
  </Step>
</Steps>

## What a request may carry

| Parameter | Support |
|---|---|
| `messages` | Text, `image_url` at `detail: auto`, and `file` with `file_data` as a data URL |
| `tools` | Function tools; `tool_choice` only `auto` |
| `response_format` | `text`, or `json_schema` with a schema. Providers on the Anthropic API refuse a schema with 400 |
| `strict` on a schema or a tool | Passed to providers on the OpenAI API; those on the Anthropic API ignore it on tools |
| `stream`, `stream_options.include_usage` | Yes. Tool calls arrive whole, at the end |
| `temperature` | Passed to the model |
| `reasoning_effort` | Passed to the model. Providers on the Anthropic API refuse it with 400 |
| `user`, `metadata`, `store`, `service_tier`, `safety_identifier`, `prompt_cache_key` | Accepted, no effect |
| `max_tokens`, `max_completion_tokens` | Lowered to the workspace policy's per-call limit and the model's own |
| `top_p`, `stop`, `n`, penalties | Only at their defaults |

Any other parameter that would change the answer is refused with 400
`unsupported_parameter`. A reasoning model's thinking comes in
`reasoning_content`.

## Limits

- 300 calls a minute for each key.
- Closing the connection does not stop a call. The model finishes and the
  workspace pays for the whole answer, so set `max_tokens`.
- Models that run on a ChatGPT subscription are not listed and cannot be called.
- The workspace's spend caps and those of the person who created the key apply.
  An agent's caps do not, since no agent takes part.

## Verify

```bash
curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/llm/chat/completions" \
  -H "Authorization: Bearer $AGENTAREA_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model": "kimi-k2.6", "messages": [{"role": "user", "content": "Say hi"}]}' \
  | jq '.choices[0].message.content, .usage'
```

## Troubleshooting

<AccordionGroup>
  <Accordion title="402 on a call">
    A spend cap is reached, or the plan or balance does not cover the call. The
    message says which; `code` is `spend_cap_reached` for a cap.
  </Accordion>
  <Accordion title="403: This key only calls the workspace's models">
    A models-only key was used on another endpoint. Use an ordinary key there.
  </Accordion>
  <Accordion title="502 with code incomplete_answer">
    The provider ended the answer early or did not report its token usage. You
    are not charged. A self-hosted model must report usage to be called.
  </Accordion>
  <Accordion title="502 with code provider_auth">
    The provider refused the credentials stored in AgentArea. Your key is fine;
    fix the key in the provider's settings.
  </Accordion>
</AccordionGroup>

## Related

<Columns cols={2}>
  <Card title="Issue access tokens" icon="plug" href="/guides/mcp/issue-access-tokens">
    Create, rotate and revoke keys
  </Card>
  <Card title="Set a budget" icon="scale-balanced" href="/guides/governance/set-a-budget">
    Cap what the workspace or a person spends
  </Card>
</Columns>
