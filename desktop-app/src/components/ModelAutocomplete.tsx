import { useTranslation } from "react-i18next";
import { agentModelSources } from "../agentModelSources";
import { useAgentModels, type AgentModelsState } from "../hooks/useAgentModels";
import { MODEL_CATALOG } from "../modelCatalog";
import { TextAutocomplete } from "./TextAutocomplete";

interface Props {
  id: string;
  agent: string;
  openCodeModels: AgentModelsState;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
}

export function ModelAutocomplete({ id, agent, openCodeModels, value, onChange, placeholder, disabled = false }: Props) {
  const { t } = useTranslation();
  const source = agentModelSources.get(agent);
  const fieldModels = useAgentModels(source?.command, source?.scope === "field");
  const state = source?.scope === "config" ? openCodeModels : fieldModels;
  let models: readonly string[] = [];
  if (source && state.status === "loaded") {
    models = state.models;
  } else if (!source && Object.prototype.hasOwnProperty.call(MODEL_CATALOG, agent)) {
    models = MODEL_CATALOG[agent];
  }
  const emptyMessage = source?.emptyMessages[state.status] ?? "noMatchingModels";
  return (
    <TextAutocomplete
      id={id}
      label={t("model")}
      suggestionsLabel={t("modelSuggestions")}
      emptyMessage={t(emptyMessage)}
      options={models}
      value={value}
      placeholder={placeholder}
      disabled={disabled}
      suggestionsEnabled={source !== undefined || models.length > 0}
      onChange={onChange}
    />
  );
}
