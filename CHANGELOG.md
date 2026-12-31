## 1.17.69 — 2026-12-31
- نمایش اقلام «درخواست کالا از انبار» به‌صورت ردیف‌های مستقل، مشابه لیست خرید؛ هر قلم جداگانه دارای شماره درخواست، کالا، تعداد، دستگاه، درخواست‌کننده، تاریخ، وضعیت و پاسخ انباردار است.
- جستجو به فیلترهای مستقل نام/کد کالا، نام/کد دستگاه، درخواست‌کننده، وضعیت قلم و بازه تاریخ شمسی تبدیل شد. فیلترها با هم ترکیب می‌شوند و بدون فیلتر فقط اقلام امروز نمایش داده می‌شوند.
- نتایج هر قلم به‌صورت مستقل نمایش داده می‌شوند؛ فیلتر یک قلم دیگر باعث گروه‌بندی یا پنهان شدن اقلام نامرتبط در همان درخواست نمی‌شود. دسترسی کاربران و گردش پاسخ انباردار حفظ شده است.
- ساختار دیتابیس، ثبت درخواست، خروجی FM040، لیست خریدها و سایر مجوزها تغییر نکردند. رفرش خودکار یا polling اضافه نشده است.
- نسخه به 1.17.69 ارتقا یافت. gofmt، go test، build، CI و تست SQL Server/مرورگر هنوز باید اجرا شوند؛ استقرار production انجام نشده است.

## 1.17.68 — 2026-12-31
- در «درخواست کالا از انبار»، مرحله تصمیم نهایی مدیر حذف شد؛ انباردار فقط پاسخ هر قلم را با تعداد تحویلی یا وضعیت «موجود نیست» ثبت می‌کند.
- دکمه‌ها و مسیر سمت سرور تأیید/رد درخواست از این بخش حذف شدند. وضعیت درخواست از پاسخ اقلام (در انتظار پاسخ، تحویل کامل، تحویل ناقص یا موجود نیست) محاسبه می‌شود؛ وضعیت‌های تأیید/رد قدیمی فقط از روی داده‌های اقلام نمایش داده نمی‌شوند و رکوردهای قبلی دست‌کاری یا حذف نمی‌شوند.
- گردش مستقل «لیست خریدها» تغییر نکرد. ساختار و سوابق دیتابیس حفظ شده و هیچ polling یا refresh خودکار اضافه نشده است.
- نسخه به 1.17.68 ارتقا یافت. تست Go، build، CI، SQL Server و مرورگر/production هنوز باید اجرا شوند.

## 1.17.67 — 2026-12-31
- در بخش «لیست خریدها»، عنوان مسئول مرحله نهایی از «مدیر انبار» به «مدیرعامل» تغییر کرد؛ عنوان توضیح صفحه، ستون جدول، راهنمای مجوز و پیام‌های مرتبط هماهنگ شدند.
- کلید فنی مجوز warehouse.manager_decision، گردش تأیید دو مرحله‌ای، وضعیت‌ها و ساختار/اطلاعات پایگاه داده بدون تغییر باقی ماندند.
- این تغییر فقط مربوط به «لیست خریدها» است و روند مستقل «درخواست کالا از انبار» را تغییر نمی‌دهد.
- نسخه به 1.17.67 ارتقا یافت. تست build، Go، CI و بررسی مرورگر/SQL Server و استقرار production هنوز انجام نشده‌اند.

## 1.17.66 — 2026-12-31
- بازطراحی جستجوی فهرست خرید با فیلترهای مستقل نام کالا، محل مصرف، نام ثبت‌کننده و وضعیت (در انتظار بررسی، تأییدشده و ردشده).
- افزودن بازه تاریخ شمسی «از تاریخ» و «تا تاریخ»؛ فیلترها قابل ترکیب هستند و وضعیت تأییدشده/ردشده هر دو مرحله گردش تأیید را پوشش می‌دهد.
- حذف جستجوی نام انباردار، نام مدیر و توضیحات/علت رد. در نبود هرگونه فیلتر، نمایش پیش‌فرض فقط درخواست‌های امروز حفظ می‌شود.
- اعتبارسنجی قالب تاریخ شمسی و جلوگیری از بازه معکوس اضافه شد.
- نسخه به 1.17.66 ارتقا یافت. اجرای gofmt، go test ./...، CI و بررسی SQL Server/مرورگر هنوز انجام نشده‌اند؛ استقرار production انجام نشده است.

## 1.17.64 — 2026-12-31
- نمایش پیش‌فرض فهرست خرید به درخواست‌های همان روز محدود شد.
- جستجو با عبارت آزاد در تمام تاریخ‌ها انجام می‌شود و نام کالا، محل مصرف، ثبت‌کننده، تاریخ، وضعیت، نام انباردار/مدیر و توضیحات تصمیم را بررسی می‌کند.
- دکمه «نمایش امروز» جستجو را پاک می‌کند و به فهرست روز جاری برمی‌گردد.
- نسخه به 1.17.64 ارتقا یافت. تست‌های Go، CI و بررسی SQL Server/مرورگر هنوز انجام نشده‌اند.

## 1.17.63 — 2026-12-31
- فهرست خرید انبار به گردش تأیید دو مرحله‌ای مجهز شد: ثبت‌کننده کالا و تاریخ ثبت از نشست کاربر گرفته می‌شود؛ انباردار می‌تواند بررسی اولیه را تأیید یا رد کند و مدیر انبار فقط موارد تأییدشده توسط انباردار را تصمیم‌گیری نهایی می‌کند.
- نام و تاریخ بررسی انباردار و تصمیم مدیر همراه یادداشت آن‌ها ذخیره و نمایش داده می‌شود؛ رد در هر مرحله نیازمند درج علت است.
- ویرایش ردیف‌های فهرست خرید فقط برای مدیر اصلی با نقش admin فعال است؛ سایر کاربران امکان ویرایش ندارند.
- ستون‌های جدید به‌صورت idempotent به جدول tenant-scoped اضافه می‌شوند و رکوردهای قبلی حفظ می‌شوند. هیچ تغییری در موجودی انبار یا رفرش خودکار ایجاد نشده است.
- نسخه به 1.17.63 ارتقا یافت. اجرای gofmt، go test ./...، GitHub Actions و تست واقعی SQL Server/مرورگر هنوز باید بررسی شوند؛ استقرار production انجام نشده است.

## 1.17.62 — 2026-12-31
- اعمال دقیق حالت «فقط مشاهده» برای مجوز ثبت درخواست و فهرست خرید: کاربر می‌تواند درخواست‌های خودش را ببیند اما بدون حالت write امکان ثبت درخواست یا افزودن کالا به فهرست خرید ندارد.
- عملیات جستجوی کالا و دستگاه و ثبت پاسخ انباردار و تصمیم مدیر نیز فقط با مجوز write انجام می‌شود؛ مجوز view صرفاً برای مشاهده درخواست‌ها و سوابق است.
- نسخه و Changelog به 1.17.62 ارتقا یافتند. اجرای Go CI برای کد این نسخه در انتظار تکمیل است؛ تست SQL Server واقعی، مرورگر و استقرار production انجام نشده‌اند.

## 1.17.61 — 2026-12-31
- تکمیل کنترل حالت «فقط مشاهده» برای مجوزهای انبار؛ کاربران دارای مجوز مشاهده می‌توانند همه درخواست‌ها را ببینند اما امکان ثبت پاسخ انباردار یا تصمیم نهایی مدیر ندارند.
- حفظ دسترسی کاربران قبلی دارای مجوز قدیمی `warehouse.review` به‌عنوان انباردار و حفظ دسترسی انباردار/مدیر جدید به فهرست خریدها و خروجی FM040.
- جلوگیری از حذف اقلام پس از تصمیم نهایی مدیر و حفظ وضعیت «در حال بررسی» در صورت حذف مجاز یک قلم توسط مدیر اصلی.
- گردش تأیید دو مرحله‌ای در صفحه درخواست‌ها، ثبت نام و تاریخ تصمیم‌گیرندگان و علت رد؛ بدون رفرش خودکار.
- نسخه و Changelog به 1.17.61 ارتقا یافتند. GitHub Actions برای نسخه 1.17.60، اجرای `gofmt` و `go test ./...` را با موفقیت تکمیل کرد؛ پس از commit نهایی نیز کنترل نسخه باید بررسی شود. تست واقعی SQL Server و مرورگر و استقرار production انجام نشده‌اند.

## 1.17.60 — 2026-12-31
- تفکیک دسترسی‌های انبار به ثبت درخواست، بررسی اولیه توسط انباردار و تصمیم نهایی مدیر؛ مدیر اصلی سیستم همچنان همه مجوزها را دارد و می‌تواند هر مجوز را مستقل به کاربران اختصاص دهد.
- درخواست جدید با وضعیت «در انتظار تأیید انباردار» ثبت می‌شود. پس از پاسخ‌گویی انباردار به همه اقلام، وضعیت به «در حال بررسی» تغییر می‌کند و فقط مدیر دارای مجوز تصمیم نهایی می‌تواند آن را تأیید یا رد کند.
- ثبت نام و تاریخ انباردار و مدیر و علت رد درخواست؛ رد درخواست بدون درج علت مجاز نیست. مجوز قدیمی warehouse.review برای حفظ دسترسی کاربران فعلی به‌عنوان مجوز انباردار پذیرفته می‌شود.
- افزودن ستون‌های تصمیم مدیر به‌صورت مهاجرت idempotent در پایگاه داده هر شرکت؛ اطلاعات و درخواست‌های قبلی حذف یا بازنویسی نمی‌شوند. رفرش خودکار اضافه نشده است.
- Build، تست SQL Server و تست مرورگر هنوز باید بررسی شوند؛ استقرار production انجام نشده است.

## 1.17.59 — 2026-12-30
- افزودن صفحه مستقل «لیست خریدها» فقط در بخش انبار با ثبت و نمایش نام کالا، تعداد، محل مصرف، ثبت‌کننده و تاریخ شمسی.
- تاریخ شمسی و نام ثبت‌کننده در سمت سرور تعیین می‌شوند و مقادیر ارسالی کاربر برای این دو فیلد نادیده گرفته می‌شود؛ اطلاعات در جدول مستقل هر شرکت ذخیره می‌شود و به موجودی یا درخواست‌های کالا دست نمی‌زند.
- افزودن مسیرهای GET/POST در `/inventory/purchase-list` و پیوند آن فقط به سربرگ انبار؛ رابط صفحه کاملاً فارسی و راست‌چین است.

## 1.17.58 — 2026-12-24
- در مدیریت دستگاه‌ها، دکمه «تعریف موارد بازدید» فقط برای دستگاه‌هایی که حداقل یک مورد بازدید در `dbo.device_components` دارند با رنگ سبز فسفری مشخص می‌شود؛ سایر دکمه‌ها و دستگاه‌های بدون مورد بازدید ظاهر قبلی را حفظ می‌کنند. در صورت نبود جدول موارد بازدید در پایگاه قدیمی، فهرست بدون خطا و با وضعیت عادی نمایش داده می‌شود.

## 1.17.57 — 2026-12-24
- اصلاح فرم FM111: بازدیدهای دارای کد دستگاه یکسان در یک ردیف نمایش داده می‌شوند؛ شرح بازدیدهای برق/مکانیک در همان ردیف تجمیع می‌شود و تاریخ تمام رکوردهای آن دستگاه هنگام ذخیره برابر قدیمی‌ترین تاریخ بازدید همان دستگاه قرار می‌گیرد. اطلاعات بازدیدها و وضعیت‌ها حفظ می‌شوند.

## 1.17.56 — 2026-12-24
- فعال‌سازی ورود هم‌زمان یک حساب کاربری از چند دستگاه؛ هر مرورگر کوکی مستقل خود را دارد و خروج از یک دستگاه، نشست دستگاه دیگر را خارج نمی‌کند. افزایش نسخه نشست کاربر همچنان برای لغو همه نشست‌ها قابل استفاده است.
- افزودن قابلیت نصب وب‌اپ (PWA)، فایل manifest و service worker محدود به فایل‌های ثابت؛ صفحات ورود و محتوای پویا/API در حافظه آفلاین ذخیره نمی‌شوند.
- افزودن تنظیمات پایه واکنش‌گرا برای نمایش بهتر فرم‌ها، جدول‌ها و محتوای صفحات در نمایشگر موبایل؛ رفرش خودکار یا همگام‌سازی دوره‌ای اضافه نشده است.
- حفظ ارتباط HTTPS و ویژگی‌های امنیتی کوکی و CSRF؛ فعال بودن Secure cookie در سرور باید با مقدار SESSION_COOKIE_SECURE=1 تنظیم شود.

## 1.17.55 — 2026-12-21
- افزودن مشخصه «این مورد دستگاه است» به مدیریت دستگاه‌ها؛ دستگاه‌های موجود با مقدار روشن مهاجرت می‌شوند و موارد جدید نیز به‌صورت پیش‌فرض دستگاه هستند.
- برای مواردی که دستگاه نیستند، فیلدهای هدف/پذیرش و دسترسی شناسنامه و تعریف موارد بازدید غیرفعال می‌شود؛ ثبت بازدید روزانه و پیشگیرانه و تولید پیشنهادهای بازدید نیز فقط برای دستگاه‌های واقعی مجاز است.
- در فهرست مدیریت، مقادیر هدف و پذیرش و پیوندهای شناسنامه/بازدید فقط برای دستگاه‌ها نمایش داده می‌شود.

## 1.17.54 — 2026-12-21
- اصلاح بخش ۱۱ فرم 8D: وضعیت هر اقدام به‌صورت فهرست کشویی مستقل با چهار گزینه «شناسایی شده»، «پیاده‌سازی شده»، «بازخورد گرفته شده» و «بسته شده» انتخاب می‌شود.
- وضعیت‌ها دیگر به‌صورت خودکار و ثابت بین چهار ردیف تقسیم نمی‌شوند؛ هر وضعیت هنگام تعریف/ویرایش همان اقدام انتخاب و در فیلد مستقل همان ردیف ذخیره می‌شود. نام فیلدها حفظ شده تا داده‌های قبلی سازگار بمانند.
- نسخه برنامه به 1.17.54 افزایش یافت؛ آزمون پیش‌فرض‌ها برای خالی‌بودن وضعیت تا زمان انتخاب کاربر به‌روزرسانی شد.

## 1.17.53 — 2026-12-21
- بازطراحی فرم 8D در بخش MTTR/MTBF: انتقال شش گزینه اثرگذاری به کنار شیفت در کادر واکنش‌گرا، مقدار پیش‌فرض قابل ویرایش «نگهداری و تعمیرات» و N/A برای فیلدهای متنی فرم جدید.
- حذف شرح اثر مشکل، سربرگ تکراری صفحه دوم، ارجاع PFMEA و راه‌حل‌های جایگزین؛ تبدیل وضعیت اقدامات به چهار مرحله مشخص.
- جایگزینی متن پیگیری با جدول ۲۰ روزه قابل رنگ‌آمیزی سبز/قرمز و ذخیره رنگ‌ها در داده همان گزارش؛ افزودن وضعیت حل‌وفصل بله/خیر و تاریخ، درس‌آموخته بله/خیر و یک کادر امضا.
- حفظ داده‌های قبلی گزارش‌ها و عدم تغییر ساختار دیتابیس؛ افزودن آزمون پیش‌فرض‌های فرم.

## 1.17.52 — 2026-12-21
- اصلاح نهایی قالب‌بندی فایل خروجی FM107 برای عبور از کنترل gofmt؛ بدون تغییر در منطق خروجی.

## 1.17.51 — 2026-12-20
- اصلاح تراز تب‌ها در فایل key_equipment.go برای عبور از کنترل gofmt؛ بدون تغییر در منطق برنامه.

## 1.17.50 — 2026-12-20
- اصلاح قالب‌بندی فایل مدیریت تجهیزات کلیدی برای عبور از کنترل gofmt؛ بدون تغییر در منطق خروجی FM107.

## 1.17.49 — 2026-12-20
- خروجی شناسنامه دستگاه‌ها فقط شامل شیت FM107-01 است؛ اطلاعات هر دستگاه مستقیماً از جدول دستگاه‌ها و machine_passport در ستون‌های متناظر فرم اصلی قرار می‌گیرد. شیت‌های غیرمرتبط از فایل خروجی حذف می‌شوند و قالب، اندازه‌ها، ادغام‌ها و استایل‌های FM107 حفظ می‌شوند.

## 1.17.48 — 2026-12-19
- اصلاح خروجی مدیریت تجهیزات برای قالب خالی FM107: اطلاعات دستگاه‌ها در ردیف‌های ازپیش‌قالب‌بندی‌شده پر می‌شوند؛ ردیف‌های دارای کد از قبل حفظ می‌شوند و بخش فهرست تجهیزات کلیدی نیز از داده‌های برنامه تکمیل می‌شود، بدون بازسازی چیدمان یا تغییر قالب.

## 1.17.47 — 2026-12-19
- خروجی مدیریت تجهیزات از فایل مرجع FM107-01.xlsx موجود در ریشه برنامه ساخته می‌شود؛ فقط سلول‌های اطلاعاتیِ موجود پر می‌شوند و ردیف‌ها، ادغام سلول‌ها، سبک‌ها و چیدمان قالب بازسازی یا تغییر داده نمی‌شوند.

## 1.17.46 — 2026-12-19
- بازگردانی ثبت و ویرایش کارها به روش قبلی با انتخاب فقط یک مسئول؛ حذف رابط جستجوی چندمسئولی و ثبت زمان مستقل برای هر نفر. سایر بخش‌های برنامه بدون تغییر.

## 1.17.45 — 2026-12-19
- اصلاح مهاجرت جدول مسئولان کار برای پایگاه‌هایی که جدول قبلی را بدون ستون شناسه کاربر ساخته‌اند؛ ثبت خطای دقیق ذخیره‌سازی در گزارش سرور.

## 1.17.44 — 2026-12-19
- تغییر انتخاب مسئولان کار به جستجوی نام؛ کاربران تا زمان جستجو در فرم بارگذاری نمی‌شوند. امکان افزودن و حذف چند مسئول و ثبت زمان مستقل هر نفر حفظ شد.

## 1.17.43 — 2026-12-19
- تنظیم فونت خروجی اکسل انبار: اطلاعات واردشده توسط برنامه با اندازه ۸ و حالت معمولی؛ سرستون‌های «شرح کالا» و «تعداد/مقدار تحویلی» با اندازه ۱۲ و Bold، بدون تغییر سایر اجزای قالب FM040.

## 1.17.42 — 2026-12-19
- امکان انتخاب چند مسئول برای هر کار و ثبت مدت‌زمان مستقل برای هر نفر؛ نمایش زمان هر نفر و مجموع زمان کار، همراه با انتقال خودکار مسئولان کارهای قبلی.

## 1.17.41 — 2026-12-17
- تولید کد خودکار کالا از 1001 به بالا با انتخاب اولین کد عددیِ آزاد؛ وجود کدهای بزرگ‌تر باعث پرش از شماره‌های خالی نمی‌شود.

## 1.17.40 — 2026-12-17
- پیشنهاد خودکار کد کالای بعدی از 1001 در بخش مدیریت کالا و قطعات؛ کد پیشنهادی پیش از ثبت قابل ویرایش است و کدهای عددی موجود تکرار نمی‌شوند.

## 1.17.39 — 2026-12-17
- نمایش تعداد اقلام مصرفی بدون اعشارهای غیرضروری؛ برای نمونه 1.000 به 1 و 1.500 به 1.5 تبدیل می‌شود. این اصلاح هم در فهرست تعمیرات و هم در خروجی Excel اعمال شده و مقادیر صحیح مانند 100 دست‌نخورده می‌مانند.

## 1.17.38 — 2026-12-17
- نمایش خودکار اقلام تحویل‌شده از انبار در سوابق «مواد و قطعات مصرفی» تعمیرات، همراه با مقدار تحویلی، واحد، شماره درخواست، دستگاه و تاریخ.
- عدم نمایش اقلام ناموجود، حذف‌شده یا بدون مقدار تحویلی؛ سوابق قبلی انبار نیز بدون کپی‌سازی و ایجاد رکورد تکراری خوانده می‌شوند.
- هماهنگ‌سازی خروجی Excel مواد مصرفی با فهرست جدید و افزودن آزمون رگرسیون.

## 1.17.37 — 2026-12-17
- در فهرست درخواست‌های انبار به‌صورت پیش‌فرض فقط درخواست‌های روز جاری نمایش داده می‌شوند.
- جستجوی سوابق همه تاریخ‌ها بر اساس شماره، درخواست‌کننده، تاریخ، کد/نام کالا و کد/نام دستگاه اضافه شد؛ محدوده دسترسی کاربران حفظ می‌شود.
- آزمون واحد برای فیلتر روز جاری و جستجوی سوابق اضافه شد.

## 1.17.36 — 2026-12-17
- وسط‌چین کردن همه سلول‌های دارای نوشته در خروجی FM040 با حفظ فونت، کادر، رنگ و قالب اصلی.
- ثبت تاریخ و شماره درخواست با کنترل خطا و بررسی مجدد مقدار ذخیره‌شده؛ در صورت ثبت‌نشدن، تولید اکسل خطای روشن می‌دهد.
- افزودن آزمون رگرسیون برای تراز وسط و نمایش تاریخ و شماره درخواست.

## 1.17.35 — 2026-12-17
- اصلاح متن خروجی اکسل بخش انبار به ظرفیت واقعی قالب FM040: هر برگه شامل حداکثر پنج فرم درخواست است. منطق صفحه‌بندی و قالب اصلی حفظ شد.

# 1.17.34 — 2026-12-17
- Fix daily FM040 Excel export to combine all item rows for each requester/day into the same form. When a requester has more than five items, continue the remaining items on additional FM040 forms using the same request number.

## 1.17.33 — 2026-12-16
- Correct the FM040 exporter to write date and request number into the two separate, unmerged value cells next to their original labels.

## 1.17.32 — 2026-12-16
- Move FM040 date and request-number values into separate, non-merged cells so the date and number no longer overwrite each other.
- Add a regression test that checks both values and confirms the original labels remain visible.

## 1.17.31 — 2026-12-16
- Write FM040 date and request-number values into separate adjacent cells, avoiding the vertically merged cell that caused one value to overwrite the other.
- Preserve the original “تاریخ درخواست:” and “شماره درخواست:” labels.

## 1.17.30 — 2026-12-16
- Correct the FM040 value-cell positions: keep “تاریخ درخواست:” and “شماره درخواست:” intact and write their values in the adjacent dedicated cells.
- Verify the original labels and the date/number values with an Excel regression test.

## 1.17.29 — 2026-12-16
- Preserve the FM040 date and request-number labels by writing their values into adjacent cells instead of overwriting the labels.
- Fit up to five complete FM040 request forms on each worksheet.
- Group requests from the same requester and date together so a group of up to five requests stays on one worksheet, even when records are interleaved.
- Add regression tests for label preservation, five-form pagination, and requester/day grouping.

## 1.17.28 — 2026-12-16
- Correct the warehouse pagination regression test to expect five pages for thirteen requests at three requests per page.
- Increment the application version for the test correction.

## 1.17.27 — 2026-12-16
- Include the requester's full name on each FM040 form in the daily Excel export, alongside the fixed requesting-unit label.
- Add a regression test verifying the requester name is written into the form.

## 1.17.26 — 2026-12-16
- Display one shared request number in the application list for all requests made by the same user on the same day, matching the FM040 export.
- Limit each FM040 worksheet to three complete template forms; additional daily requests continue on duplicated template sheets so title, table headings, and signature areas remain intact.
- Add regression coverage for shared numbering across worksheet boundaries and the three-form sheet capacity.

## 1.17.25 — 2026-12-16
- Show the fixed requesting unit label “تعمیرات” on FM040 exports instead of the individual submitter's name.
- Give requests from the same user on the same day one shared visible FM040 request number (the lowest existing request ID in that group), while preserving each request's original database ID and item rows.
- Add regression coverage for shared numbering and separation between different requesters.

## 1.17.24 — 2026-12-16
- Fix FM040 template discovery when the application or Go tests run outside the repository root by searching parent directories from the working directory, executable, and source location.
- Keep the original FM040 workbook unchanged; no request data, database schema, permissions, or review workflow changed.

## 1.17.23 — 2026-12-16
- Fix Warehouse FM040 Excel export to use the fixed cell layout of the original template instead of the obsolete nine-header row scanner, which incorrectly rejected the real workbook (5 of 9 matches).
- Remove the duplicate/obsolete exporter and repair the malformed Content-Disposition header so the Go package formats and compiles.
- Add a regression test that generates and reopens an FM040 workbook from the reference template.
- No request data, database schema, permissions, or review workflow changed.

## 1.17.22 — 2026-12-16
- Generate Warehouse daily Excel exports by opening and filling the untouched repository-root FM040 workbook. Preserve the source workbook's existing images, fonts, borders, merged cells, dimensions, sheet structure, and print settings; duplicate the original worksheet for additional pages and fill at most six requests per sheet.
- Fail clearly if the original template or expected column headers cannot be found; never recreate or overwrite the reference workbook.

## 1.17.21 — 2026-12-16
- Match the Warehouse daily Excel export to the FM040 layout: retain all six request rows on every sheet and keep signature fields fixed in rows 13-14 even when fewer than six requests exist. Preserve the nine columns, compact quantities, daily grouping, logo, and A5 portrait layout.
- No request data, database schema, permissions, or review workflow changed.

## 1.17.20 — 2026-12-16
- Keep the daily Excel export in the dedicated Warehouse requests page and remove the browser-print action/route/template from this workflow. The Excel export remains date-grouped and keeps the existing FM040 columns and six-requests-per-worksheet layout.

## 1.17.19 — 2026-12-16
- Add an Excel download beside the existing daily Warehouse FM040 print link. Export the same date-filtered requests, at most six requests per worksheet, with the same nine columns, request/item details, statuses, deleted markings, notes, signature areas, A5 portrait print setup, and the authenticated company logo when it is PNG/JPG.
- Keep the existing browser print template, request data, database schema, permissions, and review workflow unchanged.
