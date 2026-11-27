# Frontend workspace (UI lab)

UI ini adalah workspace privat untuk eksperimen dan pemantauan, bukan situs publik: `index.html` memakai `noindex` dan `robots.txt` menolak semua crawler. Penjelasan publik tentang proyek (landing page, animasi, dokumentasi konsep) ada di proyek terpisah `../web` dan dideploy sendiri ke Vercel.

Build: `npm run build`, lalu deploy seluruh `dist` (SPA: semua rute non-file diarahkan ke `index.html`). Biasanya UI ini tidak perlu dideploy terpisah karena binary Go sudah menyertakannya (`ARL_SERVE_UI=true`).

Prinsip UI: ringan untuk dijalankan berdampingan dengan layanan lain. Tidak ada animasi dekoratif yang berjalan terus-menerus; polling menyesuaikan diri (interval melebar saat data tidak berubah, berhenti saat tab tersembunyi) dan server menjawab `304 Not Modified` untuk data yang sama.


## Environment

Di `frontend/.env` untuk development atau environment build frontend di Vercel:

```dotenv
# Hanya diperlukan jika gateway WebSocket memakai hostname berbeda dari frontend.
VITE_LAB_WS_URL=wss://YOUR-SYNC-DOMAIN/api/agent-lab/ws
```

Jika HTTPS dan WebSocket dilayani dari domain yang sama, variabel ini boleh dihilangkan; aplikasi memakai `wss://lab.vicoworks.com/api/agent-lab/ws`. Development memakai proxy Vite ke `127.0.0.1:8000`. Tidak perlu variabel SEO tambahan. Variabel `VITE_*` masuk ke JavaScript publik dan memerlukan build ulang saat diubah.

Di `.env` backend SYNC (root project, working directory binary Go):

```dotenv
NEON_DB_URL=postgresql://USER:PASSWORD@YOUR-NEON-POOLER/neondb?sslmode=require
ARL_ADDR=127.0.0.1:8000
ARL_AUTH_TOKEN=GANTI_DENGAN_TOKEN_ACAK_PANJANG
ARL_ALLOWED_ORIGINS=https://lab.vicoworks.com
ARL_SQS_QUEUE_URL=https://sqs.ap-southeast-1.amazonaws.com/ACCOUNT/QUEUE
AWS_REGION=ap-southeast-1
ARL_DB_MAX_CONNS=4
ARL_MAX_HTTP=48
ARL_MAX_WS=100
```

Isi Queue URL hasil deployment jika menggunakan worker Lambda/SQS. Untuk worker lokal tanpa SQS, kosongkan `ARL_SQS_QUEUE_URL` dan jalankan proses worker. Tambahkan origin localhost atau preview Vercel yang digunakan secara eksplisit jika dibutuhkan.

Environment worker ASYNC/Lambda atau worker lokal:

```dotenv
NEON_DB_URL=postgresql://USER:PASSWORD@YOUR-NEON-POOLER/neondb?sslmode=require
ARL_WORKER_CONCURRENCY=4
ARL_DB_MAX_CONNS=2
OPENROUTER_API_KEY=
OPENAI_API_KEY=
GROQ_API_KEY=
# Hanya jika menggunakan endpoint lokal/OpenAI-compatible yang terjangkau worker:
ARL_LOCAL_BASE_URL=http://localhost:11434/v1
```

Isi key hanya untuk provider yang dipakai. Backend SYNC tidak membutuhkan provider key jika model calls dijalankan oleh worker terpisah. Jangan masukkan database URL, owner token, provider key, atau kredensial AWS ke frontend/VITE_*. Konfigurasi lengkap backend tersedia di `../.env.example` dan `../DEPLOYMENT.md`.

## Routing hosting


## Routing hosting

Untuk Vercel, pilih Root Directory `frontend`, build `npm run build`, Output Directory `dist`. Salin `vercel.json.example` menjadi `vercel.json` dan ganti `YOUR-SYNC-DOMAIN` dengan hostname gateway HTTPS yang nyata. Vercel memeriksa filesystem sebelum menerapkan rewrites, jadi aset tetap dilayani langsung dan rute lain jatuh ke `index.html`.

Untuk nginx/static hosting lain: layani file yang ada terlebih dahulu, fallback rute lain ke `/index.html`, dan proxy `/api/` ke backend dengan dukungan WebSocket/SSE seperti konfigurasi deployment backend. Jangan mengatur `Cache-Control: no-store` untuk `/api/`: respons GET membawa `ETag` dan `Cache-Control: private, no-cache` agar browser dapat memvalidasi ulang dengan `304`.
