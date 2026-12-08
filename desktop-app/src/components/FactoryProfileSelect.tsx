import { useTranslation } from "react-i18next";
import type { FactoryProfile } from "../factoryProfiles";
import { Select } from "./ui";

interface Props {
  profiles: FactoryProfile[];
  value: string;
  disabled?: boolean;
  fallbackLabel?: string;
  leading?: { value: string; label: string; disabled?: boolean }[];
  id?: string;
  label?: string;
  onChange: (id: string) => void;
}

export function FactoryProfileSelect({
  profiles, value, disabled, fallbackLabel, leading, id = "factory-profile-select", label, onChange,
}: Props) {
  const { t } = useTranslation();
  return (
    <label className="flex min-w-0 items-center gap-3">
      <span>{label ?? t("factoryProfile")}</span>
      <Select id={id} className="min-w-0 max-w-full" value={value} disabled={disabled}
        onChange={(event) => onChange(event.target.value)}>
        {(leading ?? [{ value: "", label: t("repositoryDefaultProfile") }]).map((option) => (
          <option key={option.value} value={option.value} disabled={option.disabled}>{option.label}</option>
        ))}
        {profiles.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
        {value && !leading?.some((option) => option.value === value)
          && !profiles.some(({ id }) => id === value) && (!leading || fallbackLabel) && (
          <option value={value} disabled={!!leading}>{fallbackLabel ?? value}</option>
        )}
      </Select>
    </label>
  );
}
