#!/usr/bin/env bash
# 校验 fnpack 签名的 .fpk：
#   1. META-INF/checksums.json 覆盖包内除 META-INF 外的全部文件，且哈希一致
#   2. signature.json 记录的证书指纹与包内 developer.crt 一致（可用 EXPECT_CERT_SHA256 要求是指定的证书）
#   3. 用证书公钥验证 RSA-SHA256 签名
#
# 用法：scripts/verify-signature.sh 包.fpk [...]
# 签名格式来自对 fnpack 产物的分析（官方没有公开文档），fnpack 升级后若格式变化需要同步修改。
set -euo pipefail

verify() {
  local fpk w
  fpk=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
  w=$(mktemp -d)
  trap 'rm -rf "$w"' RETURN
  tar -xzf "$fpk" -C "$w"
  (
    cd "$w"
    [[ -f META-INF/signature.json && -f META-INF/checksums.json && -f META-INF/developer.crt ]] \
      || { echo "$fpk：没有签名" >&2; exit 1; }
    python3 -I - <<'PY'
import hashlib, json, os, sys
c = json.load(open("META-INF/checksums.json"))
listed = {f["path"]: f["sha256"] for f in c["files"]}
actual = set()
for root, _, files in os.walk("."):
    for n in files:
        p = os.path.relpath(os.path.join(root, n), ".")
        if not p.startswith("META-INF/"):
            actual.add(p)
bad = [p for p, h in listed.items() if p not in actual or hashlib.sha256(open(p, "rb").read()).hexdigest() != h]
missing = sorted(actual - set(listed))
if bad or missing:
    sys.exit(f"文件哈希不符：{bad}，未签名的文件：{missing}")
s = json.load(open("META-INF/signature.json"))
if s.get("algorithm") != "RSA-SHA256":
    sys.exit(f"未知的签名算法：{s.get('algorithm')}")
open("cert.fp", "w").write(s["certificate_sha256"])
import base64
open("sig.bin", "wb").write(base64.b64decode(s["signature"]))
PY
    fp=$(openssl x509 -in META-INF/developer.crt -outform DER | openssl dgst -sha256 -r | cut -d' ' -f1)
    [[ "$fp" == "$(cat cert.fp)" ]] || { echo "签名记录的证书指纹与包内证书不一致" >&2; exit 1; }
    if [[ -n "${EXPECT_CERT_SHA256:-}" && "$fp" != "$(echo "$EXPECT_CERT_SHA256" | tr "A-F" "a-f" | tr -d ":")" ]]; then
      echo "签名证书不是预期的开发者证书：$fp" >&2
      exit 1
    fi
    { printf 'FNPACK-SIGNATURE-V1\n%s\n' "$fp"; cat META-INF/checksums.json; } > signed.bin
    openssl x509 -in META-INF/developer.crt -noout -pubkey > pub.pem
    openssl dgst -sha256 -verify pub.pem -signature sig.bin signed.bin >/dev/null \
      || { echo "签名验证失败" >&2; exit 1; }
    echo "$(basename "$fpk")：签名有效，证书 $(openssl x509 -in META-INF/developer.crt -noout -subject | sed 's/^subject= *//')"
  )
}

[[ $# -gt 0 ]] || { echo "用法：$0 包.fpk [...]" >&2; exit 2; }
for f in "$@"; do
  verify "$f"
done
