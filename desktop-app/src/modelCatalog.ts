// Verified 2026-12-25. Selection still depends on CLI version and account access.
export const MODEL_CATALOG: Readonly<Record<string, readonly string[]>> = {
  // CLI catalog: https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/models-manager/models.json
  // Selection/access: https://learn.chatgpt.com/docs/models?surface=cli
  codex: [
    "gpt-6.3-astra", // Requires Codex CLI 0.177.0+; rollout-dependent, not on Free plans.
    "gpt-6.2-astra",
    "gpt-6.2-sol",
    "gpt-6-astra",
    "gpt-6.1-sol",
    "gpt-6.1-terra",
    "gpt-6-sol",
    "gpt-6-luna",
    "gpt-5.6-sol", // Hidden from the picker for most ChatGPT users since 2026-12-02.
    "gpt-5.6-terra", // Hidden from the picker for most ChatGPT users since 2026-12-02.
    "gpt-5.6-luna",
    "gpt-5.5", // API-key sessions only; retired for ChatGPT sign-in.
  ],
  // Full model IDs: https://code.claude.com/docs/en/model-config
  // CLI releases: https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md
  // Status/retirements: https://platform.claude.com/docs/en/about-claude/model-deprecations
  claude: [
    "claude-fable-5-2", // Requires Claude Code 2.1.321+; usage credits may apply.
    "claude-fable-5-1",
    "claude-fable-5",
    "claude-opus-5-6", // Requires Claude Code 2.1.354+; Enterprise admins must enable it.
    "claude-opus-5-5",
    "claude-opus-5",
    "claude-opus-4-8",
    "claude-opus-4-7",
    "claude-opus-4-6",
    "claude-opus-4-5", // Deprecated; selectable until 2027-01-22.
    "claude-sonnet-5-6", // Requires Claude Code 2.1.354+; Enterprise admins must enable it.
    "claude-sonnet-5-5",
    "claude-sonnet-5",
    "claude-sonnet-4-6", // Off the Pro/Max/Ultra picker since 2026-12-17; --model still works.
    "claude-haiku-5-5",
    "claude-haiku-4-5",
  ],
};
