#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '用法  bash %s [网站域名或网址]\n\n' "${0##*/}"
  cat <<'EOF'
在要检查的终端或容器里运行。省略网站时，访问 speed.cloudflare.com。
要对比 TUN 开启前后的出口，在同一终端分别运行一次，比较公网 IPv4。
指定网站时，请选提供 /cdn-cgi/trace 的 HTTPS 网站。
EOF
}

if [[ ${1:-} == -h || ${1:-} == --help ]]; then
  usage
  exit 0
fi

host=${1:-speed.cloudflare.com}
case "$host" in
  http://*|https://*) host=${host#*://} ;;
esac
host=${host%%[/?#]*}
if (( $# > 1 )) || [[ ! $host =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*\.[a-zA-Z0-9][a-zA-Z0-9.-]*$ ]]; then
  usage >&2
  exit 2
fi

if ! command -v curl >/dev/null 2>&1; then
  printf '当前环境缺少 curl。在 Debian 容器中可用 apt install curl 安装。\n' >&2
  exit 1
fi

# 使用系统当前的路由，包括 Mihomo TUN 的透明转发。
trace=$(curl -q --ipv4 --noproxy '*' --fail --silent \
  --max-time 10 "https://$host/cdn-cgi/trace") || {
  status=$?
  case "$status" in
    6) message='域名解析失败，请检查当前容器或终端的 DNS。' ;;
    22) message='网站返回 HTTP 错误，请确认它提供 /cdn-cgi/trace。' ;;
    28) message='请求超时，请检查网络和 Mihomo 连接。' ;;
    *) message="无法访问查询页面（curl 错误 ${status}）。" ;;
  esac
  printf '查询 %s 失败。%s\n' "$host" "$message" >&2
  exit "$status"
}

ip=$(awk -F= '$1 == "ip" { sub(/\r$/, "", $2); print $2; exit }' <<< "$trace")

if [[ ! $ip =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]]; then
  printf '%s 响应了请求，但没有返回公网 IPv4。\n' "$host" >&2
  exit 1
fi

printf '测试网站  https://%s\n公网 IPv4  %s\n' "$host" "$ip"
