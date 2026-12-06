#!/usr/bin/env bash
# Compares two hosts of the landing page, path by path: status, Location, the headers that matter
# and, for pages and files, the body. The Worker (cloudflare/) must answer like Vercel
# (site/vercel.json).
#
#   scripts/site-compare.sh <reference> <candidate>
#   scripts/site-compare.sh https://whatsapp-mcp-site.vercel.app https://whatsappmcp.com.br
#
# The reference is the Vercel address (the project's .vercel.app one: the old
# whatsapp-mcp.brorlandi.xyz is now just a redirect to the new domain). HSTS is left out, since
# Vercel sends a different one on .vercel.app than on a custom domain. With the new domain as the candidate it also checks that
# www sends to the apex, keeping the path.
set -uo pipefail

ref=${1:?reference base URL (Vercel)}
cand=${2:?candidate base URL (Cloudflare)}
ref=${ref%/}
cand=${cand%/}
site_dir=$(cd "$(dirname "$0")/../site" && pwd)

paths=(
  / /index /index.html
  /download /download/ /download/index.html /download/index /download.html "/download/?a=1"
  /changelog /changelog/
  /servidor /servidor/ /en /en/ /es /es/ /en/download
  /ajuda /ajuda/atualizar /ajuda/conectar-claude/ /ajuda/transcricao
  /ferramentas /receitas
  /assets /assets/ /assets/site.css /assets/site.js /assets/logo.svg /assets/og.png
  /favicon.svg /robots.txt /sitemap.xml
  /vercel.json /nao-existe /assets/nao-existe.css
)
# Every page in site/, as its clean address.
while IFS= read -r f; do
  p=${f#"$site_dir"}
  p=${p%/index.html}
  p=${p%.html}
  paths+=("${p:-/}")
done < <(find "$site_dir" -name '*.html' | sort)

fails=0
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# status|location|cache-control|content-type|body sha256 (on 2xx)
probe() {
  local url=$1 extra=${2:-} h="$tmp/h" b="$tmp/b"
  # shellcheck disable=SC2086
  curl -s -o "$b" -D "$h" $extra "$url" || true
  local status loc cc ct sum=""
  status=$(awk 'toupper($1) ~ /^HTTP/ {s=$2} END {print s}' "$h")
  hdr() { grep -i "^$1:" "$h" | tail -1 | cut -d' ' -f2- | tr -d '\r'; }
  loc=$(hdr location)
  cc=$(hdr cache-control)
  ct=$(hdr content-type)
  case $status in 2*) sum=$(shasum -a 256 "$b" | cut -c1-16) ;; esac
  [[ -n $extra ]] && sum="$sum $(hdr content-range)"
  echo "$status|$loc|$cc|$ct|$sum"
}

compare() {
  local label=$1 a=$2 b=$3
  if [[ $a == "$b" ]]; then
    echo "ok   $label  ${a%%|*}"
  else
    echo "DIFF $label"
    echo "     ref:  $a"
    echo "     cand: $b"
    fails=$((fails + 1))
  fi
}

for p in $(printf '%s\n' "${paths[@]}" | awk '!seen[$0]++'); do
  compare "$p" "$(probe "$ref$p")" "$(probe "$cand$p")"
done

# A video asked in parts, as browsers do.
v=/assets/video/como-funciona.mp4
compare "$v (range)" "$(probe "$ref$v" "-H Range:bytes=0-99")" "$(probe "$cand$v" "-H Range:bytes=0-99")"

# http:// goes to https:// on the same host and path.
rh=${ref#https://}
ch=${cand#https://}
a=$(probe "http://$rh/download")
b=$(probe "http://$ch/download")
compare "http:// redirect" "${a//$rh/HOST}" "${b//$ch/HOST}"

# A second visit is answered with a 304 from the validator of the first. Cloudflare drops the
# ETag of HTML, so pages carry a Last-Modified there; files keep their ETag on both.
revalidates() {
  local url=$1 v
  v=$(curl -s -o /dev/null -D - "$url" | grep -i '^etag:' | cut -d' ' -f2- | tr -d '\r')
  if [[ -n $v ]]; then
    curl -s -o /dev/null -w '%{http_code}' -H "If-None-Match: $v" "$url"
    return
  fi
  v=$(curl -s -o /dev/null -D - "$url" | grep -i '^last-modified:' | cut -d' ' -f2- | tr -d '\r')
  if [[ -n $v ]]; then
    curl -s -o /dev/null -w '%{http_code}' -H "If-Modified-Since: $v" "$url"
    return
  fi
  echo "no validator"
}
for p in / /download /assets/site.css /assets/og.png; do
  compare "$p (revalidation)" "$(revalidates "$ref$p")" "$(revalidates "$cand$p")"
done

if [[ $ch == whatsappmcp.com.br ]]; then
  for p in / /download "/ajuda/atualizar?x=1"; do
    got=$(probe "https://www.$ch$p" | cut -d'|' -f1,2)
    compare "www$p" "308|https://$ch$p" "$got"
  done
fi

echo
if ((fails)); then
  echo "$fails difference(s)"
  exit 1
fi
echo "all the same"
