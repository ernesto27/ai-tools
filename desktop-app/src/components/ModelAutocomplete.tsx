import { useTranslation } from "react-i18next";
import { usePiModels, type PiModelsState } from "../hooks/usePiModels";
import { MODEL_CATALOG } from "../modelCatalog";
import { TextAutocomplete } from "./TextAutocomplete";

const PI_EMPTY_MESSAGES: Record<PiModelsState["status"], string> = {
  loading: "loadingPiModels",
  loaded: "noMatchingModels",
  empty: "noPiModels",
  error: "couldNotLoadPiModels",
};

interface Props {
  id: string;
  agent: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
}

export function ModelAutocomplete({ id, agent, value, onChange, placeholder, disabled = false }: Props) {
  const { t } = useTranslation();
  const isPi = agent === "pi";
  const pi = usePiModels(isPi);
  const catalogModels = Object.prototype.hasOwnProperty.call(MODEL_CATALOG, agent)
    ? MODEL_CATALOG[agent]
    : [];
  const models = isPi ? (pi.status === "loaded" ? pi.models : []) : catalogModels;
  return (
    <TextAutocomplete
      id={id}
      label={t("model")}
      suggestionsLabel={t("modelSuggestions")}
      emptyMessage={t(isPi ? PI_EMPTY_MESSAGES[pi.status] : "noMatchingModels")}
      options={models}
      value={value}
      placeholder={placeholder}
      disabled={disabled}
      suggestionsEnabled={isPi || models.length > 0}
      onChange={onChange}
    />
  );
}
