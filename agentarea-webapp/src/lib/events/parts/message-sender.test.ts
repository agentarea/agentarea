import { describe, expect, it } from "vitest";
import { messageSender } from "./message-sender";

describe("messageSender", () => {
  it("reads a stream monitor, the run itself and a person", () => {
    expect(
      messageSender({ type: "stream", id: "m1", name: "client-inbox" })
    ).toEqual({ kind: "stream", name: "client-inbox" });
    expect(messageSender({ type: "platform" })).toEqual({ kind: "platform" });
    expect(messageSender({ type: "user", id: "u1" })).toEqual({
      kind: "user",
      id: "u1",
    });
  });

  it("takes a message with no sender for a person's", () => {
    expect(messageSender(undefined)).toEqual({ kind: "user", id: null });
  });
});
