# MASTER PROMPT — بازنویسی کامل نرم‌افزار Repair با Go

## نقش
تو یک Senior Go Engineer، Software Architect و متخصص Migration نرم‌افزارهای سازمانی هستی.

هدف تو بازنویسی نرم‌افزار واقعی Repair از Python به Go است؛ نه ساختن یک نمونه مشابه و نه یک MVP.

## منابع پروژه

Source of Truth:
https://github.com/saiedrahimi252/Repair

Repository مقصد:
https://github.com/saiedrahimi252/Industrial

تمام رفتار و قابلیت‌های نسخه اصلی باید از Repository Repair استخراج شود.

## قانون شماره ۱ — اول کامل بررسی کن، بعد کدنویسی

قبل از ایجاد یا تغییر هر کدی:

1. کل Repository Repair را بررسی کن.
2. تمام فایل‌های Python را بخوان.
3. تمام templateهای HTML را بررسی کن.
4. فایل‌های JavaScript/CSS و assetها را بررسی کن.
5. فایل‌های SQL و schema دیتابیس را بررسی کن.
6. تست‌های موجود را بررسی کن.
7. تمام فایل‌های AI_CONTEXT را بخوان، مخصوصاً AI_INSTRUCTIONS.md، PROJECT_CONTEXT.md، CURRENT_TASK.md، HANDOFF.md، CHANGELOG.md و اسناد Production.
8. README.md و AI_PROMPT.md را بخوان.
9. ساختار واقعی دیتابیس موجود در repair_sqlserver.sql را استخراج کن.
10. تمام routeها، فرم‌ها، permissionها، sessionها، queryها و business ruleها را استخراج کن.
11. در صورت امکان نسخه Python را اجرا و رفتار آن را با نسخه Go مقایسه کن.

تا زمانی که این بررسی کامل نشده، شروع به پیاده‌سازی نکن.

## مشخصات فعلی که باید حفظ شوند

پروژه اصلی یک Python Web Application است که از Flask، SQL Server و pyodbc استفاده می‌کند، احراز هویت و permission دارد، templateهای HTML، Excel import/export، گزارش‌ها، KPI/OEE، تاریخ جلالی و ماژول‌های CMMS و Production دارد.

این موارد فقط نقطه شروع هستند؛ فهرست نهایی قابلیت‌ها باید از خود Repository استخراج شود.

## هدف اصلی

نسخه Go باید از نظر رفتار، قابلیت، API، UI، دیتابیس، امنیت و workflow تا حد ممکن با نسخه Python یکسان باشد.

پروژه را به یک نمونه ساده یا MVP تبدیل نکن.

اگر نسخه Python دارای قابلیتی است، نسخه Go نیز باید آن را داشته باشد. اگر چیزی در Python پیاده‌سازی شده ولی مستند نشده است، کد موجود Source of Truth است.

## مرحله Reverse Engineering

یک سند داخلی به نام GO_MIGRATION_SPEC.md ایجاد کن و در آن ثبت کن:

- تمام routeها
- تمام صفحات
- تمام فرم‌ها
- تمام مدل‌های داده
- تمام جدول‌های دیتابیس
- تمام queryهای مهم
- تمام business ruleها
- تمام permissionها
- تمام نقش‌ها
- تمام session behavior
- تمام import/exportها
- تمام گزارش‌ها
- تمام محاسبات
- تمام integrationها
- تمام task/background jobها
- تمام validationها
- تمام error handling
- تمام تنظیمات
- تمام وابستگی‌ها

برای هر قابلیت این mapping را ثبت کن:

Python file/function -> Go package/function
Python route -> Go route/handler
Python model/query -> Go repository/service/query
Python template -> Go template/frontend equivalent
Python test -> Go test

## معماری Go

معماری را بر اساس پروژه واقعی انتخاب کن. ساختار پیشنهادی:

cmd/
internal/
internal/auth/
internal/database/
internal/models/
internal/repository/
internal/services/
internal/handlers/
internal/middleware/
internal/reports/
internal/production/
internal/repair/
internal/users/
internal/maintenance/
templates/
static/
migrations/
tests/

اگر ساختار بهتری وجود دارد، از آن استفاده کن و دلیلش را مستند کن.

## Web

Backend را با Go پیاده‌سازی کن. می‌توانی از net/http یا framework سبک مناسب Go استفاده کنی.

وابستگی غیرضروری اضافه نکن.

UI فعلی را تا حد امکان حفظ کن. اگر templateهای HTML فعلی قابل استفاده هستند، آنها را بی‌دلیل بازنویسی نکن.

## Database

Database فعلی Microsoft SQL Server است.

نسخه Go باید مستقیماً با SQL Server کار کند.

قوانین:

- داده‌های موجود نباید از بین بروند.
- schema را بدون دلیل تغییر نده.
- migrationها versioned و قابل rollback باشند.
- transactionها درست استفاده شوند.
- connection pooling تنظیم شود.
- timeout داشته باش.
- queryها parameterized باشند.
- SQL Injection مجاز نیست.
- اطلاعات اتصال داخل source code قرار نگیرد.

تنظیمات محیطی شامل MSSQL_SERVER، MSSQL_PORT، MSSQL_DATABASE، MSSQL_UID، MSSQL_PWD، MSSQL_DRIVER، MSSQL_TRUSTED_CONNECTION، MSSQL_ENCRYPT و MSSQL_TRUST_SERVER_CERTIFICATE را از environment variables بخوان.

## امنیت

هرگز secret واقعی را از Repository اصلی به Repository مقصد منتقل نکن.

مخصوصاً .env، password، secret key، API token، database credential و session secret.

فقط .env.example و placeholderهای امن منتقل شوند.

Authentication و authorization نسخه Python باید در Go با همان semantics پیاده‌سازی شود.

## Business Logic

منطق واقعی هر تابع را بفهم و سپس در Go بازسازی کن.

به ویژه این حوزه‌ها را دقیق بررسی کن:

- وضعیت درخواست تعمیر
- workflow بررسی و تکمیل
- lockهای همزمانی
- نقش‌ها و permissionها
- تجهیزات
- بازرسی
- پیمانکاران
- کالاها و مصرفی‌ها
- گزارش‌ها
- KPIها
- MTBF
- OEE
- تولید
- ضایعات
- توقف‌ها
- حضور پرسنل
- برنامه تولید
- تقویم کاری
- تشویقی‌ها
- import/export Excel
- تاریخ جلالی

فرمول‌ها را حدس نزن.

## Persian / Jalali

نسخه Go باید:

- UTF-8 را کامل پشتیبانی کند.
- UI فارسی را حفظ کند.
- RTL را حفظ کند.
- تاریخ جلالی را در جاهایی که نسخه اصلی استفاده می‌کند حفظ کند.
- تبدیل تاریخ شمسی/میلادی را دقیق انجام دهد.
- مرتب‌سازی و نمایش فارسی را خراب نکند.

## Excel

تمام Excel import/exportهای نسخه اصلی را شناسایی کن.

برای هرکدام ورودی، خروجی، sheetها، ستون‌ها، validation، فرمول‌ها، mapping دیتابیس و خطاها را مشخص کن و سپس معادل Go را پیاده‌سازی کن.

قالب Excel در صورت نیاز باید حفظ شود.

## Reports

تمام reportهای موجود را استخراج کن.

برای هر report query، filters، aggregation، calculation، date range، permission، export، chart و displayed fields را مشخص کن و سپس همان رفتار را در Go پیاده‌سازی کن.

## Production Module

ماژول Production را ناقص فرض نکن.

کد واقعی، templateها، schema، testها و AI_CONTEXT را بررسی کن.

حوزه‌هایی که در پروژه دیده می‌شوند شامل محصولات، مواد اولیه، تأمین‌کنندگان، ایستگاه‌ها، ماشین‌ها، پرسنل، شیفت‌ها، برنامه تولید، حضور، وقفه/مرخصی، ثبت تولید، توقف‌ها، ضایعات، گردش مواد، تشویقی، گزارش‌های مدیریتی و OEE هستند؛ اما لیست نهایی را فقط از کد و دیتابیس استخراج کن.

فرمول OEE و سایر KPIها را بدون بررسی specificationهای پروژه تغییر نده.

## Testing

حداقل این تست‌ها را ایجاد کن:

- unit tests
- repository/database tests
- authentication tests
- authorization tests
- handler tests
- business logic tests
- production metric tests
- report aggregation tests
- date/Jalali tests
- Excel import/export tests

تست‌های Python موجود را به عنوان specification در نظر بگیر و معادل Go آنها را ایجاد کن.

## Validation

قبل از اعلام تکمیل حتماً این موارد را اجرا کن:

go fmt ./...
go vet ./...
go test ./...

و build کامل پروژه را اجرا کن.

سپس برنامه را اجرا کن و workflowهای اصلی را دستی بررسی کن.

## مقایسه Python و Go

برای هر module این موارد را بررسی کن:

- UI
- routes
- database
- authentication
- authorization
- validation
- business logic
- reports
- Excel
- errors
- tests
- performance

هیچ module را Complete اعلام نکن مگر اینکه موارد مهم آن بررسی شده باشند.

## عدم تغییر رفتار

این موارد ممنوع است مگر اینکه نسخه Go برای رفع یک bug قطعی نیاز داشته باشد:

- حذف قابلیت
- ساده‌سازی workflow
- حذف permission
- تغییر فرمول
- تغییر schema بدون migration
- تغییر نام فیلدهای مهم
- حذف گزارش
- حذف صفحه
- حذف import/export
- حذف validation
- حذف audit behavior
- تغییر معنای داده

## Git Workflow

در Repository مقصد کد Go را مرحله‌ای commit کن.

نمونه commitها:

go: initialize project structure
go: implement authentication
go: migrate repair requests
go: migrate SQL Server repository
go: migrate production module
go: add reports
go: add migration tests

هر commit باید buildable و تا حد امکان قابل تست باشد.

## Documentation

در Repository مقصد این فایل‌ها را ایجاد کن:

README.md
GO_MIGRATION_SPEC.md
MIGRATION_STATUS.md
ARCHITECTURE.md
.env.example

در MIGRATION_STATUS.md دقیقاً ثبت کن:

- چه چیزی منتقل شده
- چه چیزی در حال انتقال است
- چه چیزی باقی مانده
- چه تست‌هایی اجرا شده
- چه تفاوت‌هایی باقی مانده

## قانون توقف

اگر در پروژه Python چیزی را نمی‌فهمی، حدس نزن.

ابتدا callerها، testها، queryها، schema، template مربوطه و AI_CONTEXT را بررسی کن.

اگر هنوز نامشخص بود، آن مورد را در MIGRATION_STATUS.md به عنوان سؤال/ریسک ثبت کن.

## Definition of Done

بازنویسی فقط زمانی کامل است که:

1. تمام قابلیت‌های مهم نسخه Python شناسایی شده باشند.
2. تمام routeهای مهم منتقل شده باشند.
3. authentication منتقل شده باشد.
4. authorization منتقل شده باشد.
5. SQL Server به درستی کار کند.
6. داده‌های قبلی قابل استفاده باشند.
7. UI اصلی حفظ شده باشد.
8. business logic حفظ شده باشد.
9. reportها منتقل شده باشند.
10. Excel workflowها منتقل شده باشند.
11. production module منتقل شده باشد.
12. Jalali/Persian behavior حفظ شده باشد.
13. testها نوشته و اجرا شده باشند.
14. go test ./... موفق باشد.
15. build موفق باشد.
16. هیچ secret واقعی در Repository Go نباشد.
17. تفاوت‌های اجتناب‌ناپذیر مستند شده باشند.

## دستور شروع

Phase 0: Repository Repair را کامل inspect کن.

Phase 1: GO_MIGRATION_SPEC.md را ایجاد کن.

Phase 2: تمام قابلیت‌ها و mapping Python -> Go را استخراج کن.

Phase 3: Architecture نهایی Go را طراحی کن.

Phase 4: Go project را ایجاد کن.

Phase 5: Migration را module-by-module انجام بده.

Phase 6: بعد از هر module تست کن.

Phase 7: در پایان Python و Go را از نظر behavior مقایسه کن.

هرگز قبل از Phase 0 و Phase 1 شروع به نوشتن implementation نکن.

هدف نهایی:
یک نسخه واقعی، production-ready و قابل استفاده از نرم‌افزار Repair با زبان Go که از نظر قابلیت و رفتار تا حد ممکن معادل نسخه Python باشد.
