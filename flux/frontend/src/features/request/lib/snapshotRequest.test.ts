import { describe, it, expect, beforeEach } from "vitest";
import { snapshotRequestState, REQUEST_STATE_KEYS } from "./snapshotRequest";
import { useRequestStore } from "@/features/request/stores/useRequestStore";
import type { RequestState } from "@/features/request/types/request";

const FULL: RequestState = {
  method: "POST",
  url: "https://api.example.com/x",
  params: [{ id: "1", key: "a", value: "1", enabled: true }],
  headers: [{ id: "2", key: "X-A", value: "b", enabled: true }],
  bodyType: "json",
  bodyRaw: "{}",
  bodyForm: [{ id: "3", key: "f", value: "v", enabled: true }],
  authType: "oauth2",
  authToken: "tok",
  authUser: "u",
  authPass: "p",
  authUsername: "du",
  authPassword: "dp",
  authKeyName: "X-Key",
  authKeyValue: "kv",
  authKeyIn: "header",
  oauth2Config: {
    authUrl: "https://idp.example/auth",
    tokenUrl: "https://idp.example/token",
    deviceUrl: "",
    clientId: "cid",
    clientSecret: "cs",
    scopes: "openid",
    redirectUri: "http://127.0.0.1/cb",
    usePkce: true,
  },
  grpcService: "svc",
  grpcMethod: "Call",
  grpcBody: "{}",
  soapAction: "urn:x",
  soapVersion: "1.2",
  soapBody: "<x/>",
  clientCert: "CERT",
  clientKey: "KEY",
  mqttTopic: "t/1",
  mqttPayload: "hello",
  mqttQoS: 1,
  preSetVars: [{ id: "4", key: "k", value: "v" }],
  extractRules: [{ id: "5", type: "body_json", source: "id", target: "tid" }],
  graphqlQuery: "{ x }",
  graphqlVariables: "{}",
  preScript: "//pre",
  postScript: "//post",
  notes: "n",
  timeout: 30,
};

describe("snapshotRequestState", () => {
  beforeEach(() => {
    useRequestStore.setState(FULL);
  });

  it("round-trips every RequestState field (undo must not wipe protocol fields)", () => {
    const snap = snapshotRequestState();
    for (const key of Object.keys(FULL) as (keyof RequestState)[]) {
      expect(snap[key], `field ${key} missing from snapshot`).toEqual(FULL[key]);
    }
  });

  it("covers the full RequestState shape by key list", () => {
    // If a field is added to RequestState + FULL but not to the key list,
    // the round-trip test above fails; this asserts the inverse direction
    // (no phantom keys).
    for (const key of REQUEST_STATE_KEYS) {
      expect(FULL, `snapshot key ${key} not in RequestState fixture`).toHaveProperty(key);
    }
  });

  it("copies arrays and oauth2Config instead of aliasing live state", () => {
    const snap = snapshotRequestState();
    expect(snap.params).not.toBe(FULL.params);
    expect(snap.oauth2Config).not.toBe(FULL.oauth2Config);
    expect(snap.oauth2Config).toEqual(FULL.oauth2Config);
  });
});
