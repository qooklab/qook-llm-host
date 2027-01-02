#!/usr/bin/env bash
# Ubuntu x86-64. No sudo or global changes.
set -euo pipefail
cd "$(dirname "$0")"
[[ $(uname -s) == Linux && $(uname -m) == x86_64 ]] || { echo 'Linux x86-64 required'; exit 1; }
# ALLOW_CHINESE=1 adds developers from China. PLAN_ONLY=1 lists what would be
# downloaded and stops. YES=1 skips the question.
if [[ "${CODER:-0}" == 1 && "${ALLOW_CHINESE:-0}" != 1 ]]; then
 echo 'The coding model (Qwen2.5-Coder, Alibaba) is from China. Add ALLOW_CHINESE=1 to download it.'; exit 1
fi
base=https://github.com/ggml-org/llama.cpp/releases/download/b13863
hf=https://huggingface.co/Qwen
plan=()
# url path sha256 size(bytes, 0 when unknown)
add() { plan+=("$1 $2 $3 $4"); }
fetch() {
 local url="$1" path="$2" sha="$3"
 if [[ -f "$path" ]]; then
   echo "$sha  $path" | sha256sum -c -
   return
 fi
 curl -fL --retry 3 "$url" -o "$path.part"
 echo "$sha  $path.part" | sha256sum -c -
 mv "$path.part" "$path"
}
unpack() {
 local archive="$1" dest="$2" temp bin
 temp=$(mktemp -d .tools/unpack.XXXXXXXX)
 tar -xzf "$archive" -C "$temp"
 bin=$(find "$temp" -type f -name llama-server -print -quit)
 [[ -n "$bin" ]] || { echo 'Missing llama-server'; exit 1; }
 mkdir -p "$dest"
 cp -a "$(dirname "$bin")/." "$dest/"
 chmod +x "$dest/llama-server"
}
listed() {
 local repo rev file size sha
 while read -r repo rev file size sha; do
  [[ "$file" != "$1" ]] || { add "https://huggingface.co/$repo/resolve/$rev/$file" "$2/$file" "$sha" "$size"; return; }
 done < extra-models.txt
 echo "Not in extra-models.txt: $1"; exit 1
}
add "$base/llama-b13863-bin-ubuntu-x64.tar.gz" .tools/linux.tar.gz 5330f6185711aeae82f09421d3ae0577533ca57835291dd3e2167538e1040ad0 0
if [[ "${GPU:-0}" == 1 ]]; then
 add "$base/llama-b13863-bin-ubuntu-vulkan-x64.tar.gz" .tools/vulkan-linux.tar.gz c277a0d74119b86ef8f8202cd59d25513fe700c28af8316ed29c98d900296602 0
fi
installed=$(find models -maxdepth 1 -name '*.gguf' ! -name '*mmproj*' 2>/dev/null | head -n 5 || true)
asked=0
[[ "${LARGE:-0}" != 1 && "${CODER:-0}" != 1 && "${ALL_MODELS:-0}" != 1 ]] || asked=1
if [[ -n "$installed" && $asked == 0 ]]; then
 echo "Using the models already in the models folder: $(echo $installed)"
else
 listed google_gemma-3-1b-it-Q4_K_M.gguf models
fi
[[ "${LARGE:-0}" != 1 || "${ALL_MODELS:-0}" == 1 ]] || listed gemma-3-4b-it-Q4_K_M.gguf models
if [[ "${ALLOW_CHINESE:-0}" == 1 && ( $asked == 1 || -z "$installed" ) ]]; then
 add "$hf/Qwen3-0.6B-GGUF/resolve/23749fefcc72300e3a2ad315e1317431b06b590a/Qwen3-0.6B-Q8_0.gguf" models/Qwen3-0.6B-Q8_0.gguf 9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031 639446688
 if [[ "${LARGE:-0}" == 1 || "${ALL_MODELS:-0}" == 1 ]]; then
  add "$hf/Qwen3-4B-GGUF/resolve/bc640142c66e1fdd12af0bd68f40445458f3869b/Qwen3-4B-Q4_K_M.gguf" models/Qwen3-4B-Q4_K_M.gguf 7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5 2497280256
 fi
 if [[ "${CODER:-0}" == 1 || "${ALL_MODELS:-0}" == 1 ]]; then
  add "$hf/Qwen2.5-Coder-7B-Instruct-GGUF/resolve/13fb94bfda8c8cf22497dc57b78f391a9acb426a/qwen2.5-coder-7b-instruct-q4_k_m.gguf" models/qwen2.5-coder-7b-instruct-q4_k_m.gguf 509287f78cb4d4cf6b3843734733b914b2c158e43e22a7f4bf5e963800894d3c 4683073536
 fi
fi
if [[ "${ALL_MODELS:-0}" == 1 ]]; then
 while read -r repo rev file size sha; do
  [[ "$file" != *.bin ]] || continue
  [[ "${ALLOW_CHINESE:-0}" == 1 ]] || ! grep -qiE 'qwen|deepseek' <<<"$file" || continue
  [[ " ${plan[*]} " == *" models/$file "* ]] || listed "$file" models
 done < extra-models.txt
fi
[[ "${VOICE:-0}" != 1 ]] || listed ggml-small.bin runtime/voice

# Engine, device and disk, then exactly what will be downloaded.
need=0
for entry in "${plan[@]}"; do
 read -r url path sha size <<<"$entry"
 [[ -f "$path" ]] || need=$((need + size))
done
free=$(($(df -Pk . | awk 'NR==2{print $4}') * 1024))
gpu=$(command -v nvidia-smi >/dev/null && nvidia-smi --query-gpu=name --format=csv,noheader 2>/dev/null | head -n 1 || true)
echo "Engine: llama.cpp b13863 (CPU$([[ "${GPU:-0}" != 1 ]] || echo ' and Vulkan'))"
echo "Graphics: ${gpu:-not detected}"
echo "Disk: $((free / 1048576)) MB free, $((need / 1048576)) MB of models to download (engine size not listed)"
for entry in "${plan[@]}"; do
 read -r url path sha size <<<"$entry"
 if [[ -f "$path" ]]; then state='present, will be verified'; elif [[ $size == 0 ]]; then state='size not listed'; else state="$((size / 1048576)) MB"; fi
 host=${url#https://}
 echo "  $path  [$state]  ${host%%/*}"
done
[[ "${PLAN_ONLY:-0}" != 1 ]] || exit 0
# Archives are unpacked too, so leave room beyond the downloads.
[[ $need == 0 || $free -ge $((need + 1073741824)) ]] || { echo 'Not enough free disk space.'; exit 1; }
if [[ "${YES:-0}" != 1 && -t 0 ]]; then
 read -r -p 'Download these files? (y/N) ' answer
 [[ "$answer" == [yY]* ]] || { echo 'Nothing was downloaded.'; exit 1; }
fi
mkdir -p .tools models runtime/linux
[[ "${VOICE:-0}" != 1 ]] || mkdir -p runtime/voice
for entry in "${plan[@]}"; do
 read -r url path sha size <<<"$entry"
 fetch "$url" "$path" "$sha"
done
unpack .tools/linux.tar.gz runtime/linux
[[ "${GPU:-0}" != 1 ]] || unpack .tools/vulkan-linux.tar.gz runtime/linux/vulkan
LD_LIBRARY_PATH="$PWD/runtime/linux" runtime/linux/llama-server --version || {
 echo 'Check ldd and install missing runtime libraries (Ubuntu: libgomp1).'
 exit 1
}
if [[ "${PREBUILT:-0}" == 1 ]]; then
 chmod +x ./qook-llm-host
else
 go test ./...
 go build -o qook-llm-host .
fi
echo 'Start: ./qook-llm-host   then type your first question in the page that opens.'
