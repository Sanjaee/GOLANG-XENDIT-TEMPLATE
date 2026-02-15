# Go-Xendit Payment Gateway

Backend **Golang + Gin + GORM (PostgreSQL)** untuk integrasi Xendit.

- **Hosted Checkout (Payment Link)** — redirect ke **checkout.xendit.co** (Transfer Bank, E-Wallet, QRIS, dll. pilih di halaman Xendit)
- **Tanpa webhook** — status diambil manual via API (GET invoice / payment request)

---

## Hosted Checkout (disarankan)

1. Client → `POST /api/checkout` (body: `reference_id`, `amount`, `description`)
2. Backend → panggil Xendit **POST /v2/invoices** (Payment Link)
3. Simpan ke DB, return **checkout_url** (invoice_url)
4. Frontend **redirect** ke `checkout_url` → user bayar di halaman Xendit
5. Client → `GET /api/status/:reference_id` → backend panggil GET invoice, update DB, return status

---

## Flow Payment Request v3 (per channel)

1. Client → `POST /api/payment/create` (dengan channel_code)
2. Backend → Xendit Create Payment Request v3
3. Client → `GET /api/status/:reference_id` atau `GET /api/payment/check/:reference_id` untuk cek status

---

## Model Payment (GORM)

```go
type Payment struct {
	ID               uint
	ReferenceID      string    `gorm:"uniqueIndex;not null"`
	PaymentRequestID string
	ChannelCode      string
	Type             string
	Currency         string
	Amount           float64
	Status           string
	CheckoutURL      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
```

---

## API

| Method | Path | Keterangan |
|--------|------|------------|
| **POST** | **`/api/checkout`** | **Hosted Checkout**: body `reference_id`, `amount`, `description` → return `checkout_url` (redirect ke checkout.xendit.co) |
| **GET** | **`/api/status/:reference_id`** | Cek status (invoice + payment request), update DB, return status terbaru |
| POST | `/api/payment/create` | Payment Request v3 (per channel); response `checkout_url`, `status` |
| GET | `/api/payment/check/:reference_id` | Cek status Payment Request v3 saja |
| GET | `/api/payment/:reference_id` | Status dari DB saja |
| GET | `/api/payments` | Daftar payment (riwayat) |
| GET | `/api/payment-methods` | Daftar channel code |
| GET | `/api/products` | Daftar produk dummy |

---

## Channel Code (Indonesia)

| Metode              | Channel Code |
|---------------------|--------------|
| Credit/Debit Card   | CARDS        |
| OVO                 | OVO          |
| DANA                | DANA         |
| ShopeePay           | SHOPEEPAY    |
| LinkAja             | LINKAJA      |
| QRIS                | QRIS        |
| Virtual Account BCA | BCA          |
| Virtual Account BNI | BNI          |
| Virtual Account BRI  | BRI          |
| Mandiri VA          | MANDIRI      |

---

## Cara Jalanin

### Docker Compose

```bash
# Set .env: XENDIT_SECRET_KEY, BASE_URL (opsional)
docker-compose up --build
```

Buka **http://localhost:8080**.

### Lokal

1. PostgreSQL dengan db `xendit`.
2. Copy `.env.example` → `.env`, isi `DATABASE_URL` dan `XENDIT_SECRET_KEY`.
3. Dari **root project** (yang ada `be/`, `fe/`):

   ```bash
   go mod tidy
   go run ./be/main.go
   ```

---

## Kelebihan Tanpa Callback

- Tidak perlu expose webhook URL ke internet
- Cocok untuk internal tools / development
- Frontend bisa polling tiap 5–10 detik ke `/api/payment/check/:reference_id`

---

## Environment

- `DATABASE_URL` — PostgreSQL connection string
- `XENDIT_SECRET_KEY` — **wajib**
- `BASE_URL` — opsional, untuk redirect URL ke frontend
- `PORT` — default 8080
