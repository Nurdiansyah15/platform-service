// Deploy produksi platform-service ke server lewat Jenkins agent di server itu sendiri.
//
// Prasyarat di agent (lihat docs/operations.md § Deployment):
//   - repo sudah di-clone di PROJECT_DIR (mis. /opt/platform/platform-service) + .env.prod terisi
//   - instalasi awal sudah dilakukan manual: make prod-up, make prod-migrate, make prod-seed,
//     make prod-seed NAME=platform-admin
//   - user agent anggota grup docker & punya akses tulis ke PROJECT_DIR
//
// Credentials Jenkins:
//   SSH_ID                 SSH private key yang punya akses baca ke repo GitHub
//   PLATFORM_PROJECT_DIR   (secret text) path repo di server, mis. /opt/platform/platform-service
//
// Urutan: update kode → build image → backup DB → migrasi → seeder console-solution → deploy →
// health check. Build dijalankan sebelum backup/migrasi agar bila build gagal, DB dan container
// lama tidak tersentuh.

pipeline {
    agent { label 'platform-server-agent' }

    options {
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '20'))
        timeout(time: 45, unit: 'MINUTES')
    }

    parameters {
        booleanParam(name: 'SKIP_BACKUP', defaultValue: false, description: 'Lewati make prod-backup sebelum migrasi (tidak disarankan)')
        booleanParam(name: 'SKIP_MIGRATION', defaultValue: false, description: 'Lewati make prod-migrate dan seeder console-solution')
    }

    environment {
        GIT_BRANCH_DEPLOY = "main"
        PROD_COMPOSE      = "docker compose --env-file .env.prod -f docker-compose.prod.yml"
        BACKUP_KEEP       = "7"
    }

    stages {

        stage('Check SSH Access to GitHub') {
            steps {
                echo "🔍 Memeriksa koneksi SSH ke GitHub..."
                sshagent(credentials: ['SSH_ID']) {
                    sh 'ssh -o StrictHostKeyChecking=accept-new -T git@github.com || true'
                }
            }
        }

        stage('Update Project Source Code') {
            steps {
                echo "📥 Update kode project..."
                sshagent(credentials: ['SSH_ID']) {
                    withCredentials([
                        string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                    ]) {
                        script {
                            env.PREV_COMMIT = sh(
                                returnStdout: true,
                                script: 'git -C "$PROJECT_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown'
                            ).trim()
                        }
                        // .env.prod, data/, backups/ di-.gitignore → tidak tersentuh reset --hard.
                        sh '''
                            git config --global --add safe.directory "$PROJECT_DIR"
                            cd "$PROJECT_DIR"
                            [ -f .env.prod ] || { echo "❌ .env.prod tidak ada di $PROJECT_DIR"; exit 1; }

                            git fetch --all --prune
                            git reset --hard "origin/$GIT_BRANCH_DEPLOY"
                            echo "Commit: $PREV_COMMIT → $(git rev-parse --short HEAD)"
                            git log -1 --oneline
                        '''
                    }
                }
            }
        }

        stage('Build Images') {
            steps {
                echo "🔨 Build image app, worker, migrate, seeder, web..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    sh '''
                        cd "$PROJECT_DIR"
                        make prod-build
                    '''
                }
            }
        }

        stage('Backup Database') {
            when { expression { !params.SKIP_BACKUP } }
            steps {
                echo "💾 Backup DB (pg_dump)..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    sh '''
                        cd "$PROJECT_DIR"
                        make prod-backup BACKUP_ARGS="--keep $BACKUP_KEEP"
                        ls -1t backups/platform-prod-data-*.tar.gz | head -1
                    '''
                }
            }
        }

        stage('Run Database Migrations') {
            when { expression { !params.SKIP_MIGRATION } }
            steps {
                echo "📦 Migrasi DB + seeder console-solution..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    // console-solution idempotent: memutakhirkan permission platform & role company_admin.
                    sh '''
                        cd "$PROJECT_DIR"
                        make prod-migrate
                        make prod-migrate CMD=status
                        make prod-seed NAME=console-solution
                    '''
                }
            }
        }

        stage('Deploy') {
            steps {
                echo "🐳 Deploy app, worker, web..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    // postgres sengaja tidak di-recreate; bila belum jalan, compose menyalakannya lewat depends_on.
                    // --wait menunggu healthcheck app (/healthz) dan web.
                    sh '''
                        cd "$PROJECT_DIR"
                        make prod-deploy
                    '''
                }
            }
        }

        stage('Health Check') {
            steps {
                echo "🩺 Cek /healthz app & status container..."
                withCredentials([
                    string(credentialsId: 'PLATFORM_PROJECT_DIR', variable: 'PROJECT_DIR')
                ]) {
                    sh '''
                        cd "$PROJECT_DIR"

                        ok=0
                        for i in $(seq 1 30); do
                            if $PROD_COMPOSE exec -T app wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1; then
                                ok=1; break
                            fi
                            echo "menunggu app... ($i/30)"; sleep 5
                        done
                        if [ "$ok" != 1 ]; then
                            echo "❌ app tidak sehat"; $PROD_COMPOSE logs --tail=100 app; exit 1
                        fi
                        echo "✅ app /healthz OK"

                        if ! $PROD_COMPOSE ps --status running --services | grep -qx worker; then
                            echo "❌ worker tidak berjalan"; $PROD_COMPOSE logs --tail=100 worker; exit 1
                        fi
                        echo "✅ worker berjalan"

                        $PROD_COMPOSE ps
                    '''
                }
            }
        }
    }

    post {
        always {
            echo "🧹 Membersihkan Docker build cache & dangling images..."
            sh 'docker image prune -f || true'
            sh 'docker builder prune -f --filter "until=72h" || true'
        }
        success {
            echo "✅ platform-service berhasil di-deploy (${env.PREV_COMMIT} → origin/${env.GIT_BRANCH_DEPLOY})."
        }
        failure {
            echo """❌ Deploy platform-service gagal. Lihat log stage yang merah.
Rollback kode: cd \$PROJECT_DIR && git reset --hard ${env.PREV_COMMIT} && make prod-build && make prod-deploy
Migrasi TIDAK di-rollback otomatis. Bila perlu restore data: make prod-restore FILE=backups/<arsip sebelum deploy>.tar.gz"""
        }
    }
}
