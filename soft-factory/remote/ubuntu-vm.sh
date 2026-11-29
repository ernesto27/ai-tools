#!/usr/bin/env bash
set -euo pipefail

for program in curl qemu-img qemu-system-x86_64 ssh-keygen cloud-localds; do
  if ! command -v "$program" >/dev/null; then
    printf 'Required command missing: %s\n' "$program" >&2
    exit 1
  fi
done

if [[ ! -r /dev/kvm || ! -w /dev/kvm ]]; then
  printf 'Read and write access to /dev/kvm is required.\n' >&2
  exit 1
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
vm_dir="$HOME/vms/ubuntu-26-cloud"
umask 077
mkdir -p -- "$vm_dir"
cd -- "$vm_dir"

if [[ ! -f disk.qcow2 ]]; then
  image_tmp="$(mktemp .disk.XXXXXX)"
  trap 'rm -f -- "$image_tmp"' EXIT
  curl -fL https://cloud-images.ubuntu.com/releases/resolute/release/ubuntu-26.04-server-cloudimg-amd64.img \
    -o "$image_tmp"
  qemu-img resize -f qcow2 "$image_tmp" 50G
  mv -- "$image_tmp" disk.qcow2
  trap - EXIT
fi

if [[ ! -f vm-key ]]; then
  if [[ -f seed.img ]]; then
    printf 'The existing VM needs its original private key at %s/vm-key.\n' "$vm_dir" >&2
    exit 1
  fi
  ssh-keygen -t ed25519 -f ./vm-key -C ubuntu-26-local
fi

if [[ ! -f seed.img ]]; then
  printf '#cloud-config\nssh_authorized_keys:\n  - %s\n' \
    "$(cat vm-key.pub)" > user-data
  cloud-localds -H ubuntu-26-local seed.img.tmp user-data
  mv -- seed.img.tmp seed.img
fi

printf '\nOnce the VM boots, use a second host terminal:\n'
printf 'scp -i %q -P 2222 %q ubuntu@127.0.0.1:~/\n' "$vm_dir/vm-key" "$script_dir/install.sh"
printf 'ssh -i %q -p 2222 ubuntu@127.0.0.1\n' "$vm_dir/vm-key"
printf '\nInside the VM, run: cloud-init status --wait && bash ~/install.sh\n\n'

exec qemu-system-x86_64 \
  -enable-kvm -cpu host -smp 6 -m 16G \
  -drive file=disk.qcow2,format=qcow2,if=virtio \
  -drive file=seed.img,format=raw,if=virtio,readonly=on \
  -nic user,model=virtio-net-pci,hostfwd=tcp:127.0.0.1:2222-:22 \
  -nographic
