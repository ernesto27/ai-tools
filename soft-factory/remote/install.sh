#!/usr/bin/env bash
set -euo pipefail

sudo apt-get update
sudo apt-get install -y ca-certificates
sudo apt-get install -y curl
sudo apt-get install -y git
sudo apt-get install -y openssh-client
sudo apt-get install -y tar
sudo apt-get install -y docker.io

sudo systemctl enable --now docker
sudo usermod -aG docker "$(id -un)"
sg docker -c 'docker info >/dev/null'

export PATH="$HOME/.local/bin:$PATH"

login_profile="$HOME/.profile"
if [[ -r "$HOME/.bash_profile" ]]; then
  login_profile="$HOME/.bash_profile"
elif [[ -r "$HOME/.bash_login" ]]; then
  login_profile="$HOME/.bash_login"
fi

path_setting='case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) export PATH="$HOME/.local/bin:$PATH" ;; esac'
if ! grep -Fqx -- "$path_setting" "$login_profile" 2>/dev/null; then
  printf '\n%s\n' "$path_setting" >> "$login_profile"
fi

curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/agent-sandbox/install.sh | bash
curl -fsSL https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/install.sh | bash

software-factory doctor

cat <<'NEXT_STEPS'

Installation complete. Finish setup as the same Linux user.

1. Sign out and back in to pick up Docker group membership.
   Confirm Docker access with:
   docker info

2. Set up GitHub SSH access if you use an SSH remote.
   Reuse an existing key or create one if needed:
   ssh-keygen -t ed25519 -C "you@example.com"
   cat ~/.ssh/id_ed25519.pub
   Add the public key in GitHub under Settings > SSH and GPG keys.
   Test access with:
   ssh -T git@github.com

3. Clone the repository you want Software Factory to work on and set your Git identity.
   git clone git@github.com:OWNER/REPO.git
   cd REPO
   git config user.name "Your Name"
   git config user.email "you@example.com"

4. Install your chosen coding agent and sign in on this machine.
   For Codex, after installing it, run:
   codex login --device-auth

5. Add software-factory.json and task.txt to the repository root.
   Set agentSandbox.agent to your chosen agent, choose a fresh branch,
   and set agentSandbox.run.filePrompt to include task.txt.
   For a first run, set agentSandbox.push and agentSandbox.pr to false.

6. Start the workflow in the background from the repository root.
   software-factory --detach

   Check progress:
   software-factory ps

   After it finishes, find summary.log under:
   ~/.config/software-factory/logs/<project>-<id>/<branch>/

   If your installed version lacks --detach, run software-factory
   in a terminal session you can keep open.

For GitHub pull requests, also install and authenticate gh and verify push
access to origin.
NEXT_STEPS
