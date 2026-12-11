import type { AgentModelsState } from "./hooks/useAgentModels";

interface AgentModelSource {
  command: string;
  scope: "config" | "field";
  emptyMessages: Record<AgentModelsState["status"], string>;
}

export const agentModelSources: ReadonlyMap<string, AgentModelSource> = new Map([
  ["pi", {
    command: "list_pi_models",
    scope: "field",
    emptyMessages: {
      loading: "loadingPiModels",
      loaded: "noMatchingModels",
      empty: "noPiModels",
      error: "couldNotLoadPiModels",
    },
  }],
  ["opencode", {
    command: "list_opencode_models",
    scope: "config",
    emptyMessages: {
      loading: "loadingOpenCodeModels",
      loaded: "noMatchingModels",
      empty: "noOpenCodeModels",
      error: "couldNotLoadOpenCodeModels",
    },
  }],
]);
