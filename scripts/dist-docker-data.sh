#!/usr/bin/env bash
# dist-docker-data.sh: a private Docker package of one version: the all-in-one image saved for `docker load`, the
# local database and its key in data/ beside it (never inside the image), a docker-compose.yaml and subir.sh, which
# loads the image and starts the console with those data.
#
# The result holds live cookies and tokens: it is written to data-local/dist/ (ignored by git, readable only by
# you) and never to dist/, which is what releases are made of. Do not publish it.
#
# Usage: scripts/dist-docker-data.sh VERSION [DATA_DIR] [OUT_DIR]   (e.g. v0.3.0; defaults data-local/data, data-local/dist)
set -euo pipefail

version=${1:?the version, e.g. v0.3.0}
data_dir=${2:-data-local/data}
out_dir=${3:-data-local/dist}
tag=${version#v}
image=ghcr.io/jniltinho/reqfire:$tag
arch=$(docker version -f '{{.Server.Arch}}')
name=reqfire-$tag

[ -f "$data_dir/reqfire.db" ] || { echo "no database in $data_dir" >&2; exit 1; }
[ -f "$data_dir/reqfire.key" ] || { echo "no key in $data_dir: the database cannot be opened without it" >&2; exit 1; }
command -v sqlite3 >/dev/null || { echo "sqlite3 is needed for a consistent copy of a running database" >&2; exit 1; }

umask 077
mkdir -p "$out_dir"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
pkg=$work/$name
mkdir -p "$pkg/data"

# the image of this version, built here (the same Dockerfile as the published one)
docker build -q --build-arg VERSION="$version" -t "$image" . >/dev/null
docker save "$image" -o "$pkg/reqfire-image.tar"

# a consistent snapshot, also while the console is running (SQLite online backup)
sqlite3 "$data_dir/reqfire.db" ".backup '$pkg/data/reqfire.db'"
[ "$(sqlite3 -readonly "$pkg/data/reqfire.db" 'pragma integrity_check')" = ok ] || { echo "the copy fails the integrity check" >&2; exit 1; }
cp "$data_dir/reqfire.key" "$pkg/data/"

# a new generated password for admin, in this copy only (the localhost database keeps its own): written to README.md
login_user=admin
password=$(docker run --rm --user "$(id -u):$(id -g)" -v "$pkg/data:/data" "$image" reqfire user reset-password "$login_user" |
  sed -n "s/^new password of $login_user: //p")
[ -n "$password" ] || { echo "could not set a password for $login_user in the copy" >&2; exit 1; }
sqlite3 "$pkg/data/reqfire.db" 'pragma wal_checkpoint(TRUNCATE)' >/dev/null
users=$(sqlite3 -readonly -separator ' | ' "$pkg/data/reqfire.db" "select '| \`' || username || '\` | ' || role || ' | ' || case when username = '$login_user' then 'a de cima' else 'a mesma do localhost' end || ' |' from users where enabled order by username")
# the database is whole in reqfire.db: the side files of the reads above stay out of the package
rm -f "$pkg/data/reqfire.db-wal" "$pkg/data/reqfire.db-shm" "$pkg/data/.lock"

cat > "$pkg/docker-compose.yaml" <<EOF
# reqfire $tag with the data in ./data (database and key copied from the localhost on $(date +%Y-%m-%d)).
#   ./subir.sh                     loads the image and starts it → http://localhost:8080
#   docker compose logs -f         the console's log
#   docker compose down            stops it (the data stay in ./data)
services:
  reqfire:
    image: $image
    container_name: reqfire
    restart: unless-stopped
    ports:
      # loopback only: put a reverse proxy in front, or publish "8080:8080"
      - "127.0.0.1:\${REQFIRE_PORT:-8080}:8080"
    environment:
      # 1 when HTTPS is in front of the console
      REQFIRE_SECURE_COOKIE: \${REQFIRE_SECURE_COOKIE:-0}
    volumes:
      - ./data:/data
    depends_on:
      init:
        condition: service_completed_successfully

  # the console runs as an unprivileged user (uid 10001): it must own ./data and the files in it
  init:
    image: $image
    user: root
    entrypoint: ["chown", "-R", "reqfire:reqfire", "/data"]
    volumes:
      - ./data:/data
EOF

cat > "$pkg/subir.sh" <<'EOF'
#!/usr/bin/env bash
# Loads the image of this package (once) and starts the console with the data in ./data.
set -euo pipefail
cd "$(dirname "$0")"
image=$(sed -n 's/^ *image: //p' docker-compose.yaml | head -1)
docker image inspect "$image" >/dev/null 2>&1 || docker load -i reqfire-image.tar
docker compose up -d
echo "reqfire: http://localhost:${REQFIRE_PORT:-8080} (the users and passwords of the copied database)"
EOF
chmod 700 "$pkg/subir.sh"

cat > "$pkg/README.md" <<EOF
# reqfire $tag em Docker, com dados

Dados copiados de \`$data_dir\` em $(date +%Y-%m-%d): cenários, planos, alvos autorizados, conexões de log e execuções.

> **Privado.** Este pacote tem cookies e tokens reais e uma senha de acesso. Guarde em lugar privado e não publique.

## Acesso

- **Endereço:** http://localhost:8080 (outra porta: \`REQFIRE_PORT=9090 ./subir.sh\`)
- **Usuário:** \`$login_user\`
- **Senha:** \`$password\`

A senha de \`$login_user\` foi gerada só para esta cópia: a do localhost continua a mesma. Troque-a depois de entrar,
ou gere outra com \`docker compose exec reqfire reqfire user reset-password $login_user\`.

| Usuário | Papel | Senha |
|---|---|---|
$users

## Subir

\`\`\`bash
./subir.sh                  # carrega a imagem (só na primeira vez) e sobe o console
docker compose logs -f      # o log do console
docker compose down         # para (os dados continuam em ./data)
\`\`\`

## Conteúdo

| Arquivo | O que é |
|---|---|
| \`reqfire-image.tar\` | a imagem \`$image\` (linux/$arch), para \`docker load\` |
| \`data/reqfire.db\` | o banco |
| \`data/reqfire.key\` | a chave que abre os segredos do banco: anda sempre junto com ele |
| \`docker-compose.yaml\` | o console com \`./data\` montada em \`/data\` |
| \`subir.sh\` | carrega a imagem e sobe o console |

Os dados ficam em \`./data\`, fora da imagem: parar ou recriar o container não os apaga. Na primeira subida a pasta
\`data/\` passa a pertencer ao usuário do console (uid 10001).
EOF

# the same package as .tar.gz and as .zip
rm -f "$out_dir/$name.tar.gz" "$out_dir/$name.zip"
tar -czf "$out_dir/$name.tar.gz" -C "$work" "$name"
(cd "$work" && zip -qr - "$name") > "$out_dir/$name.zip"
chmod 600 "$out_dir/$name.tar.gz" "$out_dir/$name.zip"
echo "written: $out_dir/$name.tar.gz"
echo "written: $out_dir/$name.zip"
