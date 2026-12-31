### 2026-12-31 — تکمیل ظاهر پیشنهادهای جستجوی فرم درخواست انبار (Industrial 1.17.70)
- در warehouse_requests.html استایل‌های .lookup، .suggestions و .suggestion اضافه شد تا نتایج جستجوی کالا و دستگاه به شکل فهرست شناور زیر فیلد ورودی نمایش داده شوند.
- منطق جستجوی اقلام مستقل، فیلترهای GET و مسیرهای سمت سرور بدون تغییر باقی ماندند.
- نسخه 1.17.70 و Changelog به‌روزرسانی شدند؛ CI و استقرار production این نسخه هنوز باید بررسی شوند.

### 2026-12-31 — نمایش مستقل اقلام و فیلترهای درخواست کالا از انبار (Industrial 1.17.69)
- صفحه /warehouse/requests اکنون برای هر سطر warehouse_request_items یک ردیف مستقل در جدول نمایش می‌دهد؛ اطلاعات سربرگ درخواست (شماره نمایشی، درخواست‌کننده و تاریخ) در کنار هر قلم تکرار می‌شود.
- فیلترهای GET مستقل: name (نام/کد کالا)، location (نام/کد دستگاه)، requester، status (pending/fulfilled/partial/unavailable/deleted)، from_date و to_date. بدون فیلتر، فقط تاریخ امروز نمایش داده می‌شود؛ فیلترها با AND ترکیب می‌شوند.
- دسترسی انباردار و محدودیت درخواست‌های شخصی برای سایر کاربران حفظ شده است. وضعیت هر ردیف از پاسخ همان قلم محاسبه می‌شود. پاسخ انباردار، یادداشت، حذف نرم و کنترل admin در هر ردیف مستقل باقی می‌ماند.
- بارگذاری قدیمی loadWarehouseRequests برای خروجی FM040 حفظ شده و استفاده آن در خروجی/تجمیع فرم‌ها تغییر نکرده است. جدول/سوابق دیتابیس، مسیرهای ثبت و پاسخ، لیست خرید، مجوزهای مشترک و header تغییر نکردند.
- نسخه 1.17.69 و Changelog به‌روزرسانی شدند. gofmt، go test، build، CI، تست SQL Server/مرورگر و استقرار production هنوز انجام نشده‌اند.

### 2026-12-31 — حذف تصمیم نهایی مدیر از درخواست کالا از انبار (Industrial 1.17.68)
- در `internal/repair/warehouse_requests.go`، مشاهده همه درخواست‌ها برای این صفحه فقط با مجوز انباردار انجام می‌شود؛ مجوز مدیرعامل که برای لیست خرید است دیگر مرحله/دسترسی تصمیم در این صفحه ایجاد نمی‌کند.
- وضعیت درخواست بعد از پاسخ انباردار از وضعیت اقلام محاسبه می‌شود: انتظار پاسخ، تحویل کامل، تحویل ناقص یا موجود نیست. وضعیت‌های قدیمی `manager_approved` و `manager_rejected` از داده‌های اقلام مشتق می‌شوند و رکوردها/ستون‌های قبلی حذف یا بازنویسی نمی‌شوند.
- در `warehouse_requests.html` دکمه‌ها و عناوین تأیید/رد مدیر حذف شدند؛ endpoint مربوط به `/warehouse/manager-decision` نیز از ثبت مسیر HTTP خارج شد. حذف قلم دیگر به وضعیت‌های قدیمی تصمیم مدیر وابسته نیست.
- `internal/inventory/purchase_list.go`، قالب لیست خرید، مجوزهای آن و گردش تأیید لیست خرید تغییر نکردند. هیچ رفرش خودکار یا polling اضافه نشد.
- نسخه 1.17.68 و Changelog هم‌زمان به‌روزرسانی شدند. اجرای gofmt، go test، build، CI و تست واقعی SQL Server/مرورگر و استقرار هنوز انجام نشده است.

### 2026-12-31 — تغییر عنوان مدیر انبار به مدیرعامل در لیست خرید (Industrial 1.17.67)
- در بخش «لیست خریدها» عنوان نقش مسئول تصمیم نهایی در internal/auth/permissions.go، internal/web/templates/warehouse_purchase_list.html و پیام‌های قابل‌مشاهده internal/inventory/purchase_list.go به «مدیرعامل» تغییر کرد.
- کلید فنی مجوز warehouse.manager_decision، عملیات POST، وضعیت‌های manager_approved و manager_rejected، ستون‌های دیتابیس و گردش دو مرحله‌ای تغییر نکردند؛ این کار صرفاً تغییر عنوان/نمایش است.
- این تغییر به «درخواست کالا از انبار» تسری ندارد؛ آن بخش مستقل باقی می‌ماند.
- نسخه 1.17.67 و Changelog هم‌زمان به‌روزرسانی شدند. تست build، Go، CI، SQL Server و مرورگر و استقرار production هنوز انجام نشده‌اند.

### 2026-12-31 — فیلتر روزانه و جستجوی همه‌تاریخ‌ها در فهرست خرید (Industrial 1.17.64)
- GET مسیر `/inventory/purchase-list`: وقتی پارامتر `q` خالی است، فقط `purchase_date=jalali.TodayString()` نمایش داده می‌شود.
- با وارد کردن عبارت جستجو، محدودیت روز برداشته شده و تمام تاریخ‌ها جستجو می‌شوند: نام کالا، محل مصرف، ثبت‌کننده، تاریخ ثبت، وضعیت، نام/یادداشت انباردار و نام/یادداشت مدیر.
- جستجو با پارامتر SQL و LIKE انجام می‌شود؛ فرم GET و گزینه بازگشت به نمایش امروز به قالب اضافه شد.
- نسخه 1.17.64 و Changelog ثبت شد. هنوز gofmt، go test ./...، CI و تست واقعی دیتابیس/مرورگر لازم است.

### 2026-12-31 — گردش تأیید فهرست خرید انبار و ویرایش مدیر اصلی (Industrial 1.17.63)
- در `internal/inventory/purchase_list.go`، فهرست خرید به وضعیت‌های `pending_storekeeper`, `storekeeper_approved`, `storekeeper_rejected`, `manager_approved`, `manager_rejected` مجهز شد. ثبت‌کننده و تاریخ از نشست/زمان سرور تعیین می‌شوند.
- انباردار با مجوز `warehouse.storekeeper_review` (یا مجوز قدیمی `warehouse.review`) بررسی اولیه می‌کند؛ مدیر دارای `warehouse.manager_decision` فقط پس از تأیید انباردار تصمیم نهایی می‌گیرد. رد در هر مرحله نیازمند علت است.
- نام و تاریخ انباردار و مدیر و یادداشت تصمیم ذخیره و در جدول نمایش داده می‌شود. ویرایش کالا/تعداد/محل مصرف فقط با نقش `admin` مجاز است و در سمت سرور نیز کنترل می‌شود.
- ستون‌های گردش تأیید با ALTER TABLE شرطی و بدون حذف/بازنویسی رکوردهای قبلی افزوده می‌شوند. موجودی انبار دست‌کاری نمی‌شود. هیچ polling یا auto-refresh اضافه نشده است.
- مسیر ورود به بخش انبار برای مجوزهای جدید انباردار و مدیر اصلاح شد. نسخه و Changelog به 1.17.63 ارتقا یافت.
- هنوز باید `gofmt`، `go test ./...` و GitHub Actions اجرا و نتیجه بررسی شود. تست SQL Server واقعی، مرورگر و استقرار production انجام نشده‌اند.

### 2026-12-31 — تکمیل کنترل حالت مشاهده در درخواست و فهرست خرید انبار (Industrial 1.17.62)
- `warehouse.request_create` در حالت `view` فقط فهرست درخواست‌های خود کاربر را نشان می‌دهد؛ ثبت درخواست، جستجوی کاتالوگ و افزودن مورد به فهرست خرید به حالت `write` نیاز دارد.
- مجوزهای مشاهده انباردار و مدیر در حالت `view` برای دیدن همه درخواست‌ها و سوابق کافی هستند، اما endpointهای POST پاسخ انباردار و تصمیم مدیر فقط حالت `write` را می‌پذیرند.
- نسخه و Changelog به 1.17.62 ارتقا یافتند. Go CI روی نسخه 1.17.61 موفق بود؛ کد نسخه 1.17.62 باید در workflow تازه تست شود. تست SQL Server/مرورگر و استقرار production هنوز انجام نشده است.

### 2026-12-31 — تکمیل کنترل دسترسی گردش تأیید انبار (Industrial 1.17.61)
- مجوزهای `warehouse.storekeeper_review` و `warehouse.manager_decision` در حالت `view` فقط امکان مشاهده همه درخواست‌ها را می‌دهند؛ اجرای POSTهای بررسی اولیه و تصمیم نهایی نیازمند حالت `write` است. مدیر اصلی با نقش admin هر دو مرحله را اجرا می‌کند.
- دسترسی قدیمی `warehouse.review` برای سازگاری به‌عنوان مجوز انباردار پذیرفته می‌شود. فهرست خریدها و خروجی FM040 نیز برای مجوزهای جدید انباردار و مدیر قابل مشاهده باقی می‌مانند.
- حذف ردیف درخواست پس از `manager_approved` یا `manager_rejected` در سمت سرور مسدود است؛ حذف مجاز پیش از تصمیم نهایی، وضعیت `in_review` را حفظ می‌کند.
- نسخه به 1.17.61 ارتقا یافت. GitHub Actions روی کد 1.17.60، `gofmt` و `go test ./...` را با موفقیت اجرا کرد. تست نهایی پس از commit 1.17.61، SQL Server واقعی، مرورگر و استقرار production باید جداگانه بررسی شوند.

### 2026-12-31 — گردش تأیید دو مرحله‌ای درخواست‌های انبار (Industrial 1.17.60)
- مجوزهای انبار در `internal/auth/permissions.go` به سه مجوز مستقل تقسیم شدند: `warehouse.request_create`، `warehouse.storekeeper_review` و `warehouse.manager_decision`. مدیر اصلی با نقش `admin` همچنان دسترسی کامل دارد؛ صفحه مدیریت کاربران از PermissionGroups برای تخصیص مستقل این مجوزها استفاده می‌کند.
- درخواست جدید در `internal/repair/warehouse_requests.go` با وضعیت `pending_storekeeper` ثبت می‌شود. انباردار پاسخ موجودی هر قلم را ثبت می‌کند؛ فقط پس از بررسی همه اقلام، درخواست به `in_review` می‌رود. مدیر دارای مجوز فقط در همین وضعیت می‌تواند تصمیم نهایی `manager_approved` یا `manager_rejected` را ثبت کند.
- endpoint تصمیم مدیر: `POST /warehouse/manager-decision` در `internal/repair/warehouse_manager_decision.go`. رد درخواست بدون علت رد مجاز نیست. نام و تاریخ انباردار و مدیر و یادداشت تصمیم در پایگاه داده همان شرکت نگهداری و در صفحه نمایش داده می‌شود.
- ستون‌های تصمیم مدیر با `ensureWarehouseManagerDecisionSchema` به‌صورت idempotent افزوده می‌شوند. هیچ جدول یا سابقه درخواست قبلی حذف نمی‌شود. مجوز قدیمی `warehouse.review` به‌صورت سازگاری عقب‌رو معادل مجوز انباردار است.
- مسیرهای جستجو و خروجی FM040 برای انباردار و مدیر حفظ شده‌اند. صفحه فقط با رفرش دستی به‌روز می‌شود؛ polling یا auto-refresh اضافه نشده است.
- نسخه و Changelog به 1.17.60 ارتقا یافتند. Build/test و تست واقعی SQL Server/مرورگر هنوز اجرا نشده و روی سرور production مستقر نشده است.

### 2026-12-24 — مشخص‌کردن دستگاه‌های دارای موارد بازدید (Industrial 1.17.58)
- در فهرست مدیریت دستگاه‌ها، وجود حداقل یک ردیف برای کد دستگاه در `dbo.device_components` به‌صورت یک پرچم خوانده می‌شود؛ فقط لینک «تعریف موارد بازدید» آن دستگاه کلاس سبز فسفری می‌گیرد.
- بررسی وجود جدول پیش از اجرای پرس‌وجوی وابسته انجام می‌شود تا پایگاه‌های قدیمی فاقد جدول، بدون خطا با مقدار پیش‌فرض خاموش نمایش داده شوند. سایر دکمه‌ها و رکوردهای دستگاه تغییر نمی‌کنند.
- نسخه و Changelog به 1.17.58 ارتقا یافتند. اجرای CI و تست محیط واقعی/مرورگر باید قبل از استقرار بررسی شوند؛ روی سرور production نصب نشده است.

### تکمیل فرمت‌بندی FM111 — 2026-12-24
- فایل‌های Go تغییرکرده با `gofmt` قالب‌بندی شدند و گردش‌کار موقت قالب‌بندی حذف شد؛ فقط گردش‌کارهای اصلی مخزن باید روی آخرین commit دوباره اجرا شوند.

### 2026-12-24 — تجمیع بازدیدهای هر دستگاه در فرم FM111 (Industrial 1.17.57)
- فرم `internal/web/templates/monthly_inspection_plan.html` برای هر کد دستگاه فقط یک ردیف نشان می‌دهد؛ نوع‌های مختلف بازدید (از جمله برق و مکانیک) در همان ستون عملیات کنار هم نمایش داده می‌شوند.
- شناسه‌های بازدید هر دستگاه گروهی ارسال می‌شوند و هنگام ذخیره، تاریخ تمام رکوردهای آن دستگاه برابر قدیمی‌ترین تاریخ همان ماه می‌شود. در برنامه نهایی نیز snapshotهای جداگانه حفظ و در یک ردیف نمایش داده می‌شوند.
- آزمون رگرسیون برای تجمیع دستگاه، حفظ انواع عملیات و انتخاب قدیمی‌ترین تاریخ افزوده شد. تغییر دیتابیس یا داده‌های سایر بخش‌ها لازم نیست؛ نسخه 1.17.57. استقرار روی سرور انجام نشده است.

### 2026-12-24 — ورود هم‌زمان و PWA موبایل (Industrial 1.17.56)
- ورود هم‌زمان: منطق تک‌نشست قبلی در `internal/auth/repository.go` حذف شد. `ActivateSessionVersion` اکنون نسخه سراسری ابطال نشست را می‌خواند/مقدار اولیه می‌دهد و ورود جدید آن را برای خروج اجباری دستگاه قبلی افزایش نمی‌دهد. `CurrentSessionVersion` به همین نسخه سراسری متکی است. خروج عادی فقط کوکی همان مرورگر را پاک می‌کند؛ `ReleaseSessionVersion` نشست‌های دیگر را لغو نمی‌کند. افزایش نسخه توسط عملیات امنیتی/مدیریتی همچنان برای ابطال کلی نشست‌ها حفظ شده است.
- PWA: فایل‌های manifest، service worker و آیکون SVG در مسیر `internal/web/pwa/` اضافه شدند. Service worker فقط manifest و آیکون ثابت را cache می‌کند و درخواست‌های HTML، فرم‌ها و API را cache یا رهگیری نمی‌کند. ثبت service worker فقط روی HTTPS انجام می‌شود.
- واکنش‌گرایی: `web.Render` متادیتای نصب PWA، viewport در صورت نبودن و CSS پایه موبایل را به صفحات رندرشده اضافه می‌کند. این تغییر جایگزین بازطراحی اختصاصی تمام فرم‌ها نیست؛ صفحات دارای جدول‌های پیچیده باید در تست واقعی موبایل بررسی شوند.
- رفرش: هیچ polling، auto-refresh یا همگام‌سازی خودکار پیاده‌سازی نشده است؛ کاربر صفحات را دستی refresh می‌کند.
- امنیت: در محیط production که HTTPS از طریق Nginx ارائه می‌شود، مقدار `SESSION_COOKIE_SECURE=1` باید در متغیرهای محیطی سرویس CMMS تنظیم شود. این مخزن مقدار محیط سرور را تغییر نمی‌دهد.
- آزمون‌های CI و تست مرورگر/SQL Server روی سرور پس از ایجاد PR لازم‌اند؛ این یادداشت به‌تنهایی به معنی استقرار روی سرور نیست.

### 2026-12-21 — اصلاح انتخاب وضعیت مستقل اقدامات فرم 8D (Industrial 1.17.54)
- در بخش ۱۱ فایل `internal/web/templates/mtbf_problem.html`، ستون وضعیت هر یک از چهار اقدام به فهرست کشویی مستقل تبدیل شد. گزینه‌ها: «شناسایی شده»، «پیاده‌سازی شده»، «بازخورد گرفته شده» و «بسته شده»؛ گزینه اولیه «انتخاب وضعیت» است تا کاربر هنگام تعریف/ویرایش همان اقدام تصمیم بگیرد.
- نام فیلدهای ذخیره‌سازی `f_action_status_1` تا `f_action_status_4` حفظ شد؛ بنابراین ساختار JSON و دیتابیس تغییر نمی‌کند و وضعیت‌های قبلی معتبر پس از بازکردن فرم به‌صورت انتخاب‌شده نمایش داده می‌شوند.
- حذف مقداردهی خودکار وضعیت‌ها برای گزارش جدید و حذف fallback هنگام بازکردن گزارش ذخیره‌شده؛ در نتیجه وضعیت خالی به‌اشتباه با یک مرحله ثابت پر نمی‌شود.
- استایل فهرست‌ها برای صفحه و چاپ تنظیم شد. آزمون پیش‌فرض‌ها اکنون بررسی می‌کند که وضعیت‌ها تا انتخاب کاربر خالی بمانند.
- نسخه برنامه و Changelog به 1.17.54 ارتقا یافت. اجرای CI و بررسی نهایی پیش از ادغام الزامی است؛ این تغییر روی سرور نصب نشده است.

### 2026-12-21 — بازطراحی فرم 8D در MTTR/MTBF (Industrial 1.17.53)
- فرم `internal/web/templates/mtbf_problem.html` بازچینی شد: شش گزینه اثرگذاری در یک کادر کنار شیفت قرار گرفتند؛ کادر در عرض موبایل و چاپ محدود می‌ماند. «مرجع شناسایی مشکل» در فرم جدید با مقدار قابل ویرایش «نگهداری و تعمیرات» آغاز می‌شود.
- فیلدهای متنی فرم جدید با `N/A` مقداردهی اولیه می‌شوند؛ این مقدارها قابل پاک‌کردن هستند و پس از ذخیره، مقدار خالی کاربر نیز حفظ می‌شود. گزارش‌های قبلی بدون بازنویسی داده‌ها باز می‌شوند.
- شرح اثر مشکل، سربرگ تکراری صفحه دوم، فیلد ارجاع PFMEA و راه‌حل‌های جایگزین از رابط حذف شدند. ستون وضعیت اقدامات با چهار مرحله «شناسایی شده»، «پیاده‌سازی شده»، «بازخورد گرفته شده» و «بسته شده» مقداردهی می‌شود.
- پیگیری روزانه به شبکه ۲۰ خانه تغییر کرد؛ هر خانه بین بدون رنگ، سبز و قرمز تغییر می‌کند و مقدار آن در همان JSON گزارش ذخیره می‌شود. وضعیت حل‌وفصل به بله/خیر همراه تاریخ، درس‌آموخته به بله/خیر و امضا به یک کادر تبدیل شد.
- تغییرات فقط در داده JSON همان گزارش است و مهاجرت دیتابیس لازم ندارد. تست‌های Go و CI باید پیش از ادغام بررسی شوند؛ استقرار روی سرور انجام نشده است.

### 2026-12-17 — Merge requester/day items in FM040 Excel export (Industrial 1.17.34)
- Fixed daily Excel export grouping: database request records belonging to the same requester and Jalali date are merged into one FM040 form, matching the shared request number shown in the application list.
- Each form receives up to five item rows; requesters with more than five items continue on additional forms with the same request number. This prevents one-item forms and omitted item rows caused by rendering each database request record separately.
- Added regression coverage for same-requester aggregation, five-row continuation, date filtering, and five forms per worksheet. CI validation is pending; no production deployment has been performed.

### 2026-12-16 — Excel download for Warehouse FM040 daily print (Industrial 1.17.19)
- Added `GET /warehouse/requests/export?date=YYYY/MM/DD`, restricted to the existing `warehouse.review` permission. The export reuses the same date grouping and six-requests-per-sheet pagination as the browser print route.
- Added an Excel download link next to each daily print link. The workbook contains the FM040 document heading, requester unit, grouped table headings, all nine existing columns, request/item data, compact quantities, deleted-item labels, reviewer notes, status text, signature fields, and A5 portrait fit-to-page settings. The authenticated company PNG/JPG logo is embedded when available; SVG logos are currently omitted from the workbook.
- The existing HTML print template and warehouse workflow are unchanged. Version bumped to 1.17.19. CI build/tests and Excel-open/print rendering checks are required before merge. No production deployment has been performed.

### 2026-12-15 — Compact quantity formatting in FM040 (Industrial 1.17.10)
- Updated the daily Warehouse print template to render requested and issued quantities using compact general numeric formatting. Whole values display without a decimal part (3), and fractional values retain only significant decimal digits (3.5, 2.25) instead of fixed three-decimal padding.
- This is display-only; stored and calculated quantities are unchanged. Version bumped from 1.17.9 to 1.17.10. No production deployment or browser print verification has been performed.

### 2026-12-15 — Request metadata in FM040 print subheaders (Industrial 1.17.9)
- In the daily Warehouse print form, each request now has a distinct two-column subheader immediately above its item rows: request number and requester name. This keeps the six-requests-per-sheet layout while making ownership and request identity easy to see.
- Renamed the document-level "شماره درخواست" aggregate label to "نوع گزارش" because each request has its own number. Preserved the shared logo, table columns, and signature area.
- Version bumped from 1.17.8 to 1.17.9. No deployment or browser print verification has been performed.

### 2026-12-15 — Persistent company logo upload (Industrial 1.17.8)
- Added administrator-only `/admin/company-logo` settings page and authenticated `/company-logo` image endpoint. One logo is stored per company ID, so a single upload/replacement updates all shared app headers and wired print forms for that company.
- Accepted PNG, JPG, and SVG up to 5 MB. PNG/JPG are decoded for valid dimensions; SVG validation rejects scripts, event attributes, external references, foreignObject, and unsafe style content.
- Storage defaults to `data/company-logos/<company-id>/` beside the server executable; set `CMMS_DATA_DIR` to choose another persistent data root. Logo files are not committed to Git or stored in SQL Server.
- Wired the shared maintenance/Warehouse headers, FM073 8D print template, FM111 print template, and Warehouse FM040 daily print template to the authenticated logo endpoint. Added focused validation tests. The authenticated image endpoint skips company SQL connection resolution to avoid an extra database lookup for each shared header image.
- Version bumped to 1.17.8. GitHub Actions and real browser upload/print checks must pass before merge/deployment. No server deployment or live logo upload has been performed.

### 2026-12-15 — Match daily Warehouse print to supplied FM040 form (Industrial 1.17.7)
- Updated only `internal/web/templates/warehouse_print.html` for the daily Warehouse print view. The page now follows the supplied FM040 landscape form: document number/revision/date/request fields, centered title, G4I/seal mark, requester/warehouse grouped table headings, and the original four signature areas.
- Each printed sheet has one document header and one shared table header. Each request number/requester appears as a separator row inside that table; the existing handler continues to paginate at no more than six requests per sheet and retains every request's item rows.
- No request data, handler pagination, database schema, permission, or review workflow changed. Version bumped to 1.17.7 and recorded in CHANGELOG.md. GitHub Actions and browser print-layout verification are pending; no server deployment has been performed.

### 2026-12-15 — Daily Warehouse request print forms (Industrial 1.17.6)
- Added date-based print links to the Warehouse requests page for users with `warehouse.review` permission. All requesters' requests for a selected Jalali date are combined.
- Added `GET /warehouse/requests/print?date=YYYY/MM/DD` and `internal/web/templates/warehouse_print.html`. The print view splits a day into sheets of at most six request headers; each request retains all its item rows, requester, requested quantities, units, consumption device, item code, warehouse issue quantity, and signature fields.
- Print form is based on the user's supplied FM040 scan: document number/revision/date fields, title, G4I/seal mark recreated from the scan, request and warehouse columns, and signature areas. The logo mark is a vector recreation, not an original high-resolution corporate asset.
- Print route requires `warehouse.review`; regular request creation/review/delete behavior and database schema are unchanged.
- Added unit tests for six-request pagination and daily grouping across requesters. CI/build and live SQL Server/browser verification are pending. No production deployment has been performed.
- This branch is based on PR #76 (single-row request display); PR #76 remains a separate open PR until merged or superseded.

### 2026-12-15 — One table row per Warehouse request (Industrial 1.17.5)
- Changed only `internal/web/templates/warehouse_requests.html` so each request renders as one table row. The request-level status now appears in a dedicated cell on that same row; all items and their per-item review/deletion controls are grouped inside the items cell.
- Removed the extra request-summary row that duplicated the request number, requester, and date above the item rows.
- Preserved per-item review forms, issued quantities, reviewer notes, soft-deleted item labels, and admin-only delete actions. No database or handler logic changed.
- Bumped `internal/version/version.go` to 1.17.5 and added the matching changelog entry. CI and production SQL Server/browser verification are pending; no production deployment has been performed.

### 2026-12-14 — Preserve deleted Warehouse request rows (Industrial 1.17.4)
- `DeleteItem` now soft-deletes only the selected request item by setting `deleted_at`, `deleted_by_user_id`, and `deleted_by_name`; it no longer physically deletes the item or its parent request.
- Existing tenant databases gain the nullable audit columns through idempotent `COL_LENGTH` checks. Newly created request-item tables include the same columns.
- Deleted rows remain visible to the requester and Warehouse reviewers, are visually dimmed and labeled «حذف‌شده», and cannot be reviewed or deleted again. Active status/quantity aggregates ignore deleted rows. A request with no active items remains stored with status `deleted`.
- Version bumped to 1.17.4. CI and production SQL Server/browser verification are pending; no deployment has been performed.

### 2026-12-14 — Isolate Warehouse request navigation (Industrial 1.17.3)
- Removed only the `📦 انبار` / `/warehouse/requests` menu block from `internal/web/templates/site_header.html`, so users in the maintenance section no longer see the Warehouse request menu even when they also have Warehouse permissions.
- Kept the dedicated `internal/web/templates/warehouse_header.html` navigation intact. Left the separate oil/fluids inventory menu and all other maintenance navigation unchanged.
- Bumped `internal/version/version.go` to 1.17.3 and added the matching `CHANGELOG.md` entry. CI and production browser/server verification remain pending; this change has not been deployed.

### 2026-12-13 — Administrator-only Warehouse request item deletion (Industrial 1.17.2)
- Added a delete action beside each Warehouse request item, rendered only for users whose session role is `admin`.
- Added a POST endpoint that independently enforces `s.Role == "admin"` on the server; non-admin users receive HTTP 403 even when calling the endpoint directly. The form includes the session CSRF token and asks for confirmation.
- Deletes only the selected item row. If it was the last row, the empty request header is deleted; otherwise the request status is recalculated from remaining rows within the same SQL transaction.
- Bumped the application version to 1.17.2 and recorded this change in CHANGELOG.md. CI and production SQL Server/browser verification remain pending; no deployment has been performed.

### 2026-12-13 — Warehouse material request workflow (Industrial 1.17.0)
- Added an independent Warehouse section, with `warehouse.request_create` and `warehouse.review` permissions. The section selector displays Warehouse only to users with one of these permissions; the warehouse request page and its APIs enforce their own permissions.
- Maintenance users can add multiple request lines, search the existing `kalajadid` parts catalog and `dastgahjadid` device list by code/name, set requested quantities, and select a usage device for each line. The request date is generated server-side with the Jalali date helper and is not editable.
- Warehouse reviewers can mark each line available/unavailable and record the actual issued quantity and an optional note. Request headers/items are created additively in each tenant database. No inventory balance is decremented or inferred.
- The page reuses the shared site header and the existing teal/neutral application visual language. CI, SQL Server schema execution, browser behavior, and Windows Server deployment remain to be verified; no production deployment has been performed.

### 2026-12-13 — Per-user FM111 access control (Industrial 1.16.43)
- Added a dedicated `repair.fm111` permission under the repair permissions group so an administrator can independently grant or revoke visibility and access to the FM111 monthly inspection plan for each user.
- The FM111 navigation link is shown only to administrators and users with the explicit permission. The server handler also enforces the same permission, so direct URL access is denied when it is not granted. Existing preventive-maintenance permissions do not implicitly grant FM111 access.
- Administrators retain access. No FM111 data, planning fields, or other user permissions are changed. Added authorization regression tests.
- Automated tests and GitHub Actions must pass. No production deployment or Windows Server/browser/SQL Server runtime verification has been performed.

### 2026-12-13 — Editable FM111 production planning fields (Industrial 1.16.41)
- Scope: /maintenance/monthly-plan only. The only editable fields are proposed production date, proposed production time, and notes. Device name, device code, preventive operation/discipline, due date, estimated work hours, and machine-state columns are not editable.
- FM111 draft values are stored per tenant database and month. Draft display overlays saved values onto the current automatically generated schedule; the system-generated schedule remains the source of machine/code/operation/date values.
- Finalization saves a month-specific snapshot of the displayed automatic values plus the three planning fields. Finalized plans are read from that snapshot and are locked against later edits, so schedule refreshes do not rewrite past finalized FM111 forms.
- Date validation accepts Jalali dates supported by jalali.ParseJalaliDate; time validation accepts 24-hour HH:MM and Persian/Arabic digits. Notes are limited to 1000 characters.
- CI/build, SQL Server migration, browser, and Windows Server runtime checks are still required. No production deployment or server verification has been performed.

### 2026-12-13 — Match monthly inspection plan to printed FM111 form (Industrial 1.16.40)
- Reworked `/maintenance/monthly-plan` to visually follow the supplied FM111 form, including its title, document code, revision, exact column order, machine-state split columns, and production coordination note.
- Device name, code, preventive operation/discipline, and due date are populated from the existing active schedule. Estimated work hours, machine state, proposed production date/time, and notes remain blank for manual completion on the printed form because no authoritative values are stored for these fields.
- Added A4 landscape print styling and a unit test for operation-label formatting. The change does not modify schedule calculations, persisted schedule rows, or production data. CI and runtime checks are pending; no deployment has been performed.

## 2026-12-13 — One-minute floor for zero-downtime historical MTTR (Industrial 1.16.39)
- For historical months that contain failures but have exactly zero recorded downtime, use one minute per failure when calculating the historical MTTR baseline. This prevents zero historical averages and zero-derived MTTR thresholds.
- Keep the failure-weighted historical MTTR calculation. Months without failures remain excluded.
- Use the original recorded downtime for MTBF and leave current-period downtime, source records, passport fallback, and all other calculations unchanged.
- Added a regression test for two failures with zero recorded downtime. Automated tests and GitHub Actions must be checked; no production deployment or server verification has been performed.

## 2026-12-13 — Failure-weighted historical MTTR (Industrial 1.16.38)
- Corrected the historical MTTR baseline to divide total historical downtime by total historical failures across months with failures. This weights each month by its failure count instead of giving every month equal weight.
- Preserved the existing MTBF monthly-average calculation, historical month/year eligibility, passport fallback, report thresholds, and all unrelated behavior.
- Updated the regression test: 10 downtime hours across 2 failures plus 9 hours across 1 failure now yields 19/3 = 6.33 hours, not the unweighted 7 hours.
- Automated tests and GitHub Actions status must be checked; no production deployment or server verification has been performed.

### 2026-12-12 — Add passport-level electrical/mechanical discipline for inspection items (Industrial 1.16.36)
- Added a persisted discipline field to device checklist items and saved templates. The device passport lets an editor choose برق، مکانیک, or هر دو.
- Component recommendations use the passport selection after confirming linked failure/repair history. Electrical and mechanical schedules have independent keys, and visit forms display only the selected discipline plus items marked هر دو.
- Legacy rows default to هر دو; existing component inspections and visit history are not rewritten. GitHub Actions validation and production SQL Server/browser verification are required; no deployment has been performed.

### 2026-12-12 — Remove single-component filter from maintenance recommendation links (Industrial 1.16.35)
- Fixed the separate `/maintenance-recommendations` link builder, which still appended `components=<id>` for component rows even after the schedule-page URL was corrected in 1.16.34. Component-triggered periodic visits now open the full device checklist, with the selected inspection type still filtering eligible components. Recurring-failure links retain their targeted scope.
- Added a regression test for the AR003-style component recommendation URL. GitHub Actions validation is required before merge. No production SQL Server/browser verification or deployment has been performed.

### 2026-12-12 — Show the full device checklist from a component schedule (Industrial 1.16.34)
- A component's due schedule now opens the normal full-device preventive visit. The due component remains the schedule trigger, while the form loads all configured components matching the selected inspection type; submitted component results are saved together in that visit. The schedule ID still completes only the selected schedule row, and recurring-failure visits remain fault-targeted.
- Added regression tests verifying that component schedule URLs no longer restrict the form with a single `components` ID and that failure schedule URLs remain targeted.
- GitHub Actions validation is required before merge. No production SQL Server/browser verification or deployment has been performed.

### 2026-12-12 — Remove legacy preventive checklist (Industrial 1.16.32)
- Removed the fixed 14-item checklist from the preventive visit create and edit forms. New visit submissions write zero to legacy checklist columns; edit submissions no longer overwrite those columns, preserving historical records.
- Removed the five generic offline baseline controls and profile-only inference. Offline preventive controls are generated only when completed failure/repair history matches a known control; no matching history returns an empty list.
- Added a regression test that confirms device profile alone cannot create a generic checklist.
- GitHub Actions validation is pending. No production SQL Server/browser verification or deployment has been performed.

### 2026-12-12 — Correct component-linked flag test fixture (Industrial 1.16.31)
- The CI failure was isolated to the regression fixture: its saved electrical/mechanical flags had no component reference in either fault or repair text, so the component-link guard correctly rejected them. Updated the fixture to use a matching component description; runtime logic is unchanged.
- Re-run Go tests and version validation. No production deployment or SQL Server/browser verification has been performed.
- Applied gofmt cleanup to the new failure-scoped preventive-inspection regression tests after GitHub Actions flagged trailing whitespace. No runtime behavior changed.
- Re-run the version and Go workflows for this PR head. SQL Server/browser verification and production deployment remain pending.
- Automatic component recommendations are now emitted only when a real failure/repair event matches that component. Unrelated or absent history no longer produces a scheduled visit for that component.
- Matching events use the saved electrical/mechanical department flags when present; when flags are unclassified, infer discipline from the component name, fault description, and completed-work description. Evidence for both disciplines creates separate electrical and mechanical rows.
- Removed the automatic six-month whole-device fallback that linked to the manual form's fixed 14-item legacy checklist. Recurring-failure schedules still use their targeted form. No existing inspection rows or completed schedule history are deleted; obsolete active schedules are handled by the existing sync as cancelled.
- Added regression tests for no-history/unrelated components and electrical/mechanical/both classification. GitHub CI must pass before deployment. SQL Server/browser verification and production deployment have not been performed.
- The `/maintenance/monthly-plan` handler now runs `syncDeviceInspectionSchedule` for the authenticated tenant before querying the selected Jalali month. This prevents the FM111 page from showing stale/empty schedule data merely because the daily background sync has not run or the user has not opened the recommendations page.
- If schedule synchronization fails, the page returns an explicit HTTP 500 instead of presenting stale data as current. This reuses the existing schedule calculation and SQL schema; no new paid AI service or database migration was introduced.
- GitHub Actions must pass for this exact commit. SQL Server schema/data and browser/print behavior remain unverified in production; do not deploy or claim live verification until separately tested.

### 2026-12-12 — Display targeted recurring-fault inspection results (Industrial 1.16.26)
- The preventive-inspection detail handler parses saved lines in `tozihat` with the exact `نتیجه بازدید مورد «...»: ...` format into a targeted result list. It removes only those structured lines from the free-form notes shown separately.
- `preventive_inspection_detail.html` shows the targeted fault/status table and hides the generic 14-item legacy checklist when targeted results exist. Ordinary preventive visits and component inspections keep their existing display behavior. Existing database records are not modified.
- Automated tests, CI, Windows SQL Server/browser verification, and deployment must still be checked separately. Do not claim production behavior is verified until tested.

### 2026-12-11 — Strengthen fixed MTTR/MTBF header (Industrial 1.16.25)
- The main MTTR/MTBF report has 17 header cells. Keep every header cell sticky while only the result rows scroll vertically inside the report's bounded scroll container.
- Isolate the scroll container and explicitly override shared table overflow/collapse styles; preserve horizontal scrolling. The 8D history table and report data/calculations remain unchanged.
- Automated CI and browser verification are pending. Do not claim the header behavior is confirmed in a live browser until tested; no production deployment has been performed.

### 2026-12-11 — Sticky MTTR/MTBF table header (Industrial 1.16.24)
- Give the main MTTR/MTBF results table its own vertically scrollable region (70vh maximum) and make its header cells sticky at the top. Horizontal scrolling remains available for the wide set of columns.
- Scope the sticky behavior to the main results table, leaving the 8D history table unchanged. No production deployment or browser verification has been performed.

### 2026-12-11 — MTTR/MTBF passport acceptance values (Industrial 1.16.23)
- The MTTR/MTBF report reads all four device-level values directly from dastgahjadid: hadaftedadkharabi (failure target), pazireshtedadkharabi (failure acceptance limit), hadafzamantavaghof (downtime target), and pazireshzamantavaghof (downtime acceptance limit).
- Added separate target and acceptance columns to the on-screen report and Excel export. No acceptance values are calculated or inferred; existing MTTR/MTBF historical baseline calculations are unchanged.
- GitHub Actions and production SQL Server/browser verification must be checked before deployment. No production server changes were made.

### 2026-12-11 — Key-equipment gofmt follow-up (Industrial 1.16.22)
- Removed excess blank lines in `keyEquipmentAutoFill` after CI identified the remaining formatting issue. No runtime behavior changed.
- Re-run the Go workflow for the latest PR head; production SQL Server/browser verification and deployment remain outstanding.

### 2026-12-11 — Similar-machine test formatting follow-up (Industrial 1.16.21)
- Applied gofmt formatting to the new similar-machine regression tests after CI flagged extra blank lines. No runtime behavior changed.
- Re-run the Go workflow for the latest PR head. Production SQL Server/browser verification and deployment remain outstanding.

### 2026-12-11 — Similar-machine matching correction (Industrial 1.16.20)
- Machine count now requires both the same alphabetic device-code prefix and meaningful device-name similarity (at least 50% overlap against the smaller token set). For example, MG001 «ولتی گیج 1» and MG002 «مولتی گیج 2» count as one similar-machine family.
- The calculation remains per-device and does not group records by code prefix alone. Manually overridden machine-count fields remain protected by `manual_fields`; no production data is changed by this code update.
- Added regression tests for positive and negative matches. CI and production database/browser verification must be checked before deployment.

### 2026-12-11 — Automatic Key Equipment Criteria (Industrial 1.16.19)
- Added automatic calculation for only five approved fields: exact normalized-name machine count; MTBF from the average interval between `etefaghi=1` request dates; downtime sum from accidental-failure request durations; repeated stops from `tekrary=1` request count; and machine age using `commissioning_date`, falling back to `manufacture_date`.
- Existing manually overridden fields remain protected by `manual_fields`. Other criteria, score weights, and classification thresholds were not changed. The existing score/classification are refreshed only when an automatically calculated criterion changes.
- Calculations run on GET of the key-equipment page and Excel export. Added tests for threshold boundaries, MTBF interval categories, passport-date precedence, and supported downtime formats.
- GitHub Actions/build/test and production SQL Server/browser verification are pending. No production deployment has been performed.

### 2026-12-11 — Restore Key Equipment and Substitute Equipment (Industrial 1.16.18)
- Restored `/key-equipment` and `/key-equipment/export` in Go using the existing `dbo.key_equipment` and `dbo.key_equipment_meta` tables and the existing `repair.key_equipment` permission; no permission/schema migration was added.
- Ported the legacy 11-factor score weights and classifications (`>100` key, `<80` ordinary, otherwise semi-key), row-level/all-row saves, manual substitute/contractor alternatives, original-template initial data seeding, and three-sheet Excel output using the embedded Repair workbook.
- Added the protected menu link and Excelize dependency. GitHub Actions/build/tests and production SQL Server/browser validation are pending; no deployment has been performed.

### 2026-12-10 — MTTR/MTBF no-failure status correction (Industrial 1.16.17)
- When a device has zero failures in the selected report period, both MTTR and MTBF statuses remain «بدون خرابی» (neutral), regardless of whether historical baselines exist.
- Centralized status calculation in `legacyMTBFMetricStatuses` and reused it in the on-screen report and Excel export. Numeric thresholds are evaluated only when the selected period contains failures.
- Added regression tests for no-failure periods with and without daily operating hours, plus a real threshold-breach case.
- GitHub Actions validation and production SQL Server/browser verification are pending. This change is not deployed.

### 2026-12-10 — MTTR/MTBF 8D formatting follow-up (Industrial 1.16.16)
- Applied gofmt to the MTTR/MTBF report-history summary structure and period regression tests after CI identified formatting differences. No runtime behavior changed.
- Version and changelog updated to 1.16.16. Re-run GitHub Actions for the latest PR head; production SQL Server/browser verification and deployment remain outstanding.

### 2026-12-10 — MTTR/MTBF 8D report periods and workflow state (Industrial 1.16.15)
- In the MTTR/MTBF report, saved FM 073 / 8D forms are filtered by inclusive Jalali date-range overlap. A saved monthly form remains visible when a larger multi-month or annual report is selected; an unfiltered report shows all saved forms.
- The device row links to an existing form for the exact device + metric + exact period even if the current metric is no longer outside acceptance. If no exact form exists, a new link is offered only when that period breaches acceptance.
- The form GET redirects to an existing exact-key form. POST checks for duplicate device/metric/period keys under a serializable SQL transaction before insert/update. Existing forms and their payloads are not deleted.
- Form workflow state is stored in the existing form_data JSON as f_workflow_status («در حال بررسی» or «تکمیل‌شده»); legacy forms without this field are shown as «در حال بررسی».
- Added unit tests for inclusive overlap, month-to-annual visibility, one-sided filters, invalid/empty/reversed periods, and exact report-key separation.
- GitHub Actions/build/test and production SQL Server/browser verification have not yet been run. This change is not deployed.

### 2026-12-10 — Sort grouped maintenance visits chronologically (Industrial 1.16.14)
- The maintenance recommendation table sorts grouped visits by Jalali recommended date, oldest first. Rows without a date remain last; rows with equal dates retain their previous relative order.
- Added `TestSortMaintenanceRecommendationsByDateOldestFirst`.
- GitHub Actions validation and production SQL Server/browser verification are pending. This change has not been deployed.

### 2026-12-10 — Merge recurring-failure inspection visits (Industrial 1.16.13)
- The maintenance recommendation table now groups recurring failures by device, inspection type, and discipline. The grouped due date is the latest due date in the group; electrical and mechanical groups remain independent.
- The grouped form renders each fault with its own status selector. Saving the visit completes every included schedule row in the same SQL transaction, retaining the individual schedule records as history.
- GitHub Actions, build/test, and production SQL Server/browser verification are pending. This change has not been deployed.

### 2026-12-09 — Close completed recurring-failure recommendations (Industrial 1.16.12)
- The maintenance recommendation calculation now checks the persisted completed schedule for the exact device, normalized recurring fault, and electrical/mechanical discipline. When the latest matching inspection was completed on or after the latest occurrence, that recommendation is suppressed instead of being recreated from old breakdown history.
- A later breakdown occurrence remains eligible to generate a new recommendation. Completed schedule rows remain as history; no production data is deleted or modified by this code change.
- Added regression coverage for same-day/after-failure completion and older completion dates. GitHub Actions validation and production SQL Server/browser verification are pending; this change has not been deployed.

### 2026-12-09 — Compact recurring-failure inspection form (Industrial 1.16.11)
- In `internal/web/templates/preventive_inspection_new.html`, render the targeted fault title and a single adjacent status dropdown on one horizontal row. Dropdown choices are exactly «سالم»، «نیاز به تعمیر»، and «خرابی بحرانی»; removed the extra per-target notes input. The overall device status and visit description remain available.
- GitHub Actions validation and production SQL Server/browser verification are pending. This change has not been deployed.

### 2026-12-09 — Recurring-failure recommendation links (Industrial 1.16.10)
- Fixed the maintenance-recommendations table, which was generating generic manual inspection URLs for every row. Each recurring-failure row now passes `scope=failure`, its exact fault target, discipline, and the matching active schedule ID; its form therefore renders only the targeted fault item.
- The recommendation handler synchronizes the schedule records before resolving the failure row ID. Ordinary component-group links continue to pass component IDs; ordinary whole-device recommendations remain generic.
- GitHub Actions validation and production SQL Server/browser verification are pending. This change has not been deployed.

### 2026-12-09 — Maintenance recommendation SQL BIT scan fix (Industrial 1.16.5)
- Read `dbo.data.is_completed` as Go `bool`, matching SQL Server `BIT`; retain the `status='completed'` fallback for completed repair detection.
- Add unit coverage for true/false BIT values and status fallback. GitHub Actions validation is pending; production SQL Server/browser verification and deployment have not been performed.

### 2026-12-09 — Data-driven maintenance recommendations (Industrial 1.16.4)
- Use the actual repair request department flags (`barghi`, `mekanik`) as the only discipline source. Both flags create separate electrical and mechanical recurrence streams; neither flag means «نیازمند تعیین نوع».
- Recurrence counts come from unexpected/repeated breakdown requests, while a valid end date is considered only for completed repairs. The next interval is based on the later of the latest occurrence and latest matching completed repair.
- Component intervals now adapt to matching real breakdown request counts and healthy inspection streaks. The discipline is no longer inferred from component/fault wording.
- Regression tests cover department mapping and repair-based recurrence. CI and production SQL Server verification are pending; do not deploy without explicit user request.

### 2026-12-09 — Component-specific repair rescheduling (Industrial 1.16.0)
- Component inspection recommendations inspect completed repair records for the same device and move the baseline to the latest valid repair end date only when the component's full normalized name appears in the fault description or completed-work report.
- Repairs to other components, open/in-progress requests, and records without a valid end date do not change the component's inspection due date.
- Added matching/non-matching regression tests. GitHub Actions and production SQL Server verification are pending; no deployment performed.

### 2026-12-09 — Inspection schedule integration fix (Industrial 1.15.9)
- Start the tenant-aware inspection schedule worker only after the master tenant database initialization attempt, preventing startup synchronization from racing tenant metadata setup.
- Rebased the inspection scheduling feature on the merged 1.15.7 main branch; retain the dedicated future schedule table and actual inspection history separation.

### 2026-12-08 — Recurring-failure type and alias correction (Industrial 1.15.7)
- Recurring-failure analysis includes requests with either `etefaghi=1` or `tekrary=1`.
- Canonicalize known Persian description variants into independent fault families: water-soap/coolant, tool-gripper sensor, and tool changer. Generic terms are removed before fuzzy fallback matching.
- Added regression coverage for the CNC007/EMAG5 examples. Verify GitHub Actions before deployment; production SQL Server/browser validation remains pending.

### 2026-12-08 — Maintenance recurring-failure groups (Industrial 1.15.6)
- Analyze unexpected breakdown requests per device, independent of checklist component names; render every recurring description cluster as its own preventive recommendation row.
- Each cluster uses distinct occurrence dates, the average actual day gap, and its own latest occurrence. Base checklist intervals remain unchanged. Same-day duplicate records do not create an extra interval.
- Component recommendations no longer associate request descriptions by SQL substring matching on component names.
- Automated tests and SQL Server/browser runtime validation are pending; do not deploy until CI passes and the user requests installation.

### 2026-12-09 — Targeted recurring-failure inspection checklist (Industrial 1.16.9)
- Recurring-failure schedule links now carry the fault title as a targeted inspection item. The form suppresses the generic whole-device checklist and presents only that fault item.
- Save the selected status and item notes in the inspection record notes. Manual whole-device inspections and component-ID schedules retain their existing behavior.
- CI and production SQL Server/browser verification pending; no deployment performed.

# AI Handoff — Repair -> Go

### 2026-12-09 — Device-wide repair baseline for all inspections (Industrial 1.16.8)
- Calculate the latest completed repair once per device and apply it to every component, whole-device, electrical, mechanical, and recurring-fault recommendation. A repair to any part resets all inspection streams.
- Preserve a later inspection date when it is newer than the latest repair. Completed repair detection uses completion status and a valid repair end date, not component/fault text matching.
- Added regression tests for a repair to a different part resetting recurring schedules. GitHub Actions and production SQL Server/browser verification are pending; no deployment performed.

### 2026-12-09 — Maintenance recommendation formatting follow-up (Industrial 1.16.7)
- Apply Go formatting cleanup to the 1.16.6 latest-repair scheduling implementation. No behavior changes; automated checks must be rerun.

### 2026-12-09 — Latest completed repair is the inspection baseline (Industrial 1.16.6)
- Component recommendations continue to use the latest matching completed repair; whole-device recommendations now also reset from the latest completed repair on that device when newer than the last device inspection.
- Recurring-fault recommendations search completed repair history beyond the 12-month recurrence-count window and calculate the next due date from the later of the latest fault occurrence and latest matching completed repair.
- Added regression tests for latest-repair precedence. No production deployment or SQL Server/browser runtime verification performed.

## Purpose
Persistent handoff for every AI working on the Go rewrite.

## Mandatory reading order
1. GO_MIGRATION_SPEC.md
2. MIGRATION_STATUS.md
3. WORK_LOG.md
4. PROMPT_GO_REWRITE.md
5. Relevant source files in Repair
6. Relevant tests and SQL in Repair

Repair is read-only. Never commit changes there.

## Current state — 2026-10-06
- Source inventory completed.
- Destination foundation created.
- The Go project is intentionally NOT feature complete.
- No source file in Repair was modified.
- No real credentials were copied.
- Latest session implementation commit: 493de6036e0c1beb9a4c63f5aa619cc3e7938d76

## Implemented foundation
- Go module
- Environment configuration
- SQL Server connection/pooling foundation
- Jalali conversion foundation
- Persian/time normalization foundation
- Initial production metric functions and tests
- GitHub Actions test workflow
- Persistent migration/handoff/status logging
- Signed HMAC-SHA256 session foundation
- CSRF token generation/constant-time validation foundation

## Important warning
Do not mark the following as fully migrated merely because scaffolding exists:
- authentication
- permissions
- sessions
- tenants
- Repair requests
- production
- reports
- Excel
- templates
- SQL schema
- business rules

## 2026-10-06 signed-session checkpoint
- Re-read Repair/auth.py before retrying.
- Successfully created internal/auth/session.go after the earlier tool-safety blockage.
- Session cookie is signed with HMAC-SHA256, expires after 12 hours, is HttpOnly and SameSite=Lax, with Secure configurable.
- Session model carries user/role/permissions/permission modes/session version/company context/app section/CSRF token.
- Added internal/auth/session_test.go for round-trip, tamper/expiry, cookie flags and CSRF primitives.
- Tests were NOT executed in this session.
- This is a foundation only: login/logout wiring, Flask interoperability decision, DB-backed session-version invalidation, CSRF middleware, login throttling, tenant/master-company behavior, audit logging and safe next-URL handling remain.
- Repair remains read-only.
- Next exact step: inspect Repair database.py + repair_sqlserver.sql for users, session_version, permissions, audit/login-throttling and company tables; then wire auth services/repositories.


## 2026-10-06 — Latest handoff
Auth integration now has service, middleware, audit, and tenant repository foundations in Industrial. Repair source behavior was re-read directly before implementation. Next work must wire HTTP handlers and server composition without simplifying tenant/master semantics. In particular preserve: company selection before login, master setup/login, active/expiry checks, master impersonation as read-only, session-version invalidation, CSRF on POST, login rate limiting, safe next URLs, audit login/logout, and production/repair section routing. Do not claim tests pass; none were executed in this session. Repair remains read-only.


## 2026-10-06 — Auth HTTP checkpoint
The next AI should wire the auth handler into server composition only after adding company-selection and master handlers. Do not treat the current login GET response as migrated UI; it is a temporary handler foundation. Preserve Repair's exact redirects, flash semantics, CSRF-on-POST, master impersonation read-only behavior, and company DB selection.


### Latest handoff — 2026-10-06
CSRF/security middleware is now present in internal/auth/security_middleware.go. Master impersonation is explicit in the signed session and write methods are blocked. Before wiring the whole server, preserve Repair's exact session-version invalidation, company-active/expiry checks, section routing, and exception/redirect behavior. Do not claim tests pass until actually executed.


### Latest handoff — 2026-10-06
The Go server is now composed with tenant + CSRF + security middleware and initial Auth/Master routes. Before treating this as runnable parity, execute gofmt/go test/go build and fix any compile issues. Then migrate the real templates and exact flash/redirect behavior. Master access audit logging and full master/company bootstrap semantics remain to be completed. Repair remains read-only.


### Latest handoff — 2026-10-06 template/tenant pass
- Fixed the concrete tenant compile failures reported by CI (undefined time references) and corrected the CSRF test fixture to set MasterImpersonation=true.
- Added internal/web with embedded templates and replaced several placeholder HTTP responses with rendered Persian RTL HTML.
- Section selection now has explicit Repair/Production permission gates before mutating AppSection.
- Current templates are a migration foundation, not yet a claim of pixel/behavioral parity; exact flash semantics, setup bootstrap, master audit/access logging, and the remaining 65-template surface are still pending.
- Next AI should verify the latest GitHub Actions run, then continue exact tenant/master bootstrap and app.py route migration. Do not claim tests pass until the current run is green.


## 2026-10-06 — Permission parity + plan limits
- Exact Repair legacy permission mapping from auth.py was ported into Go migration logic, including production_access -> ALL_PERMISSIONS and one-time migration marker.
- Authentication now runs the legacy permission migration before loading permissions/modes.
- User permission persistence and view/write enforcement remain available through auth Repository methods.
- Tenant CompanyLimit now mirrors Repair company_limit for users/devices and preserves enterprise unlimited limits.
- No CI-green claim is made for these newest commits until GitHub Actions exposes a completed run.


### Latest handoff — 2026-10-06 admin users
- `internal/auth/admin_users.go` now has a transactional creation path with Repair-style permission/mode parsing, production-access derivation, user-limit hook, and production-employee reuse.
- The admin users GET model now supplies `PermissionGroups`; the Persian template already renders permission checkboxes and modes.
- Remaining exact parity work: edit user, create account from an existing production employee, separate role/production-access endpoints, self-session refresh after edit, exact employee unlink/reuse behavior, and exact flash/redirect semantics.
- Latest source compile state must be verified by GitHub Actions; no tests are claimed as passing.
- Repair remains strictly read-only.


### 2026-10-06 handoff update
- Continue from the admin-user parity track.
- Completed: handler compile fix, PermissionGroups view data, core schema type/nullability alignment, canonical permission-key filtering.
- Do not claim CI green: latest checked commit currently has no exposed workflow run.
- Next highest-risk parity items remain edit flow, production employee account creation, role/production-access actions, transactional user creation, and self-session refresh.


- 2026-10-06: Admin user edit parity added transactionally, including permission replacement, production employee link/reuse/unlink logic, single-admin/self-demotion protections, session refresh for self-edit, and route wiring. CI still pending.


### Latest handoff — 2026-10-06 admin users hardening
- Fixed destination permission column-name drift in admin user mutations.
- Creation path is transactional and derives production_access from selected production permissions, with employee reuse.
- UI exposes role/production/reset/toggle/delete actions.
- Verify GitHub Actions before claiming compile/test success; latest commit currently exposes no workflow run.
- Next: add focused handler tests and continue exact Repair admin-user/production-employee view parity.
- 2026-10-06: Admin Users parity pass: full edit form now preserves personnel code, permissions, and access modes; create validation and legacy production-access compatibility aligned with Repair.

- 2026-10-06: Production Master Data foundation added: tenant-aware permission-protected routes plus verified Products/Stations/Machines/Employees/Shifts schema and initial CRUD UI.

- 2026-10-06: Production is frozen for now: no active production routes or new production schema bootstrap; continue migration on Repair core only.

- 2026-10-06: Next session should continue Repair-only migration from the dashboard foundation. Prioritize device management and request creation/search; do not resume Production. Do not claim parity or tests without execution.

- 2026-10-06: Continue Repair-only work. Device registry foundation exists at `/devices`; next inspect/implement exact source device profile/FM107 behavior and then request creation/search. Production stays frozen.

- 2026-10-06: Repair-only. Device CRUD/profile foundation is wired. Next priority: exact FM107 passport persistence/editing and product usage, then request creation/search. Do not invent Excel template; source workbook must be migrated first.

- 2026-10-06: Next work area is Repair requests. Foundation exists in internal/repair/requests.go. Before extending it, port exact source validation/duplicate logic and request edit/detail semantics; do not simplify behavior.
\n### 2026-10-06 — Repair request parity continuation\n- Source request constants/helpers and the main request create/search/detail code were re-read directly from Repair.\n- Go request creation now has source-derived work-type/status/device validation, non-admin server-side Jalali datetime enforcement, 90-day duplicate detection, and serializable SQL Server request-number allocation.\n- Added request device-search/history APIs and a request detail route/template; request form now carries the session CSRF token.\n- Important: this is still not full request parity. Edit/review/completion, contractor/material persistence, audit/repair events, notifications, and exact source UI remain to be migrated.\n- The latest implementation has not been compiled/tested in this session. Do not claim green CI/tests.\n- Production remains frozen. Repair remains strictly read-only.\n
### 2026-10-06 — Repair request edit/completion continuation
- Added `/requests/<id>/edit` handling with source-aligned review/search permission gates.
- Added persistence for review fields, progress/completed state, and request-linked `mojry` / `mvademasrafi` rows inside one transaction.
- Added a Persian edit form and edit link from request detail.
- Important parity gaps remain: exact source validation/reference checks for contractor/material rows, event/audit/notification behavior, admin-only delete, and exact UI semantics.
- No build/tests executed in this session. Do not claim green CI/tests. Production remains frozen; Repair remains read-only.

### 2026-10-06 — Repair request event/audit continuation
- Added request event/audit tables and notification tables to company schema bootstrap.
- Request create/edit now record events and audit entries and notify users with `repair.request_review`; contractor/material row structure and quantity validation were tightened.
- Exact source notification deduplication and audit metadata still need parity work; request deletion and full tests remain pending.
- No build/tests executed in this session.

### 2026-10-06 — Repair request deletion parity
- Added `RequestHandler.Delete` and wired `POST /requests/{id}/delete`.
- Deletion is transactional and removes `mojry`, `mvademasrafi`, then `data`; event and audit are recorded before the request row is removed.
- Permission is aligned to the existing `repair.request_review` endpoint permission in Go; source route was admin-only, so this should be revisited against the exact migration permission model before final parity sign-off.
- Automated build/test verification remains pending.


### 2026-10-06 — Request parity hardening
- Re-read current Repair source around request_edit, request_complete, and request_delete.
- Current source request_complete transitions pending to in_progress on GET but does not enforce the older documented review_locked_by/review_locked_at ownership lock; Go follows the current source rather than inventing a lock.
- Go request deletion is now admin-only.
- Go request edit validates contractor/material references and uses canonical SafeNextURL.
- /requests/<id>/complete is wired through the review handler.
- Latest request changes have not been compiled/tested in this session; do not claim green CI/tests.
- Production remains frozen; Repair remains strictly read-only.

## 2026-10-06 — CI route syntax fix
- The latest CI failure was confirmed from job logs: `cmd/server/main.go` had an extra `)` closing the `/devices/` route.
- Fixed on `main` in `0cc1f88f3c56f481c91d80d1165f0720c63c0a4b`.
- Verify the new workflow before treating the repository as build/test clean.

### Latest handoff — 2026-10-07 FM107 passport continuation
- Repair remains read-only; all changes are in `Industrial`.
- Added `/devices/{cod}/profile` POST persistence for the existing `machine_passport` 17-field schema and `machine_product_usage.product_flags` JSON.
- Device deletion is now transactional across `machine_product_usage`, `machine_passport`, and `dastgahjadid`.
- Device create/edit/delete forms now carry the signed-session CSRF token.
- This is a migration foundation, not full FM107 parity: the source Excel template/export is still pending because the destination currently has no Excel library/reference workbook.
- Next priority: inspect/migrate the source FM107 workbook/export safely (without inventing a template), then continue Repair request/search parity and focused tests.
- No build/test/CI-green claim has been made.

### Latest handoff — 2026-10-07 FM107 Excel export
- FM107 export is now available at `/devices/{cod}/profile/export`.
- Export is a valid XLSX generated with Go standard library only; no new external dependency was added.
- Export columns cover device code/name, all 17 passport fields, and product usage JSON.
- Exact historical FM107 template import/export parity remains pending because `لیست_ماشین_آلات_مرجع.xlsx` is referenced by Repair but is not present in its Git tree or in `Industrial`.
- Next priority: migrate request search/export parity and focused tests, unless the reference FM107 workbook is supplied.


## 2026-10-07 — انتقال جستجو/خروجی درخواست‌های تعمیرات
- مسیر `/requests/export` به Go app اضافه شد.
- خروجی Excel با همان جستجوی درخواست فعلی پشتیبانی می‌شود و فیلترهای متن/تاریخ/وضعیت/وضعیت عملیاتی را به SQL منتقل می‌کند.
- فایل XLSX بدون وابستگی خارجی و با شیت RTL تولید می‌شود و لینک خروجی در صفحه جستجوی درخواست‌ها اضافه شد.
- خروجی شامل شماره، تاریخ، کد و نام دستگاه، درخواست‌کننده، شرح نقص، شروع/اتمام، وضعیت درخواست و وضعیت دستگاه است.


## 2026-10-07 — تکمیل parity درخواست تعمیرات
- جزئیات درخواست اکنون تاریخچه رویدادها، مجری‌های انجام کار و مواد/قطعات مصرفی را نمایش می‌دهد.
- وضعیت درخواست به برچسب فارسی نمایش داده می‌شود و برای درخواست‌های در انتظار بررسی مسیر شروع بررسی در دسترس است.
- صفحه جستجو فیلترهای وضعیت، بازه تاریخ، کد دستگاه و درخواست‌کننده را در کنار جستجوی عمومی ارائه می‌کند.


### Latest handoff — 2026-10-07 request edit prefill
- Request edit now restores saved work-type flags, operational status, department/delay flags, contractor rows, and material rows.
- Existing child rows are loaded by internal `data.id`, and edit persistence replaces child rows using the same key.
- This removes the main usability gap where editing a request required re-entering contractor/material data.
- Next: run/verify formatting, build, tests and CI; then do an end-to-end manual request workflow test.
- Do not claim CI/tests are green until an actual completed run is available. Repair remains read-only.


### Latest handoff — 2026-10-09 CI verification and request search parity
- Verified GitHub Actions run [37908794138](https://github.com/saiedrahimi252/Industrial/actions/runs/37908794138) for main commit b2bb8c31ea8ac534e0ef240c34bdd9942dd0c6d5: completed successfully. The workflow ran gofmt, go mod download, and go test ./.... This is CI evidence for that exact commit only; go vet, go build as a separate command, SQL Server integration, and manual runtime parity were not verified.
- Compared Repair's current app.py request search/export behavior with Industrial's internal/repair/requests.go and request_search.html. Repair search supports total count, page/per_page (default 25, bounded 10–100), and redirecting out-of-range pages; Go search currently returns TOP 100 with no pagination/count. This is a confirmed parity gap.
- Next: implement source-compatible request search pagination/count and preserve all existing filters in pagination links. Add focused tests where practical; then update status/work log. Repair remains read-only and Production remains frozen.


### UI adjustment — 2026-10-09
- Removed the shared `site_header` navigation bar from `internal/web/templates/select_company.html` so the initial company-selection screen opens without the application navbar. The company-selection form and master-login link remain unchanged.
- Change commit: 8742089b25967a0e876dc4ba78df5327b00788d1.
- Template change has not yet been verified by a browser/manual runtime check.


### UI adjustment — section selection — 2026-10-09
- Removed the shared `site_header` include from `internal/web/templates/section_select.html`, so the repair/production selection screen no longer displays the app navbar. Company name, greeting, section cards, and logout link remain.
- Commit: 72186176fa5f7ef9ff5d7e2e2aab59936f195743.
- Browser/manual verification pending.


### UI fix — Repair section navbar — 2026-10-09
- Adjusted `internal/web/templates/site_header.html` so the repair navbar wraps instead of forcing all navigation items into one non-wrapping horizontal row. At narrower widths, navigation moves to its own row; mobile dropdowns are constrained to the viewport and can scroll vertically.
- Implementation commit: dfb16882754663cb51a9f715c48383db215d8075.
- Browser/manual verification is still pending; do not claim visual validation until performed.


### Device passport entry UX — 2026-10-09
- In `internal/web/templates/devices.html`, made the passport action a prominent `ویرایش شناسنامه` link and renamed the separate device-master-data action to `ویرایش اطلاعات دستگاه` to distinguish the two destinations.
- Commit: 62b2673f9f7c59c10a23a6600d14cd34b7f9339f.
- Verified the updated template content through GitHub; live browser navigation and database-backed profile loading have not been tested.


## 2026-10-09 — Device passport query compatibility
- Follow-up to the reported `device query failed` on the machine passport page.
- In `DeviceHandler.Profile`, load required device identity (`cod`, `name`) independently from optional target metrics. A tenant with a legacy `dastgahjadid` schema can now open the passport form even if target metric columns are unavailable; missing metrics remain empty.
- Commit: 5a964b1e2b0cf81b1c5a4a9651db4c39fc4514b1.
- Runtime SQL Server/browser verification is still pending. Repair remains read-only; Production remains frozen.

## 2026-10-09 — Follow-up for persistent device query error
- The same generic `device query failed` message could also originate from the `/devices` list query, which still selected optional target-metric columns. Changed the list to load required identity fields first and read target metrics separately, so missing legacy metric columns no longer block the device list/profile flow.
- Added server-side diagnostic logging for identity-query/scan failures and optional metric-query failures. The browser still receives a generic error; logs are needed to diagnose any remaining identity/database failure without exposing SQL details to users.
- Commit: 269fd9a5fcdba08c2b96285ac3694bbb7349a307. Live database/browser verification is still pending.

## 2026-10-09 — Root cause fix for device passport SQL errors
- Identified a concrete SQL Server compatibility bug: `internal/repair/devices.go` used `?` parameter markers, while this project’s `github.com/microsoft/go-mssqldb` queries use named/ordinal markers such as `@p1` (as already used in `internal/tenant/repository.go`). Converted device registry, passport, target-metric, and product-usage statements to `@p1`…`@p22` in argument order.
- Commit: 607a5ef5f66a707aca880b5f75a02f94dd521f44.
- This is a source-level root-cause correction; live SQL Server/browser verification has not been performed.


## 2026-10-09 — Follow-up on live `Incorrect syntax near '?'` log
- The user supplied a live log: `device passport identity query failed for cod "CNC010": mssql: Incorrect syntax near '?'`.
- Re-fetched `main` from GitHub and verified `internal/repair/devices.go` currently executes the identity lookup as `SELECT cod,name FROM dastgahjadid WHERE cod=@p1` (not `?`); the same file's passport and metrics queries also use `@p1`-style parameters. `cmd/server/main.go` routes `/devices/{cod}/profile` to this handler.
- Therefore this live error does not match the current source at `main`. Most likely the running service is using an older/different build or deployment artifact, though a different runtime code path cannot be excluded from this log alone. Do not keep changing the already-correct query blindly.
- Next diagnostic: verify the deployed image/binary build SHA or release version equals the source commit containing `607a5ef5f66a707aca880b5f75a02f94dd521f44`; rebuild and restart/redeploy from current `main`. If it already matches, capture the exact SQL statement sent at runtime and trace the actual deployed handler. Do not log credentials or sensitive parameter values.
- No production deploy, live SQL test, or end-to-end verification was performed in this session.


## 2026-10-09 — Row-by-row product usage in machine passport
- Replaced the visible raw JSON editor under “کاربرد دستگاه در محصولات” with repeatable rows for product name and machine usage, including add/remove row controls.
- The profile handler converts those rows to the existing `machine_product_usage.product_flags` JSON map, preserving the current database contract and legacy JSON submission fallback. Existing map entries are loaded into editable rows in stable name order.
- Code/template commits: `40324601de06ae0d81483436e90b53658672089f`, `911919716efacd21716bd3554d7b8b3ad5e78786` (handler implementation started at `3a7826eb350569ef1ac77d287174d9a6b92f79c1`).
- Not yet verified by Go build/tests or live browser/database interaction; do not claim runtime validation. Repair remains read-only; Production remains frozen.


## 2026-10-09 — Align page styling with request registration
- User confirmed the goal is to make other screens visually consistent with the request-registration page.
- Added shared RTL typography, background, spacing, panels, form controls, tables, and responsive layout rules to `internal/web/templates/site_header.html` so screens that include the shared header inherit a common baseline.
- Rebuilt `internal/web/templates/consumables.html` with the shared header, responsive filter form, panel layout, and scrollable results table; this screen previously had no shared header and minimal standalone markup.
- Commits: `8eea8e176ef6b372e4322d03e006f09a87325ed6` (shared styles), `875fb5ec2078e6d120a641bb30ea747ccdf29820` (consumables page).
- This is a first consistency pass, not a guarantee that every legacy template is pixel-identical. Browser/manual verification and Go tests have not been run in this pass; no live deployment is claimed.


## 2026-10-09 — Review queue shows incomplete requests by default
- Updated `/requests/pending` so opening «بررسی و انجام» loads incomplete requests immediately without requiring a search. The list excludes rows marked completed by either `is_completed=1` or `status='completed'`, and orders newest first; the optional search filters this same incomplete-only set.
- Reworked `requests_pending.html` to explain the default list, retain the search box, provide a clear-search link, and use a responsive table layout.
- Commits: `7bce91b1c0fdb4486992336fd408152498257395` (handler), `faee1c7b582d29ac4818f96b62fd6187d98b0776` (template).
- Not yet verified against a live SQL Server or browser; no deployment or test success is claimed.


## 2026-10-09 — Request search device filters
- Split the combined device filter into separate `کد دستگاه` and `نام دستگاه` inputs, positioned together in the responsive filter grid.
- Added live device suggestions from `/api/devices-search` while typing; selecting a suggestion fills both fields and runs the request search.
- Request search and Excel export now accept separate `device_code` and `device_name` filters. Existing `device` query compatibility is retained.
- Validation note: changes were committed to `main`; no live browser/database test was run.


## 2026-10-09 — Device management header layout
- Fixed `devices.html` page-level body sizing that constrained the shared navigation header to a centered 1100px body with a top margin.
- The shared header now sits in a full-width page shell; device management content remains centered in a responsive `.page-content` container and uses the common palette.
- Not browser-verified in the live environment.


### Latest handoff — 2026-10-09 review queue dates and device status
- `/requests/pending` now selects and displays `tarikhdarkhast` and `timedarkhast` as the request registration date/time.
- The queue is sorted by operational device status first (`stopped`, `will_stop`, `running`, then unknown), and within each group by newest registration date/time and request ID.
- The template uses red/yellow/green labels for stopped / likely to stop / running, respectively; unknown status is neutral.
- Commits: `02e0fa10024f2ee109ec365c34195fc58d7d9d89` (handler), `8c52659986a4733dd21f4eee490daf1388bc1c82` (template).
- SQL Server/browser runtime validation has not been performed; do not claim deployment or live verification.


### Review queue action follow-up — 2026-10-09
- Changed the «بررسی / ادامه تعمیر» link in `requests_pending.html` from `/requests/{id}/edit` to `/requests/{id}/complete`, which is the existing handler path that transitions a pending request to in-progress before rendering the review form.
- Commit: `f110b7d047099ef00cfe9e72d41fea2c3edc67ee`.
- This route is present in current `cmd/server/main.go` via the `/requests/` handler. The live 404 has not been reproduced; browser/runtime validation and deployment verification remain pending. If the 404 persists, capture the exact URL and whether the deployed build matches current `main`.


## 2026-10-09 — Request review failure diagnostics
- Added server-side logging for the SQL error that triggers the user-facing “بررسی درخواست انجام نشد” response when opening `/requests/{id}/complete`.
- On the Windows host, keep the CMD window open while reproducing the issue; the detailed database error should be written to the process console. Do not expose raw database errors in the browser response.
- This change improves diagnosis; it does not by itself confirm or fix the underlying database/schema/runtime issue.


## 2026-10-09 — SQL Server request review parameter fix
- Changed the request-review status update predicate from `?` to `@p1`, matching the SQL Server driver’s parameter syntax used by this code path.
- The Windows server must pull `main`, stop the existing process, and restart `go run .\\cmd\\server` before the fix is active.
- Confirm by opening the same request again and checking whether the SQL syntax error disappears; live runtime has not been tested from this session.


## 2026-10-09 — Request review 404 follow-up
- The user confirmed request 1822 appears in the list and the review link is being opened, but the page returns 404.
- Updated the request detail SELECT in `RequestHandler.Edit` to use SQL Server parameter syntax `@p1`; this query previously used `?` and converted any query error to `http.NotFound`, hiding the database error as a 404.
- Added a server log for this detail-query failure and changed the GET-side existing contractor/material lookups to `@p1` as well.
- Commit: `15d0ce4768a95199048d2270921fa4bc779ccda9`.
- Runtime verification on the Windows host is still required; if it remains 404, capture the CMD output and confirm the running source is updated.


## 2026-10-09 — Nullable request fields in review form
- The Windows runtime reported a Scan error for NULL `sharhekareanjamshode` while opening request 1822, which was being returned as 404.
- Updated the main request-edit SELECT to use SQL Server `ISNULL(column,'')` for nullable text fields and `ISNULL(column,0)` for nullable flags, preserving the database values while presenting safe defaults to the Go form model.
- Commit: `ac078a7b9c841e6c72bd93d6c97d479fcfa72150`.
- Windows runtime verification remains pending.


## 2026-10-09 — Request review UI refresh
- Inspected the read-only `Repair` templates `request_complete.html` and `request_edit.html` for the established workflow: request summary, repair work, contractor rows, materials rows, and distinct save/complete actions.
- Restyled `internal/web/templates/request_edit.html` in `Industrial` with responsive RTL layout, clear section hierarchy, compact status/number header, improved inputs/tables, and persistent action buttons while keeping the existing Go template data and form field names.
- `Repair` remains read-only. UI behavior and Go template rendering still need runtime verification on Windows.
- Code commit: `097c1d5b9e8577fcce2f97bf55ba3836fd2fae2d`.

- Follow-up commit `154adbe10eb139b26d5187758f93fc8364df6e54` retains the request work-type checkbox fields in the refreshed form.


## 2026-10-09 — Compact request information summary
- The review form's first section now presents request data as labeled summary cards in the requested order: request date/time, requester, device code/name, requested work type, fault description, and device state at submission.
- Added date/time/requester fields to the review handler SELECT with SQL Server `ISNULL` defaults; selected work-type flags are retained through hidden inputs when the summary is submitted.
- Commits: handler `98c7d07c2a4e7861ff267225e88e9373770e4079`; template `e65a4b0a28185a3df535578548bd92fe2472f398`.
- Runtime rendering and form submission on Windows still require verification.


## 2026-10-09 — Request edit form input usability
- Separated the repair form's related-work units from delay causes into distinct labeled groups.
- Added client-side date formatting (YYYY/MM/DD) and time formatting (HH:MM) for start/end dates and times, contractor dates, and contractor labor-hours fields; downtime duration remains untouched.
- Changes are committed in `7904c83bb1b9ec0950bc3c5acea21ec07575caad`. Runtime behavior has not been verified on the Windows Server deployment.


## 2026-10-09 — Go syntax fix
- Fixed a missing statement separator between the request detail `.Scan(...)` call and its `if e != nil` check in `internal/repair/requests.go`.
- Commit: `dca17b1a08536ef4a4b994a86c075b9ecab218d1`. A local Windows build has not been run from this session.


## 2026-10-09 — Request operational status badge
- Styled the “وضعیت دستگاه هنگام ثبت درخواست” summary value as a colored Persian status badge: red for stopped states, green for known running/active states, amber for other/unrecognized values or missing status.
- Template commit: `7b7c670b970278bf8d3021f75740dbe98faea8a9`. Runtime rendering has not been verified on the Windows Server.


## 2026-10-09 — Related units and delay causes refined
- Restricted “واحدهای مرتبط با انجام کار” to برق and مکانیک only. Moved ابزارسازی، تأمین قطعه، کنترل، تأسیسات، تولید، and سایر علل تأخیر into “علل تأخیر”. Existing checkbox field names remain unchanged.
- Template commit: `b1254ad4725409c9872b04f0afa99a5a8af13c66`. Runtime verification pending.


## 2026-10-09 — Searchable consumable parts
- In the request completion form, replaced the consumable part native select with a text input backed by a datalist. Typing part names now shows matching suggestions labeled with part code; selecting an exact suggestion fills the unit and add-row uses the matching code/name/unit. Quantity and submitted field names are preserved.
- Template commit: `9e20cb700102255e971312cba82537d492c8a7c7`. Windows runtime verification pending.


## 2026-10-09 — Reject unlisted consumable parts
- Consumable rows in the request completion UI require choosing an exact datalist suggestion. Added server-side validation on new request submission to confirm each posted item code exists in `kalajadid` and its name matches the catalog; invalid/non-catalog items are rejected before creating the request. The edit/complete handler already performed equivalent code/name validation.
- Backend commit: `9318a806ce5ed85080d31982bb34388140593d5b`. Runtime verification pending.


## 2026-10-09 — Fix date auto-formatting
- Corrected the date mask so it inserts separators based on digit count (`YYYY/MM/DD`) rather than formatted-string length; this fixes malformed dates while typing. Existing contractor date/hour row inputs now also receive the date/time masks and numeric input limits.
- Template commit: `9ba1a2f3f3a89c44c80aac37a711da85ec8d563b`. Windows runtime verification pending.


## 2026-10-09 — Follow-up date mask fix
- The previous mask still had an incorrectly escaped JavaScript digit-filter regex (`/\\D/g`), so it did not reliably strip non-digits. Corrected it to `/\D/g` before applying the Jalali `YYYY/MM/DD` separators.
- Template commit: `36084b380a7a4670f22dc9c06eb0b676b2d6e52d`. Windows runtime verification pending.


## 2026-10-09 — Date/time mask digit normalization
- Fixed date/time input masking to normalize Persian (`۰۱۲۳...`) and Arabic-Indic (`٠١٢٣...`) numerals to ASCII digits before filtering and adding `YYYY/MM/DD` or `HH:MM` separators. Previously `/\D/g` removed these numerals, which could make dates and times appear blank or malformed when typed with a Persian keyboard.
- Template commit: `07f33e6d0eccab79bf421a84b016f9418ebd71f5`. Windows runtime verification pending.


## 2026-10-09 — Persian device status label
- The request summary now displays common English operational values (`stopped` / `running`, including capitalization variants) as `متوقف` / `در حال کار`; existing Persian and other values remain unchanged.
- Template commit: `6a6d89aa1d4b6b07c250754b853ee1e5f16b930d`. Windows runtime verification pending.


## 2026-10-09 — Admin-only actions in request search
- Added per-row «ویرایش» and «حذف» actions to the request search results, rendered only when the session role is `admin`.
- The search handler now passes the role to the template; direct GET/POST access to `/requests/{id}/edit` is also restricted to admins, and delete remains server-side admin-only. Deletion prompts for confirmation and returns to `/requests`.
- Commits: template `1e4d8edece4fa2e4af20efd5e9e3ad694e02c123`, role data `b62cd74f8f4ca122950c6eb1ed99e4b6439333e3`, redirect `9b50f1ca1f174b9f8379644af5d1d561bfbefd11`, edit authorization `a9b137b8ea44d141a2c7d89bbe8110fb82ecb0da`. Windows runtime verification pending.


## 2026-10-09 — Full-width request review page
- Removed the fixed 1180px maximum width from the request review/completion page wrapper. It now spans the available viewport width with consistent side padding, closer to the request search page.
- Template commit: `059cde7f4de01a3f6cc43a841df6dd8644943430`. Windows runtime verification pending.


## 2026-10-09 — Persian request status in search results
- Updated only `internal/web/templates/request_search.html` so known request status codes (`pending`, `in_progress`, `completed`, `cancelled`) display as Persian labels in the request search results table. Unknown values remain visible unchanged.
- No other application source files were changed for this task. Template commit: `bf0712b7734dd8542fe2c05968828bee3c5d6867`. Runtime verification pending.


## 2026-10-09 — Dashboard request status labels
- Updated only `internal/web/templates/dashboard.html` so recent-request statuses are displayed in Persian for common lowercase/uppercase English variants and existing Persian variants. `in_progress` variants now consistently display as «در حال بررسی»; cancelled variants display as «لغو شده». Unknown values remain visible unchanged.
- No other application source files were changed. Template commit: `fdef9f7d511dbb736434dac416ce9c92ba15cec1`. Runtime verification pending.


## 2026-10-09 — Dashboard full-width layout
Updated `internal/web/templates/dashboard.html` to override shared legacy `max-width` rules so the dashboard heading, statistic cards, and recent-requests section use the available viewport width. Added responsive card sizing and horizontal scrolling for the recent-requests table on narrow screens. Commit: `ceaf40a33e6514e9b2f3848b0dcc6c4029d2e16a`.


## 2026-10-09 — Full-width layout across application sections
Reviewed shared layout CSS and found common legacy selectors constraining pages to fixed maximum widths. Added high-priority shared overrides in `internal/web/templates/site_header.html` for `.page`, `.page-content`, common content containers, panels, forms, tables, and dashboard sections, with smaller side padding on mobile. This complements the dashboard-specific full-width fix. Commit: `7632a805ecfe57589fa685ab89e670972bb35b0d`. Runtime verification on Windows Server remains outstanding.


## 2026-10-09 — Allow editing all requests from search
The request search table now shows the Edit action for every result, not only admins. The `/requests/{id}/edit` route no longer imposes a separate admin-only restriction; it still requires the existing `repair.request_review` or `repair.request_search` permission (admins remain allowed through `allowed`). Delete remains admin-only. Code commits: template `7e42466e9f87ec1baf615f813cddea13d322be39`; handler `fb32ac957fa0285b91e2d3fed978e4f94fb36b7d`. Runtime verification not performed.


## 2026-10-09 — Make all request fields editable
Expanded `internal/web/templates/request_edit.html` so the original request date/time, requester, device code/name, device operational status, requested work types, and fault description are editable alongside the existing repair details, contractor rows, and material rows. Updated `RequestHandler.Edit` to validate required request fields and at least one requested work type, and to persist the edited request date/time and requester in `data`. Code commits: template `8ca32d40ceaf92b0bd8c5c4e1149b4d47b1571d3`; handler `f73dbefdf6e2cd0e03135066fbaeb293a2050180`. Runtime verification not performed.


## 2026-10-09 — Fix edit validation for existing device records
Fixed the request-edit POST validation so a request can be continued when its existing device code/name pair is unchanged, even if that legacy pair no longer matches the current device catalog. If the user changes the device code or name, the new pair must still match `dastgahjadid`. Commit: `a310d0c6ba0d06ab9fb3de76564fec2b49f5ef81`. Runtime verification not performed.


### 2026-10-09 — Request edit 404 compatibility
- Updated the request edit handler to resolve the URL identifier against either `data.id` or `data.shomare_darkhast`, preferring the internal row ID when both match.
- This prevents a direct/legacy `/requests/{number}/edit` URL from returning 404 solely because the displayed request number differs from the internal row ID.
- Code commit: ff9dc65f1f588d734db986dd4ec374e89f7b9a52.
- Runtime verification against the user's Windows Server/database has not been performed.


### 2026-10-09 — Fix 404 after completing a repair request
- The post-completion redirect opens the request detail page. That page scanned nullable SQL Server text columns directly into Go strings, and a NULL value could cause scanning to fail and be incorrectly shown as 404.
- Wrapped nullable detail fields with `ISNULL(...,'')` and added server-side logging for detail-query failures so empty optional fields no longer trigger the not-found response.
- Code commit: `44735789ac3cce57357585ed5b73a68295509a3c`.
- Runtime verification on the user's Windows Server/database has not been performed.


### 2026-10-09 — Fix 404 from request review/continue links with trailing slash
- The `/requests/` router now normalizes one trailing slash before deciding whether a path is an edit/complete/delete endpoint. A URL ending in `/complete/` previously fell through to the detail handler and could return 404.
- Code commit: `f51b884afbbfa6d9538689353cb249d4ea53bcaa`.
- Runtime verification on the user's Windows Server has not been performed.


### 2026-10-10 — Diagnose and harden request edit 404 resolution
- Reworked edit URL lookup to try the internal `data.id` first, then separately look up the displayed `shomare_darkhast` as text. This avoids SQL Server implicit-conversion edge cases in the previous combined predicate.
- Added server logs that distinguish an actual missing request from an identifier-resolution SQL error; if the issue persists, the server console should show which case occurred.
- Code commit: 79cec65cc4e5e551673c17fdecb7b2e29b17d8a2.
- Runtime verification on the user's Windows Server/database has not been performed.


### 2026-10-10 — Fix 404 after saving a request
- The save handler redirects to the request detail page. Updated the detail handler to resolve the URL identifier using the internal row ID first and the displayed request number as fallback, consistent with the edit handler; added clearer server logs for lookup failures.
- Code commit: 80266bfee1e7c02fe54f0ec9b99b629c017fbfa3.
- Runtime verification on the user's Windows Server/database has not been performed.


## 2026-10-10 — MTTR/MTBF report parity work
- Expanded the Go MTTR/MTBF report to list catalog devices, filter by date range, accept daily operating hours, sort by MTTR/MTBF, show repeated failures, downtime, historical baseline/target/acceptance columns, and distinguish MTTR/MTBF status.
- The Repair repository remains read-only. Historical calculations were ported as a first pass; verify with production-like SQL Server data before treating results as fully equivalent. No runtime test was performed.

- Follow-up correction: MTBF available-hours now uses the selected date span (or current Jalali month) and historical monthly day counts. Still requires runtime/fixture validation.

## 2026-10-10 — MTBF empty device table fallback
- Diagnosed that the report only listed rows from `dastgahjadid`; older tenant databases may have request history in `data` while the device catalog is empty.
- Added a fallback: when the catalog produces no rows, build the visible device list from distinct non-empty `codedastgah` values in `data`, so historical devices still appear in MTBF/MTTR. Added query/iteration logging for catalog and fallback failures.
- SQL Server placeholders in the current-period failure query were changed to `@pN` markers in this path.
- Code commit: `3108a4324c33b3025a83f205f4e1dac501b84ab6`.
- Runtime verification on the user's Windows Server/database has NOT been performed. Fallback only helps when request-history rows exist; if both catalog and request history are empty, the report has no device source to display.


## 2026-10-10 — MTTR/MTBF numeric descending sort
- Corrected report sorting to compare MTTR/MTBF values numerically in descending order, instead of lexicographically comparing their formatted strings (which could place 9 above 100).
- Rows with non-numeric placeholders such as «بدون خرابی» or «—» are placed after numeric results.
- Runtime/build verification was not performed in this session.


## 2026-10-10 — MTTR/MTBF numeric descending sort
- Corrected report sorting to compare MTTR/MTBF values numerically in descending order, rather than lexicographically comparing formatted strings.
- Non-numeric placeholders such as «بدون خرابی» and «—» are placed after numeric results.
- Build/runtime verification was not performed in this session.


## 2026-10-10 — MTTR/MTBF report logic aligned with Repair
- Reworked `ReportsMTBF` to follow Repair's report rules: current failures count only accidental/repeated breakdowns, repeated failures are counted independently with `tekrary=1`, current MTBF uses the selected valid date range (or selected month when a full range is not supplied), and historical targets average per-month MTTR/MTBF for months with failures before the current Jalali year.
- Fixed the historical SQL Server query to use `@p1`/`@p2` parameters; query errors are logged instead of silently suppressing the historical baseline. Kept the older-database device-history fallback and numeric descending sorting.
- Source commit: `eb415fe5ae87dbe0a77119458cfc617d690317df`.
- Build, database, and browser/runtime verification were not performed in this session; confirm against the company's SQL Server before treating the report as fully validated.


### Follow-up — Match MTTR/MTBF status edge cases
- Aligned status labels for devices with no current-period failures to the reference Repair logic when a historical baseline exists.
- Follow-up code commit: `ada1c5999aa49bec86b855cec6c29470289631d5`.
- Runtime/build validation remains outstanding.


## 2026-10-10 — MTTR/MTBF status color parity
- Updated the MTTR/MTBF report template to color metric values and status labels like Repair: green for target met, yellow for within acceptance, red for outside acceptance, and neutral for missing historical baseline/no breakdown; added a legend and highlighted the currently sorted metric column.
- This is a template-only UI change; build and browser/runtime verification were not performed.


## 2026-10-10 — Persistent login lockout policy
- Updated the login handler to render Persian error messages on the login page rather than returning a generic plain-text error page for bad credentials and lockout states.
- Added SQL Server-backed per-account failure tracking in `internal/auth/login_security_db.go`: five failed attempts cause a 15-minute lock; a second set of five failures permanently disables the account and invalidates existing sessions via `session_version`.
- The administrator's existing Users > active/inactive toggle now resets the lockout state when reactivating an account, enabling manual review and unlock.
- Added a visible error style to the login template. The pre-existing in-memory per-IP limiter remains as an additional layer.
- Database schema changes are applied lazily by the login-security repository against the selected company database. Confirm SQL Server permissions and schema compatibility in deployment.
- Build, automated tests, and live login/browser verification have NOT been run; do not claim runtime validation.
- Repair remains read-only.


## 2026-10-10 — Fix MTTR/MTBF blank report template
- Found a Go HTML template scoping error: inside `{{range .Rows}}`, the metric-highlight condition referenced `.SortBy` on each row, but `SortBy` belongs to the page-level view model. This can make template execution fail and leave the report blank.
- Updated template conditions to use `$.SortBy` (the root view model) for the selected metric column.
- Code commit: 0f21bc04080ea559443238539093e28977d8f6dc.
- Build, browser/runtime, and SQL Server verification have NOT been performed; verify on the target Windows Server. Repair remains read-only.


## 2026-10-10 — Historical MTTR/MTBF baseline uses all months
- Made the historical-month selector explicitly show «همه ماه‌ها (میانگین سال‌های قبل)» instead of presenting individual months.
- Historical target calculations aggregate monthly MTTR/MTBF across all prior Jalali years and all months with recorded failures; the selected historical month no longer narrows that baseline.
- When no valid date range is supplied, daily available hours for the current-period MTBF use the current Jalali month independently of the historical baseline selector.
- Code commits: `c4c3444b8efce64c448226070138909fb743266d`, `622f97593ecf4a4a0ca72c296ab30beba6b27ede`.
- Build, SQL Server, and browser/runtime validation were not performed. Repair remains read-only.


### 2026-10-10 — MTBF operating hours are monthly
- Changed the MTBF report input from daily operating hours to total monthly operating hours.
- Current-period available hours use the monthly value directly for a full month; for a selected date range, the value is prorated by selected days over the current Jalali month's length.
- Historical monthly MTBF baselines now use the entered monthly hours directly instead of multiplying a daily value by each historical month's days.
- Code commit: `f574c80fad122b6957db2b14f87002a178c33fe6`; template commit: `d0f2b1720faa40f43aae4b758d3442d33588b140`.
- Build, calculation, SQL Server, and browser/runtime verification were not performed. Repair remains read-only.


### 2026-10-10 — MTBF/MTTR calculation correction
- Current-period MTBF/MTTR count only unexpected failures (etefaghi=1); tekrary=1 remains a separate repeated-failure count, aligned with the existing monthly KPI definition.
- Report defaults to the current Jalali month-to-date and 475 monthly operating hours. Hours are prorated month-by-month across selected ranges using each Jalali month's actual length.
- Invalid/reversed date ranges are rejected; MTBF is not clamped to zero if downtime exceeds available hours.
- MTTR precision is four decimals and MTBF precision is three decimals, matching the monthly KPI calculations.
- Added focused tests in internal/repair/mtbf_test.go for same-month, cross-month, and invalid ranges.
- Commits: c7229da6d2a5e87204619bade8d61e2136c96ab5, 655c75978d590e8cba2fe8b2834964db1b00d358, 0b914d96803655be43999366900804d8ad30e591, a6c6d7f9af82f5b6d65701dd154680e31e654c41, b3f280a998ee05bd060a7496745b80ccf7e0da48.
- IMPORTANT: No local gofmt/build/test or SQL Server/browser runtime verification has been performed yet. Check GitHub Actions before claiming test success. Repair remains strictly read-only.


## Mandatory versioning gate for every future AI change
- Before finishing or committing ANY application code change (including Go, templates, JavaScript, CSS, SQL/schema, UI-only changes, and bug fixes), increment `Current` in `internal/version/version.go` using semantic versioning and add a dated entry for that exact version at the top of `CHANGELOG.md`.
- This is mandatory, not a suggestion. Never leave a code change unversioned. If version or changelog is missing, stop and complete both before committing.
- Confirm the company-selection page reads the central version constant; never hard-code the displayed version.
- Only a pure HTTP listening port/address change is exempt. If any other code behavior changes in the same work, increment the version.
- Run/check the repository's version validation workflow before declaring the change ready. Do not claim tests passed unless they actually passed.


### 2026-12-08 — PM checklist generation correction (Industrial 1.15.0)
- Fixed `internal/repair/offline_inspection.go`: failure history is now used only to infer preventive inspection controls; original failure descriptions are never copied into the checklist as “پیگیری مجدد”.
- Only repair records with a non-empty `sharhekareanjamshode` are treated as completed history. Open requests are not converted into PM checklist items.
- Similar failure themes are consolidated into a single inspection control, existing checklist items are skipped, and generated suggestions are capped at 15.
- Added focused tests for failure-to-control conversion, raw-text exclusion, deduplication, and the 15-item limit in `internal/repair/offline_inspection_test.go`.
- Version and changelog updated to 1.15.0. GitHub commit: `5bd7c06292d604e2db226f49ffb9feccb93bedb1`.
- Automated test/CI status is pending; do not claim tests passed until a completed workflow is available.


### 2026-12-08 — Group matching maintenance recommendations (Industrial 1.15.1)
- Grouped recommendation rows by device code, inspection type, recommended date, and recommended interval. Different dates/intervals remain separate rows.
- Grouped rows show the component names and count; the register-visit link passes the exact component IDs to the form.
- Preventive visit GET filters the displayed checklist to the selected group; POST validates those IDs against the selected device/type and saves each component result separately. Manual visits without a component selection retain the full device checklist.
- CSV export remains item-level and unchanged.
- Added `TestGroupMaintenanceRecommendations` in `internal/repair/maintenance_recommendations_test.go`.
- Version/changelog updated to 1.15.1. Automated tests and Windows Server/browser runtime verification have NOT yet been performed.

### 2026-12-08 — Formatting follow-up (Industrial 1.15.2)
- Applied gofmt to the recommendation grouping implementation after the initial CI formatting step. GitHub Actions created formatting commit `e15756332b299bac5c900151456ca24741fae1af`.
- Version/changelog updated to 1.15.2 for this formatting code commit. The previous Go workflow completed successfully for the implementation commit; recheck the latest workflow after this atomic metadata update.


### 2026-12-08 — Maintenance recommendation summary (Industrial 1.15.3)
- In `internal/web/templates/maintenance_recommendations.html`, renamed the table column to «خلاصه بازدید» and replaced long component-name lists with «بازدید دوره‌ای اجزای دستگاه» for component groups; device-wide rows display «کل دستگاه».
- The change is presentation-only: grouped component IDs, the full checklist shown on the preventive-visit form, and item-level CSV export remain unchanged.
- Updated `internal/version/version.go` and `CHANGELOG.md` to 1.15.3. GitHub commit sequence starts with template commit `5d78aef1a45b4ac83bff976b79670e626aae8221`.
- Verify the latest GitHub Actions workflows before deployment. Windows Server/browser runtime verification is still required; this change has not been installed on the production server.


### 2026-12-08 — Repeated-failure interval scheduling (Industrial 1.15.4)
- Component recommendations cluster repair-request descriptions using the existing `similarity()` algorithm and its 0.72 threshold from `duplicateRecent`; the component-name match remains the component scope.
- For a repeated description cluster, the average gap between distinct occurrence dates (in days) becomes that component's interval, capped at its configured base interval. The next date is calculated from the latest occurrence in that same cluster.
- Components without a qualifying repeated-description cluster retain their configured base interval; a repeated fault on one component does not shorten other components.
- Whole-device fallback recommendations use the same repeated-description rule with a six-month baseline.
- The recommendation table and CSV show the actual interval unit (days for recurrence-driven intervals, months for base intervals).
- Added unit tests for 40-day and 60-day independent recurrence patterns and base-interval preservation.
- Runtime/database verification on the Windows Server has not been performed. Check GitHub Actions before deployment; do not install automatically.


### 2026-12-08 — Calendar interval follow-up (Industrial 1.15.5)
- Corrected the base-interval cap to compare repeated-failure days against the actual calendar-month date difference, not a rough 30-days-per-month approximation.
- Base intervals continue to advance by calendar months; recurrence-driven intervals advance by exact days.
- Source, tests, version, and changelog are grouped in the versioned pull request so the mandatory version gate validates the complete change set.


### 2026-12-12 — Preventive inspection list uses recorded outcomes (Industrial 1.16.33)
- Corrected `LegacyPageHandler.PreventiveList`: the list no longer reads the 14 legacy checklist flags or treats zero/null values as faults.
- The list now aggregates the saved results from `dbo.device_component_inspections` for the latest 500 visible visits in one parameterized SQL Server query (no per-row N+1 queries). It also parses the targeted recurring-fault outcomes already stored in visit notes using `splitInspectionTargetResults`.
- Only `نیاز به بررسی`, `نیاز به تعمیر`, and `خرابی بحرانی` are listed as follow-up items. Healthy outcomes are omitted; when no follow-up result exists, the page displays the neutral text `مورد نیاز به بررسی ثبت نشده` rather than claiming every item is healthy.
- The component-results table is ensured before querying. An empty visit list skips the batch query. Legacy checklist columns, historical visit records, detail/edit/export handlers, and database values are not modified.
- Added unit tests for the follow-up status filter. GitHub Actions must pass before merge. Production browser/SQL Server verification and deployment have not been performed.


## 2026-12-13 — MTTR passport fallback (Industrial 1.16.37)
- Scope: MTTR target/acceptance values in the MTBF/MTTR report and Excel export only.
- Devices with historical MTTR months keep the existing historical formula unchanged (average monthly MTTR × 0.75 for target and × 1.25 for acceptance).
- When no historical MTTR baseline exists, target and acceptance are derived from the device passport: target downtime / target failure count; accepted downtime / accepted failure count.
- Missing/invalid values or zero divisors display as "—". The MTTR status uses passport thresholds only when both thresholds are valid. No-failure rows remain neutral.
- MTBF calculations are unchanged. Production deployment and Windows Server/SQL Server/browser verification have not been performed.


## FM111 follow-up — Industrial 1.16.42
- The editable FM111 planning fields now include estimated work hours and machine state (متوقف / در حال کار), in addition to proposed production date, proposed production time, and notes.
- Both new values are persisted with monthly drafts and included in the immutable finalized snapshot.
- Existing tenant databases receive idempotent defaulted column additions through the FM111 schema initializer.
- Validate CI before merge; do not claim production deployment or runtime verification unless performed.


## 2026-12-13 — Independent Warehouse header (Industrial 1.17.1)
- Added `internal/web/templates/warehouse_header.html` as a dedicated Warehouse header. It displays the company identity, Warehouse navigation, signed-in user, section switcher, and logout only.
- Updated `warehouse_requests.html` to include the dedicated header rather than `site_header.html`; the shared maintenance header and other sections are unchanged.
- Bumped `internal/version/version.go` to 1.17.1 and added the matching changelog entry.
- CI/build and production browser/SQL Server verification are pending; this change has not been deployed.


## 2026-12-21 — Device vs. non-device classification (Industrial 1.17.55)
- Added `dastgahjadid.is_machine` with a SQL Server default of `1` and `WITH VALUES`, so all existing rows remain classified as machines and new rows default to machines.
- Device management stores the checkbox independently; target/acceptance values are cleared when an item is marked as a non-machine. Passport creation is skipped for new non-machine records, and the passport/profile endpoint returns not found for non-machines.
- Device component APIs reject non-machine records. Daily and preventive inspection creation is blocked for non-machines; old inspection list rows for non-machines are filtered. Maintenance recommendation generation skips non-machines, preventing new inspection schedules for them.
- UI hides target/acceptance values and passport/inspection actions for non-machines. Historical passport/inspection data is retained rather than destructively deleted; it is inaccessible while the classification is off.
- Version and changelog updated to 1.17.55. GitHub Actions must pass before merge. No production deployment or SQL Server/browser runtime verification has been performed.


## 2026-12-30 — Inventory purchase list (Industrial 1.17.59)
- Added `internal/inventory.PurchaseListItem` and a tenant-scoped SQL Server table `dbo.warehouse_purchase_list`, initialized idempotently without changing existing warehouse, repair, stock, or request records.
- Added GET/POST `/inventory/purchase-list`; the server generates the Jalali date and takes the registrant from the authenticated session, ignoring client-supplied values for both fields.
- Added the Persian RTL `warehouse_purchase_list.html` page and a link in the dedicated Warehouse header only. Listing is newest-first; no polling or automatic refresh was added.
- CI/build and SQL Server/browser runtime verification are pending; this change has not been deployed.


## 2026-12-31 — Purchase list independent filters (Industrial 1.17.65)
- Replaced the free-text purchase-list search with independent filters for item name, consumption location, requester, status, and Jalali from/to dates.
- Status filters: pending maps to pending_storekeeper; approved includes storekeeper_approved and manager_approved; rejected includes storekeeper_rejected and manager_rejected.
- Filters combine with AND. With no filters, only today's records are shown. Removed reviewer/manager names and decision notes from search.
- No schema or stock changes; no automatic refresh/polling.
- Validation and production deployment have not been performed.


## 2026-12-31 — Purchase list date validation follow-up (Industrial 1.17.66)
- Validate Jalali date filter format and reject reversed date ranges. Version/changelog included in same commit as source.
- CI and production verification pending.
