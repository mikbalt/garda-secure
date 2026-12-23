#!/bin/sh
# One-command install of GARDA on an Ubuntu 24.04 server (TAQ-35, D-096, D-197;
# docs/ops/install.md). The vendor engineer runs it; every value comes from a
# flag or a GARDA_* variable, secrets only from files:
#   REF=<release tag or commit id>
#   curl -fsSL "https://raw.githubusercontent.com/mikbalt/garda-secure/$REF/install.sh" \
#     | sudo GARDA_HOST=patrol.example.co.id GARDA_OWNER_EMAIL=owner@example.co.id \
#       sh -s -- --ref "$REF" --ghcr-token-file /root/ghcr-token
# It checks the server (including public DNS), installs what is missing
# (Docker, make, jq, ...), clones the repository, writes infra/.env, gets the
# Let's Encrypt certificate (before anything listens on port 80), starts the
# stack, waits for health and creates the owner's account. Safe to run again:
# every step checks the real artifact first (.env, certificate, account), so a
# re-run resumes; the source tree is never updated (upgrades:
# docs/ops/releases.md). It prints no secrets except the owner's temporary
# password, and that only to a terminal.
# Exit codes: 0 installed; 1 failed, run again to resume; 2 refused (usage,
# host checks, DNS mismatch). Messages are in Bahasa Indonesia.
set -eu

REPO_URL=https://github.com/mikbalt/garda-secure.git
DEFAULT_DIR=/opt/securepatrol
# Host ports of the compose files (checked by infra/scripts/test-install.sh).
PUBLIC_PORTS="80 443 9443"
LOCAL_PORTS="5432 6379 9000 9001 8081 9090 9093 3001"

usage() {
  cat <<EOF
Pemakaian: sudo GARDA_HOST=<nama-dns> GARDA_OWNER_EMAIL=<e-mail> sh install.sh [opsi]
Setiap opsi juga bisa diberikan lewat variabel GARDA_* (dalam kurung).
Rahasia hanya dibaca dari file, tidak pernah dari nilai opsi.
  --host NAMA             nama DNS publik server ini; record A-nya harus mengarah
                          ke IP publik server ini (GARDA_HOST; wajib saat pertama)
  --owner-email E-MAIL    e-mail pemilik, untuk akun admin-nya (GARDA_OWNER_EMAIL;
                          wajib saat pertama)
  --owner-name NAMA       nama tampilan pemilik (GARDA_OWNER_NAME; bawaan Pemilik)
  --owner-password-file F kata sandi sementara pemilik (GARDA_OWNER_PASSWORD_FILE;
                          bawaan: dibuat acak)
  --acme-email E-MAIL     e-mail untuk Let's Encrypt (GARDA_ACME_EMAIL; bawaan:
                          e-mail pemilik)
  --smtp-host H, --smtp-port P, --smtp-user U, --smtp-from F,
  --smtp-password-file F  pengiriman e-mail (GARDA_SMTP_*; bawaan kosong: tanpa e-mail)
  --ghcr-token-file F     PAT GHCR read:packages milik pelanggan (GARDA_GHCR_TOKEN_FILE;
                          wajib saat pertama tanpa terminal; D-117)
  --ghcr-token T          sama, sebagai nilai (ikut tercatat di daftar proses)
  --offsite DIR           disk kedua atau NAS untuk cadangan off-site
                          (bawaan /mnt/securepatrol-offsite)
  --dir DIR               lokasi instalasi (bawaan $DEFAULT_DIR)
  --repo URL              repositori yang di-clone (bawaan $REPO_URL)
  --ref REF               tag rilis atau commit (bawaan: ujung branch utama; saat
                          dijalankan ulang harus sama dengan yang terpasang)
  --subnet CIDR           jaringan Docker stack, bila 172.28.0.0/24 sudah dipakai
  --check                 hanya memeriksa server; tidak mengubah apa pun
Nilai yang hanya untuk instalasi pertama diabaikan (dengan peringatan) saat
dijalankan ulang. Kode keluar: 0 terpasang, 1 gagal (jalankan lagi untuk
melanjutkan), 2 ditolak (opsi, pemeriksaan server, DNS).
EOF
}

info() { echo "==> $*"; }
fail() { echo "GAGAL:  $*"; fails=$((fails + 1)); }
warn() { echo "PERINGATAN: $*"; }
ok()   { echo "ok:     $*"; }
die()  { echo "KESALAHAN: $*" >&2; exit 2; }

# step DESCRIPTION COMMAND... — run it, or explain where we stopped
step() {
  what=$1
  shift
  info "$what"
  "$@" || failed "$what"
}

failed() {
  cat >&2 <<EOF

GAGAL di langkah: $1
  Pesan di atas menjelaskan sebabnya. Tidak ada yang dihapus. Perbaiki
  penyebabnya lalu jalankan perintah yang sama lagi; aman dijalankan ulang.
EOF
  if [ -f "$envfile" ] && is_garda "$root"; then
    cat >&2 <<EOF
    status stack:          cd $root/infra && sudo docker compose ps -a
    log satu layanan:      sudo docker compose logs --tail=100 <layanan>
    masalah yang dikenal:  docs/ops/troubleshooting.md
EOF
  fi
  exit 1
}

# env_value KEY — a plain value from infra/.env ("" if there is none)
env_value() {
  [ -f "$envfile" ] || return 0
  sed -n "s/^$1=//p" "$envfile" | head -n 1 | tr -d '\r'
}

is_ip_like() { case $1 in *[!0-9.]*) return 1 ;; esac; }

# The rules of infra/scripts/lib.sh, needed here before there is a checkout.
is_ipv4() {
  printf '%s' "$1" | grep -Eq '^((25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])\.){3}(25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])$'
}
is_hostname() {
  printf '%s' "$1" | grep -Eq '^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$' \
    && [ "${#1}" -le 253 ]
}
is_email() {
  printf '%s' "$1" | grep -Eq '^[A-Za-z0-9._%+-]+@([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,}$' \
    && [ "${#1}" -le 254 ]
}
has_cntrl() { case $1 in *[[:cntrl:]]*) return 0 ;; esac; return 1; }
# One line without a single quote: it is written single-quoted to .env.
is_plain_line() { case $1 in *"'"*) return 1 ;; esac; ! has_cntrl "$1"; }

# Only a GARDA tree is ever run as root; "infra/Makefile" alone is common.
is_garda() {
  [ -f "$1/infra/scripts/gen-env.sh" ] && grep -q '^# GARDA operations shortcuts' "$1/infra/Makefile" 2>/dev/null
}

# A directory holding nothing but a restored infra/.env.
env_only() {
  [ "$(ls -A "$1" 2>/dev/null)" = infra ] && [ "$(ls -A "$1/infra" 2>/dev/null)" = .env ]
}

# secret_of FILE — the one line of a secret file (no trailing newline / CR)
secret_of() { head -n 1 "$1" | tr -d '\r\n'; }

# ── host checks: report every problem, change nothing ───────────────────────

check_os() {
  [ -r "$os_release" ] || { fail "$os_release tidak bisa dibaca: installer ini butuh Ubuntu"; return; }
  os_id=$(sed -n 's/^ID=//p' "$os_release" | tr -d '"')
  os_version=$(sed -n 's/^VERSION_ID=//p' "$os_release" | tr -d '"')
  codename=$(sed -n 's/^VERSION_CODENAME=//p' "$os_release" | tr -d '"')
  if [ "$os_id" != ubuntu ]; then
    fail "installer ini butuh Ubuntu (ditemukan: ${os_id:-tidak diketahui}). Di Linux lain ikuti docs/ops/install.md secara manual."
  elif [ "$os_version" != 24.04 ]; then
    warn "Ubuntu $os_version: installer hanya diuji di 24.04"
  else
    ok "Ubuntu $os_version"
  fi
  arch=$(uname -m)
  case $arch in
    x86_64) ;;
    aarch64|arm64) warn "CPU $arch: installer hanya diuji di x86_64" ;;
    *) fail "CPU $arch tidak didukung (butuh 64-bit x86_64 atau arm64)" ;;
  esac
}

check_address() {
  installed_host=$(env_value SERVER_HOST)
  if [ -n "$installed_host" ]; then
    if [ -n "$host" ] && [ "$host" != "$installed_host" ]; then
      fail "server ini terpasang sebagai $installed_host (SERVER_HOST di $envfile), bukan $host. Mengganti alamat: docs/ops/install.md \"Satu alamat\"."
    fi
    host=$installed_host
  fi
  if [ -z "$host" ]; then
    fail "--host wajib diisi (atau GARDA_HOST): nama DNS publik server ini, mis. patrol.perusahaan.co.id, dengan record A ke IP publik server ini"
    return
  fi
  if is_ip_like "$host"; then
    fail "--host harus nama DNS publik, bukan alamat IP: $host (Let's Encrypt hanya menerbitkan sertifikat untuk nama DNS)"
    return
  fi
  if ! is_hostname "$host"; then
    fail "--host harus nama DNS publik tanpa https://, port, path, atau titik di akhir: $host"
    return
  fi
  case $host in
    localhost|*.localhost|*.local|*.lan|*.internal) local_name=1 ;;
    *.*) local_name=0 ;;
    *) local_name=1 ;;
  esac
  if [ "$local_name" = 1 ]; then
    fail "--host $host adalah nama jaringan lokal (localhost, .local, .lan, .internal, atau tanpa domain): Let's Encrypt butuh nama DNS publik"
    return
  fi
  check_dns
}

# D-197: the A record of --host in public DNS must be this server's public IP.
# Both come from Cloudflare (1.1.1.1) over HTTPS: the trace endpoint and DoH.
check_dns() {
  command -v curl >/dev/null 2>&1 || { fail "curl tidak ada: pasang dulu (sudo apt-get install curl), lalu jalankan lagi"; return; }
  public_ip=$(curl -4 -fsS --max-time 10 https://1.1.1.1/cdn-cgi/trace 2>/dev/null | sed -n 's/^ip=//p' | head -n 1)
  if ! is_ipv4 "$public_ip"; then
    public_ip=''
    fail "IP publik server ini tidak bisa diketahui (https://1.1.1.1 tidak terjangkau): periksa DNS, proxy dan firewall keluar"
    return
  fi
  dns_ips=$(curl -fsS --max-time 10 -H 'accept: application/dns-json' "https://1.1.1.1/dns-query?name=$host&type=A" 2>/dev/null \
    | tr '{' '\n' | sed -n 's/.*"type":1,.*"data":"\([0-9.]*\)".*/\1/p' | tr '\n' ' ')
  dns_ips=${dns_ips% }
  if [ -z "$dns_ips" ]; then
    fail "DNS publik belum punya record A untuk $host. Arahkan record A ke $public_ip (IP publik server ini), tunggu sampai berlaku, lalu jalankan lagi."
    return
  fi
  case " $dns_ips " in
    *" $public_ip "*) ok "DNS publik: $host -> $public_ip (IP publik server ini)" ;;
    *) fail "di DNS publik $host mengarah ke $dns_ips, tetapi IP publik server ini $public_ip. Ubah record A $host ke $public_ip, tunggu sampai berlaku, lalu jalankan lagi." ;;
  esac
}

# check_secret_file FLAG FILE — readable, one non-empty line
check_secret_file() {
  if [ ! -r "$2" ] || [ ! -f "$2" ]; then
    fail "$1: file $2 tidak ada atau tidak bisa dibaca"
    return 1
  fi
  if [ "$(wc -l < "$2" | tr -d ' ')" -gt 1 ] || [ -z "$(secret_of "$2")" ]; then
    fail "$1: file $2 harus berisi tepat satu baris"
    return 1
  fi
}

# D-197: values from flags or GARDA_*; first-run values are required up front.
check_inputs() {
  if [ -f "$envfile" ]; then
    for v in "--owner-email:$owner_email" "--owner-name:$owner_name" "--owner-password-file:$owner_password_file" \
             "--acme-email:$acme_email" "--smtp-host:$smtp_host" "--smtp-port:$smtp_port" "--smtp-user:$smtp_user" \
             "--smtp-from:$smtp_from" "--smtp-password-file:$smtp_password_file" "--ghcr-token-file:$ghcr_token_file"; do
      [ -z "${v#*:}" ] || warn "${v%%:*} hanya dipakai pada instalasi pertama: diabaikan (nilai yang berlaku ada di $envfile)"
    done
    [ -z "$offsite" ] || warn "--offsite diabaikan: ubah OFFSITE_BACKUP_REPO di $envfile"
    [ -z "$subnet" ] || warn "--subnet diabaikan: ubah SP_DOCKER_SUBNET di $envfile"
    [ -z "$ghcr_token" ] || warn "--ghcr-token diabaikan: rotasi lewat UI web (Pengaturan -> Status sistem, D-117)"
    return 0
  fi
  if [ "$check_only" = 0 ]; then
    [ -n "$owner_email" ] || fail "--owner-email wajib pada instalasi pertama (atau GARDA_OWNER_EMAIL): e-mail pemilik, untuk akun admin-nya"
    # Interactive = the controlling terminal is writable; create_env prompts then.
    if [ -z "$ghcr_token$ghcr_token_file" ] && ! ( : > /dev/tty ) 2>/dev/null; then
      fail "--ghcr-token-file (atau GARDA_GHCR_TOKEN_FILE) wajib pada instalasi pertama tanpa terminal: PAT GHCR read:packages milik pelanggan (D-117)"
    fi
  fi
  [ -z "$owner_email" ] || is_email "$owner_email" || fail "--owner-email bukan alamat e-mail yang valid: $owner_email"
  [ -z "$acme_email" ] || is_email "$acme_email" || fail "--acme-email bukan alamat e-mail yang valid: $acme_email"
  if [ -n "$owner_name" ] && { has_cntrl "$owner_name" || [ "${#owner_name}" -gt 100 ]; }; then
    fail "--owner-name harus satu baris, paling panjang 100 karakter"
  fi
  if [ -n "$owner_password_file" ] && check_secret_file --owner-password-file "$owner_password_file"; then
    pw=$(secret_of "$owner_password_file")
    # The realm's password policy (realm-template.json); never echo the value.
    case $pw in *[A-Z]*) upper=1 ;; *) upper=0 ;; esac
    case $pw in *[0-9]*) digit=1 ;; *) digit=0 ;; esac
    if [ "${#pw}" -lt 10 ] || [ "$upper" = 0 ] || [ "$digit" = 0 ] || [ "$pw" = "$owner_email" ] || has_cntrl "$pw"; then
      fail "--owner-password-file: kata sandi harus minimal 10 karakter, dengan huruf besar dan angka, dan bukan e-mail pemilik"
    fi
    pw=''
  fi
  if [ -n "$smtp_host" ] && ! { is_hostname "$smtp_host" || is_ipv4 "$smtp_host"; }; then
    fail "--smtp-host harus nama host atau alamat IPv4: $smtp_host"
  fi
  if [ -n "$smtp_port" ]; then
    case $smtp_port in
      *[!0-9]*|'') fail "--smtp-port harus angka 1-65535" ;;
      *) [ "${#smtp_port}" -le 5 ] && [ "$smtp_port" -ge 1 ] && [ "$smtp_port" -le 65535 ] || fail "--smtp-port harus angka 1-65535" ;;
    esac
  fi
  [ -z "$smtp_user" ] || is_plain_line "$smtp_user" || fail "--smtp-user harus satu baris tanpa tanda kutip tunggal"
  [ -z "$smtp_from" ] || is_plain_line "$smtp_from" || fail "--smtp-from harus satu baris tanpa tanda kutip tunggal"
  if [ -n "$smtp_password_file" ] && check_secret_file --smtp-password-file "$smtp_password_file"; then
    is_plain_line "$(secret_of "$smtp_password_file")" || fail "--smtp-password-file: kata sandi tidak boleh berisi tanda kutip tunggal atau karakter kontrol"
  fi
  [ -z "$ghcr_token_file" ] || check_secret_file --ghcr-token-file "$ghcr_token_file" || true
}

check_resources() {
  mem_kb=$(awk '/^MemTotal:/ {print $2}' "$meminfo" 2>/dev/null || true)
  if [ -z "$mem_kb" ]; then
    warn "ukuran memori tidak bisa dibaca"
  elif [ "$mem_kb" -lt 3500000 ]; then
    fail "memori tidak cukup: $((mem_kb / 1024)) MB, stack butuh minimal 4 GB (disarankan 8 GB)"
  elif [ "$mem_kb" -lt 7500000 ]; then
    warn "memori $((mem_kb / 1024)) MB: disarankan 8 GB"
  else
    ok "memori $((mem_kb / 1024)) MB"
  fi
  disk_path=/var/lib/docker
  [ -d "$disk_path" ] || disk_path=/
  free_gb=$(df -Pk "$disk_path" | awk 'NR==2 {print int($4 / 1048576)}')
  if [ "$free_gb" -lt 10 ]; then
    fail "ruang disk kosong tidak cukup: ${free_gb} GB di $disk_path, membangun dan menjalankan stack butuh minimal 10 GB"
  elif [ "$free_gb" -lt 40 ]; then
    warn "${free_gb} GB kosong di $disk_path: foto dan cadangan terus bertambah, disarankan 40 GB atau lebih"
  else
    ok "disk kosong ${free_gb} GB"
  fi
}

# Data volumes without the .env that holds their passwords and keys.
orphaned_data() {
  [ ! -f "$envfile" ] || return 0
  volumes=$(docker volume ls -q --filter "label=com.docker.compose.project=$project" | tr '\n' ' ')
  [ -n "$volumes" ] || return 0
  echo "data instalasi sebelumnya ada (volume: ${volumes% }) tetapi $envfile tidak ada. Rahasia baru tidak bisa membuka data itu: pulihkan .env lama (pengelola kata sandi atau cadangan off-site, docs/ops/backups.md) sebagai $envfile (mode 600; buat direktorinya bila perlu) lalu jalankan lagi. Bila volume itu milik aplikasi lain yang proyek Compose-nya juga bernama '$project', GARDA tidak bisa dipasang di sampingnya."
}

check_docker() {
  command -v docker >/dev/null 2>&1 || { ok "Docker belum terpasang (akan dipasang)"; return; }
  if ! docker info >/dev/null 2>&1; then
    fail "Docker terpasang tetapi daemon-nya tidak menjawab: sudo systemctl enable --now docker"
    return
  fi
  case $(docker info --format '{{.DockerRootDir}}' 2>/dev/null) in
    */snap/*) fail "Docker terpasang dari paket snap, yang tidak bisa me-mount file dari $root. Ganti dengan paket apt Docker (\"snap remove docker\" menghapus container dan image-nya: simpan dulu yang diperlukan)." ;;
  esac
  docker buildx version >/dev/null 2>&1 \
    || fail "docker buildx tidak ada: pasang docker-buildx-plugin (repositori apt Docker) atau docker-buildx (Ubuntu)"
  compose_version=$(docker compose version --short 2>/dev/null | sed 's/^v//') || compose_version=
  major=${compose_version%%.*}
  minor=${compose_version#*.}
  minor=${minor%%.*}
  if [ -z "$compose_version" ]; then
    fail "Docker Compose v2 tidak ada: pasang paket docker-compose-plugin (repositori apt Docker) atau docker-compose-v2 (Ubuntu)"
  elif [ "$major" -lt 2 ] || { [ "$major" -eq 2 ] && [ "$minor" -lt 24 ]; }; then
    fail "Docker Compose $compose_version terlalu lama, butuh 2.24 atau lebih baru. Installer tidak mengganti Docker yang sudah ada: perbarui dulu, lalu jalankan lagi."
  else
    ok "Docker dengan Compose $compose_version"
  fi

  stack_dir=$(docker ps -a --filter "label=com.docker.compose.project=$project" \
    --format '{{.Label "com.docker.compose.project.working_dir"}}' | head -n 1)
  have_stack_running=$(docker ps -q --filter "label=com.docker.compose.project=$project" | head -n 1)
  # Containers or the network of an earlier run: our own route, not a clash.
  have_stack=$stack_dir$(docker network ls -q --filter "label=com.docker.compose.project=$project" | head -n 1)
  if [ -n "$stack_dir" ] && [ "$stack_dir" != "$root/infra" ]; then
    if is_garda "${stack_dir%/infra}"; then
      fail "GARDA sudah berjalan dari $stack_dir: jalankan installer dengan --dir ${stack_dir%/infra}"
    else
      fail "proyek Docker Compose bernama '$project' yang bukan GARDA (atau direktorinya sudah hilang) dijalankan dari $stack_dir. Namanya akan bertabrakan: hapus proyek itu, atau pasang GARDA di server lain."
    fi
    return
  fi
  orphans=$(orphaned_data)
  [ -z "$orphans" ] || fail "$orphans"
}

check_subnet() {
  [ -z "$have_stack$have_stack_running" ] && command -v ip >/dev/null 2>&1 || return 0
  wanted=${subnet:-$(env_value SP_DOCKER_SUBNET)}
  wanted=${wanted:-172.28.0.0/24}
  clash=$(ip -4 route show 2>/dev/null | awk -v want="$wanted" '
    function num(a,   o) { split(a, o, "."); return ((o[1] * 256 + o[2]) * 256 + o[3]) * 256 + o[4] }
    BEGIN { split(want, w, "/") }
    $1 ~ /^[0-9]/ {
      len = split($1, r, "/") > 1 ? r[2] : 32
      size = 2 ^ (32 - (len + 0 < w[2] + 0 ? len : w[2]))
      if (int(num(r[1]) / size) == int(num(w[1]) / size)) { print $1; exit }
    }')
  [ -z "$clash" ] || fail "jaringan stack $wanted bertabrakan dengan route $clash di server ini: pilih rentang privat lain dengan --subnet, mis. --subnet 10.231.0.0/24 (server terpasang: SP_DOCKER_SUBNET di .env)"
}

# The installer never changes an existing source tree, so say when it would
# have to: --ref and --repo must not be silently ignored.
check_source() {
  if is_garda "$root"; then
    if [ -n "$ref" ]; then
      head_commit=$(git -C "$root" rev-parse HEAD 2>/dev/null || true)
      want_commit=$(git -C "$root" rev-parse -q --verify "$ref^{commit}" 2>/dev/null || true)
      [ -n "$head_commit" ] && [ "$head_commit" = "$want_commit" ] \
        || fail "--ref $ref bukan yang ada di $root (${head_commit:-tidak diketahui}), dan installer tidak mengubah kode sumber yang sudah ada. Hilangkan --ref untuk menjalankan yang ada; pembaruan: docs/ops/releases.md."
    fi
    if [ "$repo" != "$REPO_URL" ] && [ "$repo" != "$(git -C "$root" remote get-url origin 2>/dev/null || true)" ]; then
      fail "--repo bukan asal clone $root, dan installer tidak mengubah kode sumber yang sudah ada"
    fi
  elif [ -n "$(ls -A "$root" 2>/dev/null)" ] && ! env_only "$root"; then
    fail "$root sudah ada dan bukan checkout GARDA: pilih --dir lain, atau pindahkan isinya"
  elif [ -z "$ref" ]; then
    warn "tanpa --ref: yang terpasang adalah isi branch utama hari ini. Untuk server yang dipakai, berikan tag rilis atau commit (docs/ops/install.md)."
  fi
}

reachable() { curl -sS -o /dev/null --max-time 10 "$1" >/dev/null 2>&1; }

# Fail for what this script downloads itself; only warn for image registries,
# which may be served by a mirror or already be on the server.
check_network() {
  command -v curl >/dev/null 2>&1 || return 0
  if ! is_garda "$root"; then
    case $repo in
      http://*|https://*) reachable "$repo" || fail "tidak bisa menjangkau $repo: periksa DNS, proxy dan firewall keluar" ;;
    esac
  fi
  command -v docker >/dev/null 2>&1 || reachable https://download.docker.com/ \
    || fail "tidak bisa menjangkau https://download.docker.com/: periksa DNS, proxy dan firewall keluar"
  [ ! -f "$envfile" ] || return 0
  for url in https://registry-1.docker.io/v2/ https://quay.io/v2/ https://gcr.io/v2/; do
    reachable "$url" || warn "tidak bisa menjangkau $url: menarik image mungkin gagal"
  done
}

check_ports() {
  [ -z "$have_stack_running" ] || return 0
  command -v ss >/dev/null 2>&1 || { warn "ss tidak ada: port tidak diperiksa"; return; }
  listening=$(ss -Htlnp 2>/dev/null || true)
  for port in $PUBLIC_PORTS $LOCAL_PORTS; do
    case " $PUBLIC_PORTS " in *" $port "*) any=1 ;; *) any=0 ;; esac
    # A localhost-only port clashes only with a listener on localhost or on all addresses.
    line=$(printf '%s\n' "$listening" | awk -v p="$port" -v any="$any" '{
      n = split($4, a, ":"); if (a[n] != p) next
      ip = substr($4, 1, length($4) - length(p) - 1)
      if (any == 1 || ip == "0.0.0.0" || ip == "127.0.0.1" || ip == "*" || ip == "[::]") { print; exit }
    }')
    [ -n "$line" ] || continue
    who=$(printf '%s' "$line" | sed -n 's/.*users:(("\([^"]*\)".*/\1/p')
    fail "port $port sudah dipakai${who:+ oleh $who}: hentikan layanan itu (sudo ss -tlnp | grep :$port), lalu jalankan lagi"
  done
}

check_host() {
  fails=0
  info "memeriksa server"
  if [ "$(id -u)" != 0 ]; then
    fail "jalankan sebagai root: tambahkan sudo di depan sh"
  fi
  check_os
  check_address
  check_inputs
  check_resources
  if [ -n "$offsite" ]; then
    case $offsite in
      *[!A-Za-z0-9_./-]*) fail "--offsite harus path biasa tanpa spasi atau karakter khusus" ;;
      /*) ;;
      *) fail "--offsite harus path absolut" ;;
    esac
  fi
  if [ -n "$subnet" ] && ! { is_ipv4 "${subnet%/*}" && printf '%s' "$subnet" | grep -Eq '/(1[6-9]|2[0-8])$'; }; then
    fail "--subnet harus rentang IPv4 dari /16 sampai /28, mis. 10.231.0.0/24"
  fi
  check_source
  check_network
  have_stack_running='' have_stack=''
  if [ "$(id -u)" = 0 ]; then
    check_docker
    check_ports
    check_subnet
  fi
  if [ "$fails" -gt 0 ]; then
    echo
    echo "$fails masalah di atas. Tidak ada yang diubah. Perbaiki baris GAGAL lalu jalankan lagi."
    exit 2
  fi
  info "pemeriksaan server lulus"
}

# ── install steps ───────────────────────────────────────────────────────────

# A fresh cloud server often holds the apt lock for its first updates.
apt_get() { DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 -q "$@"; }

install_packages() {
  missing=
  for p in curl git make openssl jq; do
    command -v "$p" >/dev/null 2>&1 || missing="$missing $p"
  done
  [ -n "$missing" ] || return 0
  apt_get update
  # shellcheck disable=SC2086 # the package list is split on purpose
  apt_get install -y ca-certificates $missing
}

# https://docs.docker.com/engine/install/ubuntu/
install_docker() {
  command -v docker >/dev/null 2>&1 && return 0
  mkdir -p "$apt_dir/keyrings" "$apt_dir/sources.list.d" \
    && curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o "$apt_dir/keyrings/docker.asc" \
    && chmod a+r "$apt_dir/keyrings/docker.asc" || return 1
  list=$apt_dir/sources.list.d/docker.list
  added=''
  if [ ! -e "$list" ] && [ ! -e "$apt_dir/sources.list.d/docker.sources" ]; then
    echo "deb [arch=$(dpkg --print-architecture) signed-by=$apt_dir/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $codename stable" \
      > "$list" || return 1
    added=$list
  fi
  if ! { apt_get update && apt_get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin; }; then
    # a source that does not work would break every later apt run
    [ -z "$added" ] || rm -f "$added"
    return 1
  fi
  systemctl enable --now docker
}

# TAQ-37 Part 2 PR 1: install the host-agent (design 2.1.1). Idempotent;
# a second run rebuilds the binary from the current checkout and re-installs
# the units. The toolchain runs in a container so the host needs no Go.
install_host_agent() {
  # In the stubbed test harness (infra/scripts/test-install.sh) there is no
  # useradd on PATH; the real install is exercised by ci-installer.yml.
  if ! command -v useradd >/dev/null 2>&1; then
    info "useradd tidak ada; host agent dilewati (harness uji)"
    return 0
  fi
  mkdir -p "$root/dist" || return 1
  docker run --rm \
    -v "$root:/src" -w /src/backend \
    docker.io/library/golang:1.26-alpine \
    go build -o /src/dist/garda-host-agent ./cmd/garda-host-agent || return 1
  install -m 0755 "$root/dist/garda-host-agent" /usr/local/bin/garda-host-agent || return 1

  getent passwd garda-host-agent >/dev/null 2>&1 || \
    useradd --system --no-create-home --home-dir /var/lib/garda-host-agent \
      --shell /usr/sbin/nologin garda-host-agent || return 1
  usermod -aG docker garda-host-agent || return 1
  # Shared GID 10100 (garda-api) between the Dockerfile's `app` user (uid 10100)
  # and the agent: the API writes request files that the agent must read, and
  # the agent writes result files that the API must read. SGID (2770) on the
  # bind-mounted dirs forces inherited group ownership regardless of writer
  # (D-120). The in-progress dir stays agent-only; the API never sees it.
  getent group garda-api >/dev/null 2>&1 || groupadd -g 10100 -r garda-api || return 1
  usermod -aG garda-api garda-host-agent || return 1
  install -d -o garda-host-agent -g garda-host-agent -m 0750 \
    /srv/garda-agent /var/lib/garda-host-agent || return 1
  install -d -o garda-host-agent -g garda-api -m 2770 \
    /srv/garda-agent/requests /srv/garda-agent/results || return 1
  install -d -o garda-host-agent -g garda-host-agent -m 0750 \
    /srv/garda-agent/in-progress || return 1

  install -m 0644 "$root/infra/systemd/garda-host-agent.service" \
    /etc/systemd/system/garda-host-agent.service || return 1
  install -m 0644 "$root/infra/systemd/garda-host-agent.socket" \
    /etc/systemd/system/garda-host-agent.socket || return 1
  systemctl daemon-reload || return 1
  systemctl enable --now garda-host-agent.socket garda-host-agent.service
}

# The daily renewal timer (D-130, D-197): the service runs `acme.sh renew`,
# which does nothing until 30 days before expiry, renews through nginx's
# webroot and reloads nginx.
install_certs_renew() {
  # Same stub gate as install_host_agent: useradd is absent from the test
  # harness in infra/scripts/test-install.sh; the real install runs under
  # ci-installer.yml.
  if ! command -v useradd >/dev/null 2>&1; then
    info "useradd tidak ada; timer perpanjangan sertifikat dilewati (harness uji)"
    return 0
  fi
  install -m 0644 "$root/infra/systemd/garda-certs-renew.service" \
    /etc/systemd/system/garda-certs-renew.service || return 1
  install -m 0644 "$root/infra/systemd/garda-certs-renew.timer" \
    /etc/systemd/system/garda-certs-renew.timer || return 1
  systemctl daemon-reload || return 1
  systemctl enable --now garda-certs-renew.timer
}

# Clone next to the target and rename, so a failed clone leaves nothing behind.
fetch_source() {
  is_garda "$root" && return 0
  part=$root.partial.$$
  mkdir -p "$(dirname -- "$root")" \
    && git clone --quiet "$repo" "$part" \
    && { [ -z "$ref" ] || git -C "$part" checkout --quiet "$ref"; } \
    || { rm -rf "$part"; return 1; }
  if env_only "$root"; then
    # keep the restored .env; the old directory goes only once all is in place
    cp -p "$envfile" "$part/infra/.env" && mv "$root" "$root.restored.$$" && mv "$part" "$root" \
      && rm -rf "$root.restored.$$" || { rm -rf "$part"; return 1; }
  else
    { [ ! -d "$root" ] || rmdir "$root"; } && mv "$part" "$root" || { rm -rf "$part"; return 1; }
  fi
}

# set_env FILE KEY VALUE — replace KEY's line, or add it. The value goes
# through the environment, not argv, and is taken literally.
set_env() {
  # cp -p first: the new file keeps mode 600 even where umask is ignored.
  cp -p "$1" "$1.new" \
    && k=$2 v=$3 awk 'BEGIN { k = ENVIRON["k"]; v = ENVIRON["v"] }
         index($0, k "=") == 1 { if (!done) print k "=" v; done = 1; next }
         { print }
         END { if (!done) print k "=" v }' "$1" > "$1.new" \
    && mv "$1.new" "$1"
}

# Writes the whole .env under a temporary name and renames it last, so .env
# either does not exist or holds every value (Installer.tla: env is atomic).
create_env() {
  if [ -f "$envfile" ]; then
    info "memakai $envfile yang ada (rahasia tidak diubah)"
    return 0
  fi
  # Again: Docker may only just have been installed over an old data directory.
  orphans=$(orphaned_data)
  [ -z "$orphans" ] || { echo "$orphans" >&2; return 1; }
  # TAQ-37 Part 2 PR 3 (D-117): the GHCR read:packages PAT is required at
  # first install so docker pull can reach the private registry.
  [ -z "$ghcr_token_file" ] || [ -n "$ghcr_token" ] || ghcr_token=$(secret_of "$ghcr_token_file")
  if [ -z "$ghcr_token" ]; then
    # Parens (subshell) — a failed > /dev/tty inside `{ }` terminates a
    # non-interactive dash under `set -e` (POSIX "redirect error" rule),
    # bypassing the if-condition's -e exemption; a subshell contains it.
    if ( : > /dev/tty ) 2>/dev/null; then
      printf 'Token GHCR read:packages (satu baris, tidak ditampilkan): ' > /dev/tty
      stty -echo < /dev/tty 2>/dev/null || true
      IFS= read -r ghcr_token < /dev/tty || ghcr_token=''
      stty echo < /dev/tty 2>/dev/null || true
      printf '\n' > /dev/tty
    fi
    [ -n "$ghcr_token" ] || die "--ghcr-token-file wajib pada instalasi pertama: PAT GHCR read:packages milik pelanggan (D-117)"
  fi
  new=$envfile.partial
  rm -f "$new"
  sh "$root/infra/scripts/gen-env.sh" "$host" "$new" >/dev/null || return 1
  [ -z "$offsite" ] || set_env "$new" OFFSITE_BACKUP_REPO "$offsite" || return 1
  [ -z "$subnet" ] || set_env "$new" SP_DOCKER_SUBNET "$subnet" || return 1
  set_env "$new" GHCR_TOKEN "$ghcr_token" || return 1
  set_env "$new" GARDA_OWNER_EMAIL "$owner_email" || return 1
  set_env "$new" ACME_EMAIL "${acme_email:-$owner_email}" || return 1
  [ -z "$smtp_host" ] || set_env "$new" SMTP_HOST "$smtp_host" || return 1
  [ -z "$smtp_port" ] || set_env "$new" SMTP_PORT "$smtp_port" || return 1
  # Quoted: compose takes a single-quoted value literally (no $ expansion).
  [ -z "$smtp_user" ] || set_env "$new" SMTP_USER "'$smtp_user'" || return 1
  [ -z "$smtp_from" ] || set_env "$new" SMTP_FROM "'$smtp_from'" || return 1
  [ -z "$smtp_password_file" ] || set_env "$new" SMTP_PASSWORD "'$(secret_of "$smtp_password_file")'" || return 1
  chmod 600 "$new" || return 1
  if [ -n "$owner_password_file" ]; then
    # Written before the account exists (D-197); owner-account.sh generates
    # one here when none was given.
    secrets=$root/infra/secrets
    ( umask 077 && mkdir -p "$secrets" && secret_of "$owner_password_file" > "$secrets/owner-password.new" ) \
      && printf '\n' >> "$secrets/owner-password.new" && chmod 600 "$secrets/owner-password.new" \
      && mv "$secrets/owner-password.new" "$secrets/owner-password" || return 1
  fi
  mv "$new" "$envfile" || return 1
  mkdir -p "$(env_value OFFSITE_BACKUP_REPO)"
}

# D-197: the certificate counts as in place when it chains to the ACME root
# (ISRG Root X1; Pebble's root in CI), names the host and is valid for more
# than 30 days. Anything else (none, the old private CA, nearly expired) is
# ordered: a staging dry run first, then the production order. Port 80 is free
# because the stack has not started yet.
cert_ok() {
  c=$root/infra/nginx/certs/cert.pem
  [ -f "$c" ] && [ -f "$ACME_ROOT_PEM" ] \
    && openssl verify -CAfile "$ACME_ROOT_PEM" -untrusted "$c" "$c" >/dev/null 2>&1 \
    && openssl x509 -in "$c" -noout -checkhost "$host" 2>/dev/null | grep -q 'does match' \
    && openssl x509 -in "$c" -noout -checkend 2592000 >/dev/null 2>&1
}

obtain_certificate() {
  if cert_ok; then
    info "sertifikat Let's Encrypt untuk $host masih berlaku lebih dari 30 hari: dipakai lagi"
    return 0
  fi
  if sh "$root/infra/scripts/acme.sh" check && sh "$root/infra/scripts/acme.sh" issue; then
    return 0
  fi
  cat >&2 <<EOF

Let's Encrypt tidak menerbitkan sertifikat untuk $host. Periksa:
  - record A $host di DNS publik mengarah ke IP publik server ini${public_ip:+ ($public_ip)};
  - port 80 server ini terbuka dari internet (firewall atau security group VPS).
Stack belum dinyalakan dan $envfile tetap disimpan: perbaiki penyebabnya,
lalu jalankan perintah yang sama lagi.
EOF
  return 1
}

# A re-run may start newer code (someone updated the checkout), and database
# migrations only go forward: dump first, like scripts/deploy.sh does.
backup_before_update() {
  [ -n "$(docker ps -q --filter "label=com.docker.compose.project=$project" \
    --filter label=com.docker.compose.service=postgres)" ] || return 0
  # this label is never rotated away and never pushes out other dumps
  step "mencadangkan database yang berjalan" sh "$root/infra/scripts/backup-db.sh" install-rerun
}

# Connect to localhost but keep the name for TLS: behind NAT a server often
# cannot reach its own public address. One deadline for all URLs (D-197).
wait_for() { # URL
  until curl -fsS -o /dev/null --max-time 10 --connect-to ::127.0.0.1: --cacert "$root/infra/nginx/certs/ca.pem" "$1"; do
    if [ "$(date +%s)" -ge "$health_deadline" ]; then
      echo "tidak menjawab: $1" >&2
      return 1
    fi
    sleep "$retry_seconds"
  done
  ok "$1"
}

# The unhealthy services and their last 30 log lines.
health_report() {
  bad=$(cd "$root/infra" && docker compose ps -a --format '{{.Service}} {{.State}} {{.Health}} {{.ExitCode}}' \
    | awk '!($2 == "exited" && $NF == 0) && ($2 != "running" || $3 == "unhealthy" || $3 == "starting") {print $1}')
  for svc in $bad; do
    echo "--- $svc (30 baris log terakhir)" >&2
    (cd "$root/infra" && docker compose logs --no-color --tail=30 "$svc") >&2 || true
  done
  [ -n "$bad" ] || echo "docker compose ps tidak menunjukkan layanan yang tidak sehat" >&2
}

check_health() {
  health_deadline=$(($(date +%s) + health_timeout))
  realms=$(env_value KEYCLOAK_REALMS)
  if wait_for "https://$host/health" && wait_for "https://$host/ready" \
    && wait_for "https://$host/auth/realms/${realms%%,*}/.well-known/openid-configuration"; then
    return 0
  fi
  health_report
  return 1
}

create_owner() {
  GARDA_OWNER_EMAIL=$(env_value GARDA_OWNER_EMAIL) sh "$root/infra/scripts/owner-account.sh" "${owner_name:-Pemilik}"
}

summary() {
  took=$(($(date +%s) - started))
  pwfile=$root/infra/secrets/owner-password
  if [ ! -f "$pwfile" ]; then
    pw_line="kata sandi sudah diganti oleh pemilik"
  elif [ -t 1 ]; then
    pw_line="kata sandi sementara: $(secret_of "$pwfile")"
  else
    pw_line="kata sandi sementara: di $pwfile (hanya root yang bisa membaca)"
  fi
  cat <<EOF

GARDA berjalan di https://$host  (selesai dalam $((took / 60)) mnt $((took % 60)) dtk)

Akun pemilik (peran admin):
  e-mail:  $(env_value GARDA_OWNER_EMAIL)
  $pw_line
  Saat pertama masuk, pemilik membuat kata sandi sendiri dan memasang OTP.

Berikutnya: masuk sebagai pemilik, lalu buka Pengaturan terpandu.

Tugas vendor:
  1. Simpan salinan $envfile di pengelola kata sandi. Tanpa
     SETTINGS_ENCRYPTION_KEY dan OFFSITE_RESTIC_PASSWORD cadangan tidak bisa dipulihkan.
  2. Pasang disk kedua atau NAS di $(env_value OFFSITE_BACKUP_REPO) (dan tambahkan ke
     /etc/fstab), lalu buat salinan pertama: sudo make offsite-backup (docs/ops/backups.md).
  3. Atur ALERT_* di .env, lalu jalankan: sudo make up
  Jalankan perintah make sebagai root, dari $root/infra.
EOF
}

main() {
  umask 022 # the containers must be able to read the cloned files
  host=${GARDA_HOST:-} owner_email=${GARDA_OWNER_EMAIL:-} owner_name=${GARDA_OWNER_NAME:-}
  owner_password_file=${GARDA_OWNER_PASSWORD_FILE:-} acme_email=${GARDA_ACME_EMAIL:-}
  smtp_host=${GARDA_SMTP_HOST:-} smtp_port=${GARDA_SMTP_PORT:-} smtp_user=${GARDA_SMTP_USER:-}
  smtp_from=${GARDA_SMTP_FROM:-} smtp_password_file=${GARDA_SMTP_PASSWORD_FILE:-}
  ghcr_token_file=${GARDA_GHCR_TOKEN_FILE:-} ghcr_token=''
  offsite='' dir='' repo=$REPO_URL ref='' subnet='' check_only=0
  while [ $# -gt 0 ]; do
    case $1 in
      --check) check_only=1; shift; continue ;;
      -h|--help) usage; exit 0 ;;
      --host|--offsite|--dir|--repo|--ref|--subnet|--ghcr-token|--ghcr-token-file|--acme-email|--owner-email|--owner-name|\
      --owner-password-file|--smtp-host|--smtp-port|--smtp-user|--smtp-from|--smtp-password-file)
        [ $# -ge 2 ] || die "$1 butuh nilai" ;;
      *) usage >&2; die "opsi tidak dikenal: ${1%%=*}" ;;
    esac
    case $1 in
      --host) host=$2 ;;
      --offsite) offsite=$2 ;;
      --dir) dir=$2 ;;
      --repo) repo=$2 ;;
      --ref) ref=$2 ;;
      --subnet) subnet=$2 ;;
      --ghcr-token) ghcr_token=$2 ;;
      --ghcr-token-file) ghcr_token_file=$2 ;;
      --acme-email) acme_email=$2 ;;
      --owner-email) owner_email=$2 ;;
      --owner-name) owner_name=$2 ;;
      --owner-password-file) owner_password_file=$2 ;;
      --smtp-host) smtp_host=$2 ;;
      --smtp-port) smtp_port=$2 ;;
      --smtp-user) smtp_user=$2 ;;
      --smtp-from) smtp_from=$2 ;;
      --smtp-password-file) smtp_password_file=$2 ;;
    esac
    shift 2
  done
  # It would end up in .git/config and the process list.
  case $repo in
    http://*@*|https://*@*) die "--repo tidak boleh berisi kredensial: pakai deploy key SSH atau git credential helper" ;;
  esac
  # Overridable for the tests only (D-197: test hooks like ACME_SERVER).
  os_release=${GARDA_OS_RELEASE:-/etc/os-release}
  meminfo=${GARDA_MEMINFO:-/proc/meminfo}
  apt_dir=${GARDA_APT_DIR:-/etc/apt}
  retry_seconds=${GARDA_RETRY_SECONDS:-5}
  health_timeout=${GARDA_HEALTH_TIMEOUT:-600}
  # The root the certificate must chain to; acme.sh installs it as ca.pem.
  ACME_ROOT_PEM=${ACME_ROOT_PEM:-/etc/ssl/certs/ISRG_Root_X1.pem}
  export ACME_ROOT_PEM

  # Run from a checkout (sudo sh install.sh): install that checkout.
  if [ -z "$dir" ]; then
    dir=$DEFAULT_DIR
    case $0 in
      *install.sh) here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
                   ! is_garda "$here" || dir=$here ;;
    esac
  fi
  case $dir in /*) ;; *) die "--dir harus path absolut" ;; esac
  root=${dir%/}
  [ ! -d "$root" ] || root=$(CDPATH='' cd -- "$root" && pwd -P)
  envfile=$root/infra/.env
  project=$(env_value COMPOSE_PROJECT_NAME)
  project=${project:-infra}
  started=$(date +%s)
  public_ip=''

  check_host
  [ "$check_only" = 0 ] || exit 0

  step "memasang paket yang belum ada" install_packages
  step "memasang Docker" install_docker
  step "mengambil kode sumber ke $root" fetch_source
  step "membuat infra/.env" create_env
  step "mengambil sertifikat Let's Encrypt untuk $host" obtain_certificate
  step "pemeriksaan preflight" make -C "$root/infra" preflight
  backup_before_update
  step "memasang host agent" install_host_agent
  step "memasang timer perpanjangan sertifikat" install_certs_renew
  step "membangun dan menyalakan stack (instalasi pertama: beberapa menit)" make -C "$root/infra" up
  step "pemeriksaan kesehatan (paling lama $((health_timeout / 60)) menit)" check_health
  step "membuat akun pemilik" create_owner
  summary
}

# Everything is in functions, stdin is closed and the call is braced: when piped
# from curl, a half downloaded script is a syntax error and runs nothing, and no
# command can swallow the rest of it.
{ main "$@" </dev/null; }
