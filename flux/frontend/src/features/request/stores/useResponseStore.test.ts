import { describe, it, expect, beforeEach } from "vitest";
import { useResponseStore, MAX_STREAM_EVENTS, MAX_STREAM_BODY } from "./useResponseStore";

describe("useResponseStore", () => {
  beforeEach(() => {
    useResponseStore.setState({ response: null, isLoading: false, startedAt: null });
  });

  it("starts with no response", () => {
    expect(useResponseStore.getState().response).toBeNull();
    expect(useResponseStore.getState().isLoading).toBe(false);
  });

  it("setLoading sets loading and startedAt", () => {
    useResponseStore.getState().setLoading(true);
    const s = useResponseStore.getState();
    expect(s.isLoading).toBe(true);
    expect(s.startedAt).toBeTypeOf("number");
  });

  it("setResponse clears loading", () => {
    useResponseStore.getState().setLoading(true);
    useResponseStore.getState().setResponse({
      status: "200 OK",
      statusCode: 200,
      headers: { "content-type": "application/json" },
      body: '{"ok":true}',
      bodyIsBase64: false,
      timingMs: 150,
      sizeBytes: 13,
      error: "",
      cookies: [],
    });
    const s = useResponseStore.getState();
    expect(s.response?.statusCode).toBe(200);
    expect(s.isLoading).toBe(false);
  });

  it("clearResponse resets all fields", () => {
    useResponseStore.getState().setLoading(true);
    useResponseStore.getState().clearResponse();
    const s = useResponseStore.getState();
    expect(s.response).toBeNull();
    expect(s.isLoading).toBe(false);
    expect(s.startedAt).toBeNull();
  });
});

describe("appendStreamEvent caps", () => {
  beforeEach(() => {
    useResponseStore.setState({ response: null, streamEvents: [], streaming: false });
  });

  it("caps retained events at MAX_STREAM_EVENTS, keeping the newest", () => {
    for (let i = 0; i < MAX_STREAM_EVENTS + 25; i++) {
      useResponseStore.getState().appendStreamEvent({ data: `ev${i}` });
    }
    const events = useResponseStore.getState().streamEvents;
    expect(events).toHaveLength(MAX_STREAM_EVENTS);
    expect(events[events.length - 1].data).toBe(`ev${MAX_STREAM_EVENTS + 24}`);
  });

  it("caps accumulated body size", () => {
    const chunk = "x".repeat(4096);
    for (let i = 0; i < MAX_STREAM_BODY / 4096 + 10; i++) {
      useResponseStore.getState().appendStreamEvent({ data: chunk });
    }
    const body = useResponseStore.getState().response?.body ?? "";
    expect(body.length).toBeLessThanOrEqual(MAX_STREAM_BODY);
  });
});
