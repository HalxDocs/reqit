import { create } from "zustand";
import type { RequestState, ResponseResult } from "@/features/request/types/request";
import { uid } from "@/shared/lib/id";
import { useRequestStore } from "@/features/request/stores/useRequestStore";
import { useResponseStore } from "@/features/request/stores/useResponseStore";
import { showConfirm } from "@/shared/components/ConfirmModal";
import { snapshotRequestState } from "@/features/request/lib/snapshotRequest";
import { sanitizeOAuth2Config } from "@/features/presets/stores/usePresetStore";

export interface Tab {
  id: string;
  title: string;
  pinned: boolean;
  // savedRequestID links the tab to a persisted SavedRequest so subsequent
  // saves can update in place rather than always creating new entries.
  savedRequestID: string | null;
  request: RequestState;
  response: ResponseResult | null;
  dirty: boolean;
}

const STORAGE_KEY = "flux:tabs";

const emptyRequest = (): RequestState => ({
  method: "GET",
  url: "",
  params: [{ id: uid("kv"), key: "", value: "", enabled: true }],
  headers: [
    { id: uid("kv"), key: "Content-Type", value: "application/json", enabled: false },
    { id: uid("kv"), key: "", value: "", enabled: true },
  ],
  bodyType: "none",
  bodyRaw: "",
  bodyForm: [{ id: uid("kv"), key: "", value: "", enabled: true }],
  authType: "none",
  authToken: "",
  authUser: "",
  authPass: "",
  authKeyName: "X-API-Key",
  authKeyValue: "",
  authKeyIn: "header",
  preSetVars: [{ id: uid("sv"), key: "", value: "" }],
  extractRules: [{ id: uid("er"), type: "body_json", source: "", target: "" }],
  oauth2Config: undefined,
  clientCert: "",
  clientKey: "",
  graphqlQuery: "",
  graphqlVariables: "",
  preScript: "",
  postScript: "",
  notes: "",
  timeout: 0,
});

const newTab = (overrides: Partial<Tab> = {}): Tab => ({
  id: uid("tab"),
  title: "Untitled",
  pinned: false,
  savedRequestID: null,
  request: emptyRequest(),
  response: null,
  dirty: false,
  ...overrides,
});

// Field selection delegates to snapshotRequestState (the single source of
// truth shared with undo) — a hand-kept copy here previously drifted from
// it. Only the concrete defaults for optional fields are reapplied.
const pickRequestState = (): RequestState => {
  const s = snapshotRequestState();
  return {
    ...s,
    authUsername: s.authUsername ?? "",
    authPassword: s.authPassword ?? "",
    timeout: s.timeout ?? 0,
    grpcService: s.grpcService ?? "",
    grpcMethod: s.grpcMethod ?? "",
    grpcBody: s.grpcBody ?? "",
    soapAction: s.soapAction ?? "",
    soapVersion: s.soapVersion ?? "1.1",
    soapBody: s.soapBody ?? "",
    mqttTopic: s.mqttTopic ?? "",
    mqttPayload: s.mqttPayload ?? "",
    mqttQoS: s.mqttQoS ?? 0,
  };
};

export function deriveTitle(state: RequestState, fallback?: string): string {
  if (fallback) return fallback;
  const url = state.url.trim();
  if (!url) return "Untitled";
  try {
    const parsed = new URL(url.includes("://") ? url : `https://${url}`);
    return parsed.pathname === "/" ? parsed.host : `${parsed.host}${parsed.pathname}`;
  } catch {
    return url.length > 32 ? `${url.slice(0, 32)}…` : url;
  }
}

function isDirtyTab(tab: Tab, liveState: RequestState, liveResponse: ResponseResult | null): boolean {
  if (tab.savedRequestID) {
    // Saved tabs: dirty if any field differs from the saved snapshot.
    return JSON.stringify(tab.request) !== JSON.stringify(liveState) || JSON.stringify(tab.response) !== JSON.stringify(liveResponse);
  }
  // Unsaved tabs: dirty if they have meaningful content (URL or body)
  return !!(liveState.url.trim() || liveState.bodyRaw.trim() || liveState.bodyForm.some((f) => f.key || f.value));
}

type TabsStore = {
  tabs: Tab[];
  activeID: string;

  hydrate: () => void;
  newTab: (overrides?: Partial<Tab>) => Tab;
  setActive: (id: string) => void;
  closeTab: (id: string) => Promise<void>;
  togglePin: (id: string) => void;
  updateActiveTitle: () => void;
  syncFromActiveStores: () => void;
  markActiveSaved: (savedRequestID: string, title: string) => void;
  moveTab: (id: string, toIndex: number) => void;
  refreshTitleFromUrl: () => void;
  resetTabs: () => void;
};

// Tabs persist on (nearly) every keystroke, so the on-disk copy must never
// hold live credentials: OAuth secrets go through the same sanitizer presets
// use, passwords/API keys/the mTLS private key are stripped (the in-memory
// tab keeps them; a recovered tab just asks the user to re-enter), and
// response bodies are truncated so a large payload cannot blow the ~5 MB
// localStorage quota and silently disable crash recovery.
const PERSIST_BODY_LIMIT = 64 * 1024;

function sanitizeTabForPersist(tab: Tab): Tab {
  const r = tab.request;
  return {
    ...tab,
    request: {
      ...r,
      authToken: "",
      authPass: "",
      authPassword: "",
      authKeyValue: "",
      clientKey: "",
      oauth2Config: sanitizeOAuth2Config(r.oauth2Config),
    },
    response:
      tab.response && tab.response.body.length > PERSIST_BODY_LIMIT
        ? { ...tab.response, body: tab.response.body.slice(0, PERSIST_BODY_LIMIT) }
        : tab.response,
  };
}

function persist(state: { tabs: Tab[]; activeID: string }) {
  const attempt = (tabs: Tab[]) => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ tabs, activeID: state.activeID }));
  };
  try {
    attempt(state.tabs.map(sanitizeTabForPersist));
  } catch {
    // Quota: retry once without response bodies before giving up.
    try {
      attempt(state.tabs.map((t) => ({ ...sanitizeTabForPersist(t), response: null })));
    } catch (e) {
      console.warn("reqit: could not persist tabs (storage quota):", e);
    }
  }
}

function readPersisted(): { tabs: Tab[]; activeID: string } | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || !Array.isArray(parsed.tabs) || parsed.tabs.length === 0) return null;
    // Scrub credentials persisted by older builds, same as persist() does.
    parsed.tabs = parsed.tabs.map((t: Tab) => sanitizeTabForPersist(t));
    return parsed;
  } catch {
    return null;
  }
}

const initial = newTab({ title: "Untitled" });

export const useTabsStore = create<TabsStore>((set, get) => ({
  tabs: [initial],
  activeID: initial.id,

  hydrate: () => {
    const stored = readPersisted();
    if (!stored) {
      // Use the in-memory initial; push it to active stores.
      const t = get().tabs[0];
      useRequestStore.getState().loadState(t.request);
      useResponseStore.setState({ response: t.response, isLoading: false, startedAt: null });
      return;
    }
    set({ tabs: stored.tabs, activeID: stored.activeID });
    const active = stored.tabs.find((t) => t.id === stored.activeID) ?? stored.tabs[0];
    useRequestStore.getState().loadState(active.request);
    useResponseStore.setState({
      response: active.response,
      isLoading: false,
      startedAt: null,
    });
  },

  newTab: (overrides) => {
    // Save outgoing tab snapshot first so we don't lose unsaved edits.
    get().syncFromActiveStores();

    const t = newTab(overrides);
    const tabs = [...get().tabs, t];
    set({ tabs, activeID: t.id });
    persist({ tabs, activeID: t.id });

    useRequestStore.getState().loadState(t.request);
    useResponseStore.setState({ response: t.response, isLoading: false, startedAt: null });
    return t;
  },

  setActive: (id) => {
    if (id === get().activeID) return;
    get().syncFromActiveStores();

    const next = get().tabs.find((t) => t.id === id);
    if (!next) return;
    set({ activeID: id });
    persist({ tabs: get().tabs, activeID: id });

    useRequestStore.getState().loadState(next.request);
    useResponseStore.setState({
      response: next.response,
      isLoading: false,
      startedAt: null,
    });
  },

  closeTab: async (id) => {
    const tabs = get().tabs;
    const target = tabs.find((t) => t.id === id);
    if (target) {
      const liveState = target.id === get().activeID ? pickRequestState() : target.request;
      const liveResponse = target.id === get().activeID ? useResponseStore.getState().response : target.response;
      if (isDirtyTab(target, liveState, liveResponse)) {
        const ok = await showConfirm({
          title: "Close tab?",
          message: `"${target.title}" has unsaved changes. Close without saving?`,
          confirmLabel: "Close",
          cancelLabel: "Keep",
          variant: "danger",
        });
        if (!ok) return;
      }
    }
    if (tabs.length === 1) {
      // Keep at least one tab — reset to a fresh untitled tab instead of empty state.
      const fresh = newTab();
      set({ tabs: [fresh], activeID: fresh.id });
      persist({ tabs: [fresh], activeID: fresh.id });
      useRequestStore.getState().reset();
      useResponseStore.setState({ response: null, isLoading: false, startedAt: null });
      return;
    }
    const idx = tabs.findIndex((t) => t.id === id);
    if (idx === -1) return;
    const next = tabs.filter((t) => t.id !== id);
    let activeID = get().activeID;
    if (activeID === id) {
      const neighbor = next[idx] ?? next[idx - 1] ?? next[0];
      if (!neighbor) return;
      activeID = neighbor.id;
      useRequestStore.getState().loadState(neighbor.request);
      useResponseStore.setState({
        response: neighbor.response,
        isLoading: false,
        startedAt: null,
      });
    }
    set({ tabs: next, activeID });
    persist({ tabs: next, activeID });
  },

  updateActiveTitle: () => {
    const state = pickRequestState();
    const title = deriveTitle(state);
    set((s) => ({
      tabs: s.tabs.map((t) =>
        t.id === s.activeID && !t.savedRequestID ? { ...t, title } : t,
      ),
    }));
  },

  syncFromActiveStores: () => {
    const reqState = pickRequestState();
    const response = useResponseStore.getState().response;
    set((s) => ({
      tabs: s.tabs.map((t) =>
        t.id === s.activeID
          ? {
              ...t,
              request: reqState,
              response,
              title: t.savedRequestID ? t.title : deriveTitle(reqState, t.title === "Untitled" ? undefined : undefined),
              dirty: isDirtyTab(t, reqState, response),
            }
          : t,
      ),
    }));
    persist({ tabs: get().tabs, activeID: get().activeID });
  },

  markActiveSaved: (savedRequestID, title) => {
    set((s) => ({
      tabs: s.tabs.map((t) =>
        t.id === s.activeID
          ? { ...t, savedRequestID, title, dirty: false }
          : t,
      ),
    }));
    persist({ tabs: get().tabs, activeID: get().activeID });
  },

  moveTab: (id, toIndex) => {
    set((s) => {
      const idx = s.tabs.findIndex((t) => t.id === id);
      if (idx === -1 || toIndex < 0 || toIndex >= s.tabs.length) return s;
      const tabs = [...s.tabs];
      const [moved] = tabs.splice(idx, 1);
      tabs.splice(toIndex, 0, moved);
      return { tabs };
    });
    persist({ tabs: get().tabs, activeID: get().activeID });
  },

  togglePin: (id) => {
    set((s) => ({
      tabs: s.tabs.map((t) =>
        t.id === id ? { ...t, pinned: !t.pinned } : t,
      ),
    }));
    persist({ tabs: get().tabs, activeID: get().activeID });
  },

  refreshTitleFromUrl: () => {
    const reqState = pickRequestState();
    set((s) => ({
      tabs: s.tabs.map((t) =>
        t.id === s.activeID && !t.savedRequestID
          ? { ...t, title: deriveTitle(reqState) }
          : t,
      ),
    }));
  },

  resetTabs: () => {
    const fresh = newTab();
    localStorage.removeItem(STORAGE_KEY);
    set({ tabs: [fresh], activeID: fresh.id });
    useRequestStore.getState().reset();
  },
}));
