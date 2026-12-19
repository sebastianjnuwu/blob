#!/bin/sh
# Signed download/view URLs: POST /blob/:id/sign.
# Usage: ./sign.sh <id> <expires_hours> [max_downloads] [grant_id]
set -eu
: "${BLOB_URL:?set BLOB_URL}"; : "${BLOB_API_KEY:?set BLOB_API_KEY}"
ID="${1:?usage: sign.sh <id> <expires_hours> [max_downloads] [grant_id]}"
EXPIRES_HOURS="${2:?usage: sign.sh <id> <expires_hours> [max_downloads] [grant_id]}"
if [ "$#" -ne 2 ] && [ "$#" -ne 4 ]; then
  echo "usage: sign.sh <id> <expires_hours> [max_downloads] [grant_id]" >&2
  exit 2
fi
if [ "$#" -eq 4 ]; then
  MAX_DOWNLOADS="${3:?usage: sign.sh <id> <expires_hours> [max_downloads] [grant_id]}"
  GRANT_ID="${4:?usage: sign.sh <id> <expires_hours> [max_downloads] [grant_id]}"
  BODY=$(printf '{"expires_hours":%s,"max_downloads":%s,"grant_id":"%s"}' "$EXPIRES_HOURS" "$MAX_DOWNLOADS" "$GRANT_ID")
else
  BODY=$(printf '{"expires_hours":%s}' "$EXPIRES_HOURS")
fi
curl -s -X POST "$BLOB_URL/blob/$ID/sign" \
  -H "Authorization: Bearer $BLOB_API_KEY" \
  -H "Content-Type: application/json" \
  -d "$BODY" > /tmp/out.txt
cat /tmp/out.txt | jq . 2>/dev/null || cat /tmp/out.txt
