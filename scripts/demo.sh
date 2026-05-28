#!/usr/bin/env bash
# Scripted walkthrough of the chat + observability API.
# Requires the stack running (`make up`) plus curl + python3.
set -euo pipefail
BASE="${CHAT_BASE:-http://localhost:8080}"

say() { printf "\n\033[36m== %s ==\033[0m\n" "$1"; }

say "providers"
curl -s "$BASE/v1/providers" | python3 -m json.tool

say "create conversation"
CID=$(curl -s -X POST "$BASE/v1/conversations" -H 'Content-Type: application/json' -d '{}' \
  | python3 -c "import sys,json;print(json.load(sys.stdin)['conversation']['id'])")
echo "conversation = $CID"

say "send (non-streaming)"
curl -s -X POST "$BASE/v1/conversations/$CID/messages" -H 'Content-Type: application/json' \
  -d '{"content":"What is the capital of France? One word."}' | python3 -m json.tool

say "stream (SSE — multi-turn, 'its' resolves from context)"
curl -sN -X POST "$BASE/v1/conversations/$CID/stream" -H 'Content-Type: application/json' \
  -d '{"content":"And roughly its population? One sentence."}'
echo

say "conversation history"
curl -s "$BASE/v1/conversations/$CID" | python3 -m json.tool

say "done — check Grafana (http://localhost:3001) and obs.inference_logs"
