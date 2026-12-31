#!/usr/bin/env bash
# Verify a release asset set: exactly the expected files, matching SHA256SUMS,
# static ELF binaries for the right architecture, each stamped with VERSION.
#
# DIR is either a GoReleaser dist/ directory (assets are resolved through
# artifacts.json) or a directory of downloaded release assets.
# VERSION defaults to dist/metadata.json's version for GoReleaser output.
#
# Usage: check-release-assets.sh DIR [VERSION]
set -euo pipefail

dir="${1:?usage: check-release-assets.sh DIR [VERSION]}"
version="${2:-}"
project="qemu-guest-kragent"
declare -A elf_arch=(
  [amd64]="x86-64"
  [arm64]="ARM aarch64"
  [arm]="ARM, EABI5"
)

fail() {
  echo "release assets: $*" >&2
  exit 1
}

assets="${dir}"
if [[ -f "${dir}/artifacts.json" ]]; then
  assets="$(mktemp -d)"
  trap 'rm -rf "${assets}"' EXIT
  # Uploadable artifacts under their release names.
  while IFS=$'\t' read -r name path; do
    cp "${path}" "${assets}/${name}"
  done < <(jq -r --arg p "${project}_" '.[]
    | select((.type == "Binary" and (.name | startswith($p))) or .type == "SBOM" or .type == "Checksum")
    | [.name, .path] | @tsv' "${dir}/artifacts.json")
  [[ -n "${version}" ]] || version="$(jq -r .version "${dir}/metadata.json")"
fi

expected=(SHA256SUMS)
for arch in "${!elf_arch[@]}"; do
  expected+=("${project}_linux_${arch}" "${project}_linux_${arch}.spdx.json")
done
mapfile -t want < <(printf '%s\n' "${expected[@]}" | sort)
mapfile -t have < <(find "${assets}" -maxdepth 1 -type f -printf '%f\n' | sort)
if [[ "${want[*]}" != "${have[*]}" ]]; then
  diff <(printf '%s\n' "${want[@]}") <(printf '%s\n' "${have[@]}") >&2 || true
  fail "asset set differs from expected (< missing, > unexpected)"
fi

(cd "${assets}" && sha256sum --check --strict --quiet SHA256SUMS) ||
  fail "SHA256SUMS does not match"
[[ "$(wc -l < "${assets}/SHA256SUMS")" -eq $((${#expected[@]} - 1)) ]] ||
  fail "SHA256SUMS does not cover every asset"

for arch in "${!elf_arch[@]}"; do
  bin="${assets}/${project}_linux_${arch}"
  info="$(file -b "${bin}")"
  [[ "${info}" == *"statically linked"* && "${info}" == *"${elf_arch[${arch}]}"* ]] ||
    fail "${bin##*/} is not a static ${elf_arch[${arch}]} ELF: ${info}"
  if [[ -n "${version}" ]]; then
    grep -aqF -- "${version}" "${bin}" || fail "${bin##*/} is not stamped with ${version}"
  fi
  jq -e '.packages | length > 0' "${bin}.spdx.json" >/dev/null ||
    fail "${bin##*/}.spdx.json lists no packages"
done

echo "release assets: ${#expected[@]} assets OK${version:+ (version ${version})}"
