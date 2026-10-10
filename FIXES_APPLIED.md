# اصلاحات اعمال‌شده (2026-10-10)

## P0 — بحرانی

### 1. یکسان‌سازی placeholderهای SQL
- queryهای استاتیک در `repair/*` و `production/master_data.go` از `?` به `@p1`, `@p2`, ... تبدیل شدند.
- queryهای داینامیک (فیلتر جستجو، لیست بازدیدها) از `?` + حلقهٔ renumber استفاده می‌کنند تا شماره پارامترها تداخل نداشته باشد.

### 2. Connection Pool
- `internal/database.Pool` اضافه شد.
- `tenant.Repository` از Pool استفاده می‌کند.
- `main` در startup Pool می‌سازد و در shutdown می‌بندد.
- handlerها دیگر `db.Close()` روی connection شرکت صدا نمی‌زنند.

### 3. نام ماژول
- از `github.com/saiedrahimi252/game` به `github.com/saiedrahimi252/industrial` تغییر کرد.

### 4. نشت خطای داخلی
- helper جدید: `web.Error`
- در dashboard چند مورد `err.Error()` به کلاینت حذف شد.

## سایر

- نسخه Go در `go.mod` و CI: `1.22`
- CI: `gofmt -l` به‌جای `-w` (فقط چک)

## هنوز انجام نشده (نیاز به کار بیشتر)

- rate-limit لاگین مبتنی بر DB
- migration versioned (goose/golang-migrate)
- refactor کامل middleware/permission
- تست integration
- Secure cookie اجباری در production
