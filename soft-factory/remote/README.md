# Install Software Factory on Ubuntu

Run [install.sh](install.sh) on an x86_64 Ubuntu server or VM with systemd. Use the regular account that will run Software Factory and make sure it has `sudo` access.

With `curl` installed, download and run the installer on the target machine:

```bash
curl -fsSL -o install.sh \
  https://raw.githubusercontent.com/ernesto27/ai-tools/master/soft-factory/remote/install.sh &&
bash install.sh
```

The script installs Git, Docker, Agent Sandbox, and Software Factory. It starts Docker, adds your user to the `docker` group, and adds `~/.local/bin` to the `PATH` for future Bash login sessions.

## Verify the installation

Sign out and back in to pick up Docker group membership, then run:

```bash
docker info
software-factory doctor
```

Before running a workflow, install and authenticate your chosen coding agent as the same user. Then follow the [first-run guide](../site-docs/guide/first-run.md) to configure your target repository.

## Test locally with QEMU

Use [ubuntu-vm.sh](ubuntu-vm.sh) to start a terminal-only Ubuntu 26.04 Server VM with QEMU and KVM. The VM has 6 vCPUs, 16 GiB of RAM, and a 50 GiB virtual disk.

### 1. Start the VM on your host

From the Software Factory repository root, run:

```bash
./remote/ubuntu-vm.sh
```

On first run, the script downloads Ubuntu and creates the VM disk and SSH key under `~/vms/ubuntu-26-cloud`. Leave this terminal open when the serial console shows `ubuntu-26-local login:`.

### 2. Copy the installer and connect from your host

Open a second host terminal in the repository root and run:

```bash
scp -i "$HOME/vms/ubuntu-26-cloud/vm-key" -P 2222 remote/install.sh ubuntu@127.0.0.1:~/
ssh -i "$HOME/vms/ubuntu-26-cloud/vm-key" -p 2222 ubuntu@127.0.0.1
```

### 3. Install Software Factory inside the VM

In your SSH session, wait for cloud-init to finish and run [install.sh](install.sh):

```bash
cloud-init status --wait && bash ~/install.sh
```

After installation, reconnect with the `ssh` command from step 2 and run the [verification commands](#verify-the-installation) inside the VM.
