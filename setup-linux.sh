#!/usr/bin/env bash
# Ubuntu x86-64. No sudo or global changes.
set -euo pipefail
cd "$(dirname "$0")"
[[ $(uname -s) == Linux && $(uname -m) == x86_64 ]] || { echo 'Linux x86-64 required'; exit 1; }
mkdir -p .tools models runtime/linux
base=https://github.com/ggml-org/llama.cpp/releases/download/b13863
hf=https://huggingface.co/Qwen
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
fetch "$base/llama-b13863-bin-ubuntu-x64.tar.gz" .tools/linux.tar.gz 5330f6185711aeae82f09421d3ae0577533ca57835291dd3e2167538e1040ad0
unpack .tools/linux.tar.gz runtime/linux
if [[ "${GPU:-0}" == 1 ]]; then
 fetch "$base/llama-b13863-bin-ubuntu-vulkan-x64.tar.gz" .tools/vulkan-linux.tar.gz c277a0d74119b86ef8f8202cd59d25513fe700c28af8316ed29c98d900296602
 unpack .tools/vulkan-linux.tar.gz runtime/linux/vulkan
fi
fetch "$hf/Qwen3-0.6B-GGUF/resolve/23749fefcc72300e3a2ad315e1317431b06b590a/Qwen3-0.6B-Q8_0.gguf" models/Qwen3-0.6B-Q8_0.gguf 9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031
if [[ "${LARGE:-0}" == 1 || "${ALL_MODELS:-0}" == 1 ]]; then
 fetch "$hf/Qwen3-4B-GGUF/resolve/bc640142c66e1fdd12af0bd68f40445458f3869b/Qwen3-4B-Q4_K_M.gguf" models/Qwen3-4B-Q4_K_M.gguf 7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5
fi
if [[ "${CODER:-0}" == 1 || "${ALL_MODELS:-0}" == 1 ]]; then
 fetch "https://huggingface.co/Qwen/Qwen2.5-Coder-7B-Instruct-GGUF/resolve/13fb94bfda8c8cf22497dc57b78f391a9acb426a/qwen2.5-coder-7b-instruct-q4_k_m.gguf" models/qwen2.5-coder-7b-instruct-q4_k_m.gguf 509287f78cb4d4cf6b3843734733b914b2c158e43e22a7f4bf5e963800894d3c
fi
if [[ "${ALL_MODELS:-0}" == 1 || "${VOICE:-0}" == 1 ]]; then
 mkdir -p runtime/voice
 while read -r repo rev file size sha; do
  if [[ "$file" == *.bin ]]; then
   [[ "${VOICE:-0}" == 1 ]] || continue
   dest="runtime/voice/$file"
  else
   [[ "${ALL_MODELS:-0}" == 1 ]] || continue
   dest="models/$file"
  fi
  fetch "https://huggingface.co/$repo/resolve/$rev/$file" "$dest" "$sha"
 done < extra-models.txt
fi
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
echo 'Start: ./qook-llm-host'
