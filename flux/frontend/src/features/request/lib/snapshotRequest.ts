import { useRequestStore } from "@/features/request/stores/useRequestStore";
import type { RequestState } from "@/features/request/types/request";

/**
 * Capture the parts of a request that undo/redo and tab persistence restore.
 *
 * The field list lives in exactly one place and is walked by key, so the
 * snapshot cannot drift from RequestState: an earlier hand-written list
 * omitted oauth2Config/grpc/soap/mqtt/mTLS fields, and because undo restore
 * is a whole-state replace, pressing Ctrl+Z silently wiped them. Adding a
 * field to RequestState means adding its key here — the test enumerates a
 * fully-populated state so a missing key fails loudly.
 */
export const REQUEST_STATE_KEYS = [
  "method",
  "url",
  "params",
  "headers",
  "bodyType",
  "bodyRaw",
  "bodyForm",
  "authType",
  "authToken",
  "authUser",
  "authPass",
  "authUsername",
  "authPassword",
  "authKeyName",
  "authKeyValue",
  "authKeyIn",
  "oauth2Config",
  "grpcService",
  "grpcMethod",
  "grpcBody",
  "soapAction",
  "soapVersion",
  "soapBody",
  "clientCert",
  "clientKey",
  "mqttTopic",
  "mqttPayload",
  "mqttQoS",
  "preSetVars",
  "extractRules",
  "graphqlQuery",
  "graphqlVariables",
  "preScript",
  "postScript",
  "notes",
  "timeout",
] as const satisfies readonly (keyof RequestState)[];

const ARRAY_KEYS = new Set(["params", "headers", "bodyForm", "preSetVars", "extractRules"]);

export function snapshotRequestState(): RequestState {
  const s = useRequestStore.getState();
  const out = {} as Record<string, unknown>;
  for (const key of REQUEST_STATE_KEYS) {
    const value = s[key];
    if (ARRAY_KEYS.has(key) && Array.isArray(value)) {
      out[key] = [...value];
    } else if (key === "oauth2Config" && value && typeof value === "object") {
      out[key] = { ...value };
    } else {
      out[key] = value;
    }
  }
  return out as unknown as RequestState;
}
