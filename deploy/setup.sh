#!/usr/bin/env bash
set -euo pipefail
set +x
umask 077
cd -- "$(dirname -- "$0")"
die() { printf '%s\n' "$*" >&2; exit 1; }
[[ $(uname -sm) == 'Linux x86_64' ]] || die '需要 Linux AMD64。'
[[ ! -e .env && ! -L .env ]] || die '已有 .env，未覆盖。更新程序请运行 docker compose up -d --build --force-recreate。'
case ${1:-} in
    '') docker compose version >/dev/null ;;
    --native) ;;
    *) die '用法 bash setup.sh [--native]' ;;
esac
chmod 755 acm

origin=''
db='acm'
role='acm_app'
if [[ -z $origin ]]; then
    read -rp 'HTTPS 域名（不带路径） ' domain
    [[ $domain =~ ^[a-zA-Z0-9.-]+$ ]] || die '域名无效。'
    origin="https://$domain"
fi
printf '%s\n' "站点 $origin" '反向代理 127.0.0.1:8081' "数据库 127.0.0.1:5432/$db"
read -rp '后台管理员账号 [admin] ' admin
admin=${admin:-admin}
[[ $admin =~ ^[A-Za-z0-9_.@-]{1,128}$ ]] || die '账号可使用字母、数字、下划线、连字符、点和 @。'
IFS= read -rsp "数据库用户 $role 的密码 " password
printf '\n'
[[ -n $password ]] || die '数据库密码不能为空。'
encode() {
    local LC_ALL=C i char
    for ((i=0;i<${#1};i++)); do
        char=${1:i:1}
        case $char in
            [a-zA-Z0-9.~_-]) printf '%s' "$char" ;;
            *) printf '%%%02X' "'$char" ;;
        esac
    done
}
encoded=$(encode "$password")
unset password
hash=$(./acm hash-password)
[[ $hash == ACM_ADMIN_PASSWORD_HASH=* ]] || die '未能设置管理员口令。'
tmp=$(mktemp ./.env.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
{
    printf 'ACM_ADMIN_USER=%s\n%s\n' "$admin" "$hash"
    printf "ACM_DATABASE_URL='postgresql://%s:%s@127.0.0.1:5432/%s?sslmode=disable'\n" "$role" "$encoded" "$db"
    printf 'ACM_ORIGIN=%s\nACM_PROXY_IP=127.0.0.1\n' "$origin"
    printf 'ACM_KEY_FILE=keys/master.key\n'
} > "$tmp"
unset encoded hash
if [[ ${1:-} == --native ]]; then
    ln "$tmp" .env
    printf '已生成 .env，在此目录运行 ./acm 启动。\n'
    exit 0
fi
chgrp 10001 "$tmp"
chmod 640 "$tmp"
ln "$tmp" .env
docker compose config --quiet
docker compose up -d --build
docker compose logs --tail 5 acm
printf '后台 %s/admin\n' "$origin"
