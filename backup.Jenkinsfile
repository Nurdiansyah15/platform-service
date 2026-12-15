// Backup harian database produksi platform-service → upload ke FTP.
//
// Satu arsip berisi DB (pg_dump) + manifest, dibuat `make prod-backup` (scripts/data-backup.sh).
// Restore: make prod-restore FILE=backups/<arsip>.
// Keystore JWT dan .env.prod (secret) TIDAK ada di arsip ini; keduanya di infra-backup.Jenkinsfile.
//
// Prasyarat di agent:
//   - repo + .env.prod di PROJECT_DIR, user agent anggota grup docker
//   - lftp terpasang: sudo apt install -y lftp
//
// Credentials Jenkins:
//   PLATFORM_PROJECT_DIR      (secret text) sama dengan job deploy
//   FTP_HOST / FTP_PORT / FTP_USER / FTP_PASS  (secret text) server FTP backup
//   PLATFORM_FTP_REMOTE_DIR   (secret text) folder tujuan di FTP, mis. /backup/platform-prod
//
// Retensi:
//   - lokal: --keep LOCAL_KEEP (berlaku untuk semua arsip platform-prod-data-*, termasuk yang
//     dibuat job deploy / manual)
//   - FTP  : simpan FTP_KEEP arsip terbaru (+ .sha256), sisanya dihapus

def ftpFn() {
    // ftp_run "<perintah lftp>" — password lewat env LFTP_PASSWORD (--env-password), tidak muncul
    // di argumen proses.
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
    agent { label 'platform-server-agent' }

    triggers {
        // Setiap hari ± 02:00 WIB. Trigger terdaftar setelah job jalan pertama kali.
        cron('TZ=Asia/Jakarta\nH 2 * * *')
    }

    options {
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '30'))
        timeout(time: 60, unit: 'MINUTES')
    }

    parameters {
        string(name: 'LOCAL_KEEP', defaultValue: '7', description: 'Jumlah arsip backup yang disimpan di server')
        string(name: 'FTP_KEEP', defaultValue: '14', description: 'Jumlah arsip backup yang disimpan di FTP')
    }

    stages {

        stage('Backup Database') {
            steps {
                echo "💾 Backup DB (pg_dump)..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    script {
                        env.BACKUP_FILE = sh(
                            returnStdout: true,
                            script: '''
                                set -e
                                # Build pertama: parameter belum terdaftar → env kosong, pakai default.
                                LOCAL_KEEP="${LOCAL_KEEP:-7}"
                                case "$LOCAL_KEEP" in ''|*[!0-9]*|0) echo "LOCAL_KEEP harus angka >= 1" >&2; exit 1;; esac
                                cd "$PROJECT_DIR"
                                [ -f .env.prod ] || { echo ".env.prod tidak ada di $PROJECT_DIR" >&2; exit 1; }

                                # Log make ke stderr agar stdout hanya berisi path arsip.
                                make prod-backup BACKUP_ARGS="--keep $LOCAL_KEEP" >&2

                                ARCHIVE="$(ls -1t "$PROJECT_DIR"/backups/platform-prod-data-*.tar.gz | head -1)"
                                (cd "$(dirname "$ARCHIVE")" && sha256sum -c "$(basename "$ARCHIVE").sha256" >&2)
                                echo "$ARCHIVE"
                            '''
                        ).trim()
                    }
                    echo "✅ Backup selesai → ${env.BACKUP_FILE}"
                    sh 'ls -lh "$BACKUP_FILE" "$BACKUP_FILE.sha256"'
                }
            }
        }

        stage('Upload to FTP Server') {
            steps {
                echo "📤 Upload arsip + .sha256 ke FTP..."
                withCredentials([
                    string(credentialsId: 'FTP_HOST', variable: 'FTP_HOST'),
                    string(credentialsId: 'FTP_PORT', variable: 'FTP_PORT'),
                    string(credentialsId: 'FTP_USER', variable: 'FTP_USER'),
                    string(credentialsId: 'FTP_PASS', variable: 'FTP_PASS'),
                    string(credentialsId: 'PLATFORM_FTP_REMOTE_DIR', variable: 'FTP_REMOTE_DIR')
                ]) {
                    sh(ftpFn() + '''
                        set -e
                        FILENAME="$(basename "$BACKUP_FILE")"
                        ftp_run "mkdir -p -f $FTP_REMOTE_DIR/data
cd $FTP_REMOTE_DIR/data
put $BACKUP_FILE -o $FILENAME
put $BACKUP_FILE.sha256 -o $FILENAME.sha256
cls -l $FILENAME $FILENAME.sha256"
                        echo "✅ Upload ke FTP berhasil: $FILENAME (+ .sha256)"
                    ''')
                }
            }
        }

        stage('Cleanup Old FTP Backups') {
            steps {
                echo "🧹 Hapus arsip lama di FTP..."
                withCredentials([
                    string(credentialsId: 'FTP_HOST', variable: 'FTP_HOST'),
                    string(credentialsId: 'FTP_PORT', variable: 'FTP_PORT'),
                    string(credentialsId: 'FTP_USER', variable: 'FTP_USER'),
                    string(credentialsId: 'FTP_PASS', variable: 'FTP_PASS'),
                    string(credentialsId: 'PLATFORM_FTP_REMOTE_DIR', variable: 'FTP_REMOTE_DIR')
                ]) {
                    sh(ftpFn() + '''
                        set -e
                        FTP_KEEP="${FTP_KEEP:-14}"
                        case "$FTP_KEEP" in ''|*[!0-9]*|0) echo "FTP_KEEP harus angka >= 1"; exit 1;; esac

                        LIST="$(ftp_run "cd $FTP_REMOTE_DIR/data
cls -1 platform-prod-data-*.tar.gz" 2>/dev/null || true)"
                        # Nama file memuat timestamp UTC (YYYYMMDDTHHMMSSZ) → urutan nama = urutan waktu.
                        LIST="$(echo "$LIST" | grep -E '^platform-prod-data-.*[.]tar[.]gz$' | sort -r || true)"
                        TOTAL="$(echo "$LIST" | grep -c . || true)"
                        echo "📊 Total arsip di FTP: $TOTAL (simpan $FTP_KEEP)"
                        if [ "$TOTAL" -le "$FTP_KEEP" ]; then
                            echo "ℹ️  Tidak ada yang perlu dihapus"
                            exit 0
                        fi

                        RM_CMDS="cd $FTP_REMOTE_DIR/data"
                        for f in $(echo "$LIST" | tail -n +"$((FTP_KEEP + 1))"); do
                            echo "  - hapus: $f (+ .sha256)"
                            RM_CMDS="$RM_CMDS
rm -f $f $f.sha256"
                        done
                        ftp_run "$RM_CMDS"
                        echo "✅ FTP cleanup selesai"
                    ''')
                }
            }
        }
    }

    post {
        success {
            echo "✅ Backup harian platform-service + upload ke FTP berhasil → ${env.BACKUP_FILE}"
        }
        failure {
            echo "❌ Backup atau upload platform-service gagal. Lihat log stage yang merah."
        }
    }
}
