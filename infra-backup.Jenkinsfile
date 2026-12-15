// Backup INFRA produksi platform-service → upload ke FTP. Database ada di backup.Jenkinsfile.
//
// Dua arsip per run (+ .sha256), disimpan di <PROJECT_DIR>/backups/infra lalu di-upload ke <PLATFORM_FTP_REMOTE_DIR>/infra:
//
//   platform-infra-config-<UTC>.tar.gz.gpg   (kecil, TERENKRIPSI GPG AES-256 symmetric)
//     meta/manifest.txt               commit repo, daftar image/volume/container saat backup
//     platform-service/.env.prod      seluruh secret: DB_PASS, WEBHOOK_SECRET_KEY, MAIL_SECRET_KEY, SMTP, ...
//     platform-service/keys/          keystore JWT (PROD_DATA_DIR/keys, private key 0600)
//     cloudflared/etc/, cloudflared/home/   konfigurasi tunnel (bila ada)
//     jenkins/opt-jenkins/            JENKINS_DIR (Dockerfile + docker-compose.yml, bila ada)
//     jenkins/jenkins_home/           volume *jenkins_data / *jenkins_home (job, credentials, secrets/,
//                                     histori build; tanpa workspace/caches) bila ada
//
//   platform-infra-images-<UTC>.tar.gz   (besar; matikan lewat INCLUDE_IMAGES)
//     `docker save` image yang TIDAK di-build sendiri: postgres + base image Dockerfile
//     (golang, alpine, oven/bun) + image compose Jenkins, agar stack dapat dibangun ulang tanpa registry.
//
// Ketiga secret berikut harus dipulihkan BERSAMA database agar data tetap terbaca:
//   keystore JWT (token & JWKS), WEBHOOK_SECRET_KEY (secret webhook terenkripsi),
//   MAIL_SECRET_KEY (antrean email terenkripsi).
//
// ⚠️ Passphrase (credential PLATFORM_INFRA_BACKUP_PASSPHRASE) WAJIB juga disimpan di luar Jenkins
//    (password manager tim): jenkins_home ada DI DALAM arsip ini — bila server hilang, passphrase
//    yang hanya ada di Jenkins ikut hilang dan arsip tidak dapat dibuka.
//
// Restore (ringkas):
//   gpg -d platform-infra-config-<UTC>.tar.gz.gpg | tar xzf - -C /tmp/infra   (passphrase diminta)
//     → salin .env.prod ke PROJECT_DIR, keys/ ke PROD_DATA_DIR/keys (chown 10001:10001, chmod 700)
//   gunzip -c platform-infra-images-<UTC>.tar.gz | docker load
//   make prod-up → make prod-restore FILE=<arsip data terbaru>
//
// File milik root / UID 10001 (keys, /etc/cloudflared, volume Jenkins) dibaca lewat container
// helper postgres:16-alpine (pasti ada di host) — tidak butuh sudo, cukup user agent anggota grup docker.
//
// Credentials Jenkins:
//   PLATFORM_PROJECT_DIR                (secret text) sama dengan job deploy
//   FTP_HOST / FTP_PORT / FTP_USER / FTP_PASS / PLATFORM_FTP_REMOTE_DIR   sama dengan backup.Jenkinsfile
//   PLATFORM_INFRA_BACKUP_PASSPHRASE    (secret text) passphrase enkripsi arsip config
//
// Prasyarat host: docker, gzip, sha256sum, lftp, gpg.

def ftpFn() {
    // ftp_run "<perintah lftp>" — password lewat env LFTP_PASSWORD (--env-password).
    return '''
ftp_run() {
    LFTP_PASSWORD="$FTP_PASS" lftp <<EOF
set ftp:ssl-allow no
set ftp:passive-mode on
set net:timeout 30
set net:max-retries 3
set net:reconnect-interval-base 5
set cmd:fail-exit yes
open -u $FTP_USER --env-password -p $FTP_PORT $FTP_HOST
$1
bye
EOF
}
'''
}

pipeline {
    agent any

    triggers {
        // Mingguan, Minggu ± 03:00 WIB (backup data harian ± 02:00). Terdaftar setelah job jalan sekali.
        // Jalankan juga manual setelah mengubah .env.prod atau merotasi signing key.
        cron('TZ=Asia/Jakarta\nH 3 * * 0')
    }

    options {
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '20'))
        timeout(time: 90, unit: 'MINUTES')
    }

    parameters {
        booleanParam(name: 'INCLUDE_IMAGES', defaultValue: true, description: 'Ikut docker save image non-built (arsip besar)')
        string(name: 'LOCAL_KEEP', defaultValue: '2', description: 'Jumlah arsip per jenis yang disimpan di server')
        string(name: 'FTP_KEEP', defaultValue: '4', description: 'Jumlah arsip per jenis yang disimpan di FTP')
    }

    environment {
        // Arsip infra disimpan di <PROJECT_DIR>/backups/infra (milik user project, di-.gitignore,
        // dikecualikan dari build context). Path lengkap diisi di stage Prepare.
        INFRA_BACKUP_SUBDIR = "backups/infra"
        JENKINS_DIR      = "/opt/jenkins"
        HELPER_IMAGE     = "postgres:16-alpine"
        PROD_COMPOSE     = "docker compose --env-file .env.prod -f docker-compose.prod.yml"
    }

    stages {

        stage('Prepare') {
            steps {
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    script {
                        env.TS = sh(returnStdout: true, script: 'date -u +%Y%m%dT%H%M%SZ').trim()
                        // Build pertama: parameter belum terdaftar → pakai default.
                        env.DO_IMAGES = (params.INCLUDE_IMAGES == false) ? 'false' : 'true'
                        env.INFRA_BACKUP_DIR = sh(returnStdout: true, script: 'echo "$PROJECT_DIR/$INFRA_BACKUP_SUBDIR"').trim()
                    }
                }
                sh '''
                    set -e
                    mkdir -p "$INFRA_BACKUP_DIR"
                    docker image inspect "$HELPER_IMAGE" >/dev/null 2>&1 || {
                        echo "❌ image helper $HELPER_IMAGE tidak ada di host"; exit 1; }
                    command -v gpg >/dev/null || { echo "❌ gpg tidak ada di host: sudo apt install -y gnupg"; exit 1; }
                    df -h "$INFRA_BACKUP_DIR"
                    echo "TS=$TS INCLUDE_IMAGES=$DO_IMAGES"
                '''
            }
        }

        stage('Backup Config') {
            steps {
                echo "🗂️  Backup .env.prod, keystore JWT, tunnel, Jenkins..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR'),
                    string(credentialsId: 'PLATFORM_INFRA_BACKUP_PASSPHRASE', variable: 'BACKUP_PASSPHRASE')
                ]) {
                    sh '''
                        set -e
                        [ -n "$BACKUP_PASSPHRASE" ] || { echo "❌ PLATFORM_INFRA_BACKUP_PASSPHRASE kosong"; exit 1; }
                        [ -f "$PROJECT_DIR/.env.prod" ] || { echo "❌ .env.prod tidak ada di $PROJECT_DIR"; exit 1; }
                        umask 077
                        STAGE="$(mktemp -d "$INFRA_BACKUP_DIR/.work-XXXXXX")"
                        PLAIN="$STAGE/platform-infra-config-$TS.tar.gz"
                        OUT="$INFRA_BACKUP_DIR/platform-infra-config-$TS.tar.gz.gpg"
                        # plaintext hanya ada di STAGE dan selalu dihapus, sukses maupun gagal
                        trap 'gpgconf --kill gpg-agent >/dev/null 2>&1 || true; rm -rf "$STAGE"' EXIT
                        mkdir "$STAGE/meta"

                        # PROD_DATA_DIR dari .env.prod (relatif terhadap PROJECT_DIR bila tidak absolut).
                        DATA_DIR="$(grep -E '^PROD_DATA_DIR=' "$PROJECT_DIR/.env.prod" | tail -n1 | cut -d= -f2-)"
                        DATA_DIR="${DATA_DIR:-./data}"
                        case "$DATA_DIR" in /*) ;; *) DATA_DIR="$PROJECT_DIR/$DATA_DIR" ;; esac
                        # keys/ milik UID 10001 mode 700: user agent tidak dapat masuk, cukup cek dari induknya.
                        DATA_DIR="$(cd "$DATA_DIR" && pwd)"
                        KEYS_DIR="$DATA_DIR/keys"
                        [ -d "$KEYS_DIR" ] || { echo "❌ keystore $KEYS_DIR tidak ada"; exit 1; }

                        JENKINS_VOLUME="$(docker volume ls -q | grep -E '(^|_)jenkins_(data|home)$' | head -1 || true)"

                        {
                            echo "created_at_utc=$TS"
                            echo "host=$(hostname)"
                            echo "platform_commit=$(git -C "$PROJECT_DIR" rev-parse HEAD 2>/dev/null || echo -)"
                            echo "prod_data_dir=$DATA_DIR"
                            echo "jenkins_volume=${JENKINS_VOLUME:--}"
                            echo "docker=$(docker version --format '{{.Server.Version}}' 2>/dev/null || echo -)"
                            echo "compose=$(docker compose version --short 2>/dev/null || echo -)"
                            echo
                            echo "## docker images"
                            docker images --format '{{.Repository}}:{{.Tag}} {{.ID}} {{.Size}}'
                            echo
                            echo "## docker volumes"
                            docker volume ls --format '{{.Name}}'
                            echo
                            echo "## containers"
                            docker ps -a --format '{{.Names}} {{.Image}} {{.Status}}'
                        } > "$STAGE/meta/manifest.txt"

                        MOUNTS="-v $STAGE/meta:/src/meta:ro"
                        add_mount() {
                            if [ -e "$1" ]; then
                                MOUNTS="$MOUNTS -v $1:/src/$2:ro"; echo "  + $1"
                            else
                                echo "  ! lewati (tidak ada): $1"
                            fi
                        }
                        add_mount "$PROJECT_DIR/.env.prod"   platform-service/.env.prod
                        add_mount "$KEYS_DIR"                platform-service/keys
                        add_mount /etc/cloudflared           cloudflared/etc
                        add_mount "$HOME/.cloudflared"       cloudflared/home
                        add_mount "$JENKINS_DIR"             jenkins/opt-jenkins
                        if [ -n "$JENKINS_VOLUME" ]; then
                            MOUNTS="$MOUNTS -v $JENKINS_VOLUME:/src/jenkins/jenkins_home:ro"
                            echo "  + volume $JENKINS_VOLUME"
                        else
                            echo "  ! volume jenkins tidak ditemukan (lewati)"
                        fi

                        # tar jalan sebagai root di container (dapat membaca file root/10001), output ke file
                        # milik user agent. --entrypoint tar: lewati docker-entrypoint.sh bawaan image.
                        docker run --rm --pull never --user 0:0 --entrypoint tar $MOUNTS "$HELPER_IMAGE" \
                            czf - -C /src --exclude=workspace --exclude=caches --exclude=.cache --exclude=war . \
                            > "$PLAIN"
                        tar tzf "$PLAIN" | grep -q '^./platform-service/keys/' \
                            || { echo "❌ keystore tidak ikut di arsip"; exit 1; }

                        # Enkripsi. Passphrase lewat stdin (printf = builtin) → tidak muncul di daftar proses.
                        GNUPGHOME="$STAGE/gnupg"; export GNUPGHOME; mkdir -m 700 "$GNUPGHOME"
                        printf '%s' "$BACKUP_PASSPHRASE" | gpg --batch --yes --quiet --pinentry-mode loopback \
                            --passphrase-fd 0 --symmetric --cipher-algo AES256 -o "$OUT.part" "$PLAIN"

                        # Verifikasi: arsip terenkripsi dapat dibuka dengan passphrase yang sama.
                        printf '%s' "$BACKUP_PASSPHRASE" | gpg --batch --quiet --pinentry-mode loopback \
                            --passphrase-fd 0 -d "$OUT.part" | tar tzf - >/dev/null
                        mv "$OUT.part" "$OUT"

                        (cd "$INFRA_BACKUP_DIR" && sha256sum "$(basename "$OUT")" > "$(basename "$OUT").sha256")
                        ls -lh "$OUT"
                        echo "🔒 arsip config terenkripsi (plaintext dihapus)"
                    '''
                }
            }
        }

        stage('Backup Images') {
            when { expression { env.DO_IMAGES == 'true' } }
            steps {
                echo "🐳 docker save image non-built..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    sh '''
                        set -e
                        OUT="$INFRA_BACKUP_DIR/platform-infra-images-$TS.tar.gz"
                        CANDIDATES="$INFRA_BACKUP_DIR/.images-$TS.txt"
                        trap 'rm -f "$CANDIDATES" "$OUT.tar"' EXIT

                        {
                            (cd "$PROJECT_DIR" && $PROD_COMPOSE --profile tooling config --images) || true
                            [ -f "$JENKINS_DIR/docker-compose.yml" ] && (cd "$JENKINS_DIR" && docker compose config --images) || true
                            # base image Dockerfile (agar dapat build ulang tanpa registry)
                            grep -hiE '^FROM ' "$PROJECT_DIR/Dockerfile" "$PROJECT_DIR/web/Dockerfile" "$JENKINS_DIR/Dockerfile" 2>/dev/null \
                                | awk '{print $2}' || true
                        } | sort -u \
                          | grep -vE '^(platform-service-prod/|jenkins-)' \
                          | grep -vF '$' > "$CANDIDATES" || true

                        IMAGES=""
                        echo "Image yang di-save:"
                        while read -r img; do
                            [ -n "$img" ] || continue
                            # Dengan BuildKit, base image FROM hanya ada di build cache → tarik dulu.
                            docker image inspect "$img" >/dev/null 2>&1 || docker pull -q "$img" >/dev/null 2>&1 || true
                            if docker image inspect "$img" >/dev/null 2>&1; then
                                IMAGES="$IMAGES $img"; echo "  + $img"
                            else
                                echo "  ! tidak ada di host dan gagal di-pull, lewati: $img"
                            fi
                        done < "$CANDIDATES"

                        [ -n "$IMAGES" ] || { echo "❌ tidak ada image untuk di-save"; exit 1; }

                        # save ke file dulu (bukan pipe) agar kegagalan docker save tidak menghasilkan arsip rusak
                        docker save -o "$OUT.tar" $IMAGES
                        gzip -c "$OUT.tar" > "$OUT.part"
                        mv "$OUT.part" "$OUT"

                        (cd "$INFRA_BACKUP_DIR" && sha256sum "$(basename "$OUT")" > "$(basename "$OUT").sha256")
                        ls -lh "$OUT"
                    '''
                }
            }
        }

        stage('Upload to FTP Server') {
            steps {
                echo "📤 Upload arsip infra ke FTP..."
                withCredentials([
                    string(credentialsId: 'FTP_HOST', variable: 'FTP_HOST'),
                    string(credentialsId: 'FTP_PORT', variable: 'FTP_PORT'),
                    string(credentialsId: 'FTP_USER', variable: 'FTP_USER'),
                    string(credentialsId: 'FTP_PASS', variable: 'FTP_PASS'),
                    string(credentialsId: 'PLATFORM_FTP_REMOTE_DIR', variable: 'FTP_REMOTE_DIR')
                ]) {
                    sh(ftpFn() + '''
                        set -e
                        CMDS="mkdir -p -f $FTP_REMOTE_DIR/infra
cd $FTP_REMOTE_DIR/infra"
                        for f in "$INFRA_BACKUP_DIR/platform-infra-config-$TS.tar.gz.gpg" \
                                 "$INFRA_BACKUP_DIR/platform-infra-images-$TS.tar.gz"; do
                            [ -f "$f" ] || continue
                            n="$(basename "$f")"
                            CMDS="$CMDS
put $f -o $n
put $f.sha256 -o $n.sha256"
                            echo "  ↑ $n (+ .sha256)"
                        done
                        CMDS="$CMDS
cls -l platform-infra-*-$TS.*"

                        ftp_run "$CMDS"
                        echo "✅ Upload ke FTP berhasil"
                    ''')
                }
            }
        }

        stage('Cleanup Old Backups') {
            steps {
                echo "🧹 Hapus arsip infra lama (lokal + FTP)..."
                withCredentials([
                    string(credentialsId: 'FTP_HOST', variable: 'FTP_HOST'),
                    string(credentialsId: 'FTP_PORT', variable: 'FTP_PORT'),
                    string(credentialsId: 'FTP_USER', variable: 'FTP_USER'),
                    string(credentialsId: 'FTP_PASS', variable: 'FTP_PASS'),
                    string(credentialsId: 'PLATFORM_FTP_REMOTE_DIR', variable: 'FTP_REMOTE_DIR')
                ]) {
                    sh(ftpFn() + '''
                        set -e
                        LOCAL_KEEP="${LOCAL_KEEP:-2}"
                        FTP_KEEP="${FTP_KEEP:-4}"
                        case "$LOCAL_KEEP" in ''|*[!0-9]*|0) echo "LOCAL_KEEP harus angka >= 1"; exit 1;; esac
                        case "$FTP_KEEP"   in ''|*[!0-9]*|0) echo "FTP_KEEP harus angka >= 1"; exit 1;; esac

                        # config terenkripsi (.tar.gz.gpg), images tidak (.tar.gz)
                        for kind in config images; do
                            if [ "$kind" = config ]; then EXT="tar.gz.gpg"; EXT_RE="tar[.]gz[.]gpg"
                            else EXT="tar.gz"; EXT_RE="tar[.]gz"; fi

                            # Lokal — nama memuat timestamp UTC → urutan nama = urutan waktu.
                            ls -1 "$INFRA_BACKUP_DIR"/platform-infra-$kind-*.$EXT 2>/dev/null | sort -r \
                                | tail -n +"$((LOCAL_KEEP + 1))" | while read -r f; do
                                    echo "  - lokal: $(basename "$f")"; rm -f "$f" "$f.sha256"
                                done

                            # FTP
                            LIST="$(ftp_run "cd $FTP_REMOTE_DIR/infra
cls -1 platform-infra-$kind-*.$EXT" 2>/dev/null || true)"
                            LIST="$(echo "$LIST" | grep -E "^platform-infra-$kind-.*[.]$EXT_RE$" | sort -r || true)"
                            TOTAL="$(echo "$LIST" | grep -c . || true)"
                            echo "📊 FTP $kind: $TOTAL arsip (simpan $FTP_KEEP)"
                            [ "$TOTAL" -gt "$FTP_KEEP" ] || continue

                            RM_CMDS="cd $FTP_REMOTE_DIR/infra"
                            for f in $(echo "$LIST" | tail -n +"$((FTP_KEEP + 1))"); do
                                echo "  - FTP: $f"
                                RM_CMDS="$RM_CMDS
rm -f $f $f.sha256"
                            done
                            ftp_run "$RM_CMDS"
                        done
                        echo "✅ Cleanup selesai"
                    ''')
                }
            }
        }
    }

    post {
        success {
            echo "✅ Backup infra platform-service ($env.TS) + upload FTP berhasil."
        }
        failure {
            echo "❌ Backup infra platform-service gagal. Lihat log stage yang merah."
        }
        always {
            // Dijaga: bila Prepare gagal sebelum INFRA_BACKUP_DIR terisi, jangan menyentuh path lain.
            sh '[ -n "$INFRA_BACKUP_DIR" ] && rm -rf "$INFRA_BACKUP_DIR"/.work-* "$INFRA_BACKUP_DIR"/*.part 2>/dev/null || true'
        }
    }
}
