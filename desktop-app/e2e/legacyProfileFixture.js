import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

export function writeLegacyProfile(appData, repository, name, config) {
  const encoded = Array.from(Buffer.from(repository), (byte) => {
    if (byte === 47) return "-";
    if ((byte >= 97 && byte <= 122) || (byte >= 48 && byte <= 57)) return String.fromCharCode(byte);
    return `~${byte.toString(16).padStart(2, "0")}`;
  }).join("");
  const segments = (encoded.match(/.{1,96}/g) ?? []).map((segment) => `repo${segment}`);
  const directory = join(appData, "factory-profiles", ...segments);
  mkdirSync(directory, { recursive: true });
  const path = join(directory, `${name}.json`);
  writeFileSync(path, config);
  return path;
}
