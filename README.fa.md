<div align="center">

**[English](README.md) · [Русский](README.ru.md) · فارسی · [中文](README.zh.md)**

# regionhop

</div>

<div dir="rtl">

<div align="center">

**مدیر تونل چندمنطقه‌ای برای یک سرور لینوکس یا کامپیوتر ویندوزی: خروجی‌های Psiphon، WARP، Opera و Hola.**
پنل وب، ربات تلگرام و SSH CLI. هر خروجی یک پروکسی SOCKS5 است که همیشه فقط روی همان سرور در دسترس می‌ماند.

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/panel-Go-00ADD8)](panel)
[![Platform](https://img.shields.io/badge/platform-Debian%2FUbuntu%2FFedora%2FArch%20%7C%20Windows-informational)](install.sh)
[![Release](https://img.shields.io/github/v/release/freeb5d/regionhop)](https://github.com/freeb5d/regionhop/releases/latest)

<p align="center">
  <a href="docs/screenshots/dashboard.png"><img src="docs/screenshots/dashboard.png" width="340" alt="Dashboard, night"></a>
  <a href="docs/screenshots/dashboard-light.png"><img src="docs/screenshots/dashboard-light.png" width="340" alt="Dashboard, day"></a>
  <a href="docs/screenshots/dashboard-mobile.png"><img src="docs/screenshots/dashboard-mobile.png" width="133" alt="Dashboard on a phone"></a>
</p>

</div>

---

## فهرست

- [کاری که regionhop انجام می‌دهد](#کاری-که-regionhop-انجام-می‌دهد)
- [پیش‌نیازها](#پیش‌نیازها)
- [نصب](#نصب)
- [ویندوز](#ویندوز)
- [پیش از افزودن یک لوکیشن](#پیش-از-افزودن-یک-لوکیشن)
- [نحوهٔ استفاده](#نحوهٔ-استفاده)
- [مناطق موجود](#مناطق-موجود)
- [منطقهٔ خروجی](#منطقهٔ-خروجی)
- [موتورهای خروجی: Psiphon، WARP، Opera، Hola](#موتورهای-خروجی-psiphon-warp-opera-hola)
- [Upstream](#upstream)
- [ربات تلگرام](#ربات-تلگرام)
- [مدیریت از طریق SSH](#مدیریت-از-طریق-ssh)
- [به‌روزرسانی](#به‌روزرسانی)
- [ساختار ریپازیتوری](#ساختار-ریپازیتوری)
- [مدل امنیتی](#مدل-امنیتی)
- [حذف کامل](#حذف-کامل)
- [مجوز](#مجوز)

## کاری که regionhop انجام می‌دهد

regionhop چند نمونه از
[`psiphon-tunnel-core`](https://github.com/psiphon-labs/psiphon-tunnel-core)
را روی یک سرور اجرا می‌کند؛ هرکدام برای خروج از یک منطقهٔ متفاوت Psiphon
تنظیم شده‌اند. هر نمونه پراکسی SOCKS5 مخصوص به خودش را روی `127.0.0.1`
باز می‌کند — یعنی **هرگز از بیرون سرور در دسترس نیست**. یک پنل وب کوچک به
زبان Go امکان افزودن، حذف، روشن/خاموش‌کردن و مشاهدهٔ لاگ هر منطقه، و همچنین
دیدن این‌که واقعاً کدام‌یک متصل است را فراهم می‌کند؛ همین کارها از طریق SSH و
با دستور `psictl` هم در دسترس‌اند.

- 🌍 **چند منطقه روی یک سرور** — هر تعداد تونل که بخواهید، هرکدام در یک سرویس مجزای systemd
- 🔒 **از پایه فقط لوکال** — پورت‌های SOCKS در تنظیمات Psiphon روی loopback بسته شده‌اند و علاوه‌بر آن با فایروال هم مسدود می‌شوند؛ هیچ‌چیز در پنل نمی‌تواند آن‌ها را به بیرون باز کند
- 🖥 **پنل وب** — رمز عبور به‌صورت هش bcrypt، کوکی‌های نشست امضاشده، قفل‌شدن پس از تلاش‌های ناموفق ورود، پورت تصادفی هنگام نصب
- 📡 **وضعیت واقعی اتصال** — داشبورد بر اساس اعلان‌های خود تونل وضعیت *connecting* یا *active* را نشان می‌دهد، به‌همراه منطقهٔ خروجی و پرچم آن پس از اتصال
- 🔀 **آپ‌استریم** — روی سرورهایی که شبکه‌شان Psiphon را مسدود می‌کند، همهٔ تونل‌ها ابتدا از یک پراکسی SOCKS/HTTP یا یک لینک V2Ray (‏VLESS/VMess/Trojan/Shadowsocks؛ با Xray داخلی اجرا می‌شود) عبور می‌کنند — بخش [Upstream](#upstream) را ببینید
- 🤖 **ربات تلگرام** — مدیریت پنل با دکمه‌های شیشه‌ای از تلگرام: افزودن لوکیشن، ری‌استارت، تست، حذف و دریافت بکاپ
- 🧩 **خروجی بیش از Psiphon** — WARP، Opera و Hola به‌عنوان «موتور» اضافه می‌شوند و برای هر لوکیشن جدا انتخاب می‌شوند؛ همه به‌شکل همان پروکسی SOCKS5 محلی
- ⌨️ **کنترل از طریق SSH** — دستور `psictl list|start|stop|restart|logs` برای کسانی که ترمینال را ترجیح می‌دهند
- ⚙️ **کاملاً مبتنی بر systemd** — هر تونل و خودِ پنل یک سرویس معمولی systemd هستند: `systemctl status`، `journalctl`، راه‌اندازی مجدد خودکار هنگام خطا
- 🔄 **به‌روزرسانی خودکار** — با یک دستور آخرین نسخه دریافت و پنل ری‌استارت می‌شود؛ داشبورد خودش اعلام می‌کند که نسخهٔ جدیدی موجود است

## پیش‌نیازها

- یک سرور با systemd و یکی از مدیرهای بسته `apt-get`، `dnf` یا `pacman`، قابل دسترسی از طریق SSH به‌عنوان root (یا کاربری که به `sudo` دسترسی دارد). انتظار می‌رود روی این‌ها کار کند: Debian 11/12 و جدیدتر، Ubuntu 20.04/22.04/24.04 و جدیدتر، Fedora، Arch Linux (و مشتقاتی مثل Manjaro). توزیع‌های **بدون systemd** (مثل Alpine) پشتیبانی **نمی‌شوند**
- معماری `amd64`، `arm64` یا `armv7` برای مسیر سریع (یک بستهٔ آماده، بدون نیاز به Go)؛ در معماری‌های دیگر Go نصب می‌شود و همه‌چیز به‌صورت خودکار از سورس ساخته می‌شود — بقیهٔ مراحل نصب یکسان است
- تنظیمات (config) دیپلوی Psiphon مخصوص خودتان (به بخش [پیش از افزودن یک لوکیشن](#پیش-از-افزودن-یک-لوکیشن) مراجعه کنید)

## نصب

```bash
bash <(curl -Ls https://raw.githubusercontent.com/freeb5d/regionhop/master/install.sh)
```

این دستور یک منوی تعاملی باز می‌کند. برای اولین اجرا گزینهٔ **۱) Full setup**
را انتخاب کنید — معماری سرور شما را تشخیص می‌دهد و یک بستهٔ واحد را از
[آخرین انتشار](https://github.com/freeb5d/regionhop/releases/latest) دانلود
می‌کند که هم پنل و هم `ConsoleClient` مربوط به `psiphon-tunnel-core` در آن
آماده است (روی `amd64`/`arm64`/`armv7` نیازی به Go نیست؛ در معماری‌های دیگر Go
نصب می‌شود و همه‌چیز از سورس ساخته می‌شود)، سرویس‌های systemd را نصب می‌کند،
قوانین فایروال را برای مسدودکردن دسترسی بیرونی به پورت SOCKS هر لوکیشن اضافه
می‌کند، و از شما می‌خواهد رمز عبور مدیریتی پنل را تنظیم کنید. در انتها آدرس
پنل چاپ می‌شود — شامل یک پیشوند مسیر تصادفی (مثلاً
`http://1.2.3.4:34521/a1b2c3d4e5f6/`)، نه فقط یک پورت تصادفی. کل آدرس را
نگه دارید؛ بدون مسیر پنل باز نمی‌شود.

**آدرس را گم کرده‌اید؟** روی سرور دستور `sudo psictl panel-url` را اجرا کنید،
یا منوی نصب‌کننده را باز کنید و **Show panel address** (گزینهٔ ۱۱) را
انتخاب کنید. آدرس از `PANEL_LISTEN` و `PANEL_PATH_PREFIX` در
`/opt/psi-panel/panel/panel.env` ساخته می‌شود. (`psictl panel-url` یک دستور
شل است، نه چیزی برای تایپ در منو — منو فقط عدد می‌پذیرد.)

می‌توانید همین دستور را هر زمان دوباره اجرا کنید تا منو دوباره باز شود (بازساخت
هستهٔ تونل، تغییر رمز عبور، بررسی وضعیت، حذف کامل و غیره) — این اسکریپت
ایدمپوتنت (بی‌اثر در اجرای تکراری) است.

> هم پنل و هم `ConsoleClient` (هستهٔ تونل Psiphon) در هر انتشار با هم در یک
> بستهٔ `regionhop-linux-<arch>.tar.gz` عرضه می‌شوند — برای `amd64`،
> `arm64` و `armv7`. هر انتشار regionhop نسخهٔ `ConsoleClient` را ثابت
> می‌کند و `psictl update` همان بستهٔ ثابت را نصب می‌کند، نه آخرین سورس
> Psiphon را.

## ویندوز

فایل `regionhop-windows-amd64.zip` را از
[آخرین انتشار](https://github.com/freeb5d/regionhop/releases/latest) دانلود کنید
(ویندوز ۱۰ یا ۱۱، نسخهٔ ۶۴ بیتی)، آن را در یک پوشهٔ معمولی (نه *Program Files*)
باز کنید و `psi-panel.exe` را اجرا کنید. در پنجرهٔ آن آدرس پنل
(`http://127.0.0.1:8443`) و فقط بار اول یک رمز تصادفی نمایش داده می‌شود.

- لوکیشن‌ها تا وقتی این پنجره باز است کار می‌کنند و با بستن آن همه متوقف می‌شوند.
  در اجرای بعدی، هر لوکیشنی که خودتان متوقف نکرده باشید دوباره بالا می‌آید.
- پنل و پروکسی‌ها فقط از همین کامپیوتر در دسترس‌اند. در مرورگر یا v2rayN آدرس
  `127.0.0.1` و پورت لوکیشن را وارد کنید (SOCKS5).
- فایل‌ها امضای دیجیتال ندارند و ممکن است SmartScreen هشدار بدهد: *More info → Run anyway*.
- **رمز را فراموش کردید؟** برنامه را ببندید، `panel.env` را پاک کنید و دوباره اجرا
  کنید؛ لوکیشن‌ها باقی می‌مانند.
- **به‌روزرسانی:** برنامه را ببندید و zip جدید را روی همان پوشه باز کنید. `data`،
  `configs` و `panel.env` حفظ می‌شوند. دستور `psictl` در ویندوز وجود ندارد.

## پیش از افزودن یک لوکیشن

**لوکیشن‌های WARP، Opera و Hola به هیچ چیزی از شما نیاز ندارند** و همان‌جا اضافه می‌شوند (بخش [موتورهای خروجی](#موتورهای-خروجی-psiphon-warp-opera-hola)). برای لوکیشن‌های **Psiphon** ادامهٔ این بخش لازم است:

Psiphon به یک تنظیمات (`PropagationChannelId`، `SponsorId` و معمولاً
`RemoteServerListUrl`/کلیدهای عمومی امضا) نیاز دارد که باید توسط
[Psiphon Inc.](https://psiphon.ca) به شما به‌عنوان یک شریک ثبت‌شده اعطا شده
باشد — regionhop هیچ راهی برای تولید یا دریافت این‌ها ندارد و هیچ‌کدام را
همراه خودش عرضه نمی‌کند. تنظیمات خودتان را به‌صورت یک شیء JSON در صفحهٔ
**Psiphon config** پنل (یا از طریق گزینهٔ منوی نصب‌کننده با عنوان
**Set Psiphon PropagationChannelId/SponsorId**) وارد کنید، پیش از افزودن
اولین لوکیشن؛ هر لوکیشنی که پس از آن اضافه شود، این تنظیمات را به‌طور خودکار
دریافت می‌کند.

مقادیر `EgressRegion`، `LocalSocksProxyPort`، `ListenInterface` و
`DataRootDirectory` همیشه توسط خود regionhop تعیین می‌شوند و با هیچ‌چیزی که
شما وارد کنید قابل بازنویسی نیستند — همین موضوع تضمین می‌کند که هر پراکسی
SOCKS، بدون توجه به محتوای تنظیماتی که وارد کرده‌اید، روی `127.0.0.1` باقی
بماند.

## نحوهٔ استفاده

آدرس پنل که در پایان نصب چاپ شده را باز کنید، وارد شوید، و سپس:

۱. **Psiphon config** (بالا-راست) — تنظیمات دیپلوی خودتان را یک‌بار وارد کنید
۲. **Add location** — یک نام و یک منطقه؛ یک پورت SOCKS به‌طور خودکار اختصاص می‌یابد
۳. تغییر وضعیت از **connecting** به **active** را ببینید و ستون پرچم را که با منطقه‌ای که Psiphon واقعاً به آن متصل شده پر می‌شود مشاهده کنید
۴. در صورت نیاز روی هر لوکیشن **Restart** / **Stop** / **Remove** / **Logs** بزنید

## مناطق موجود

این‌ها مناطقی هستند که هنگام افزودن لوکیشن می‌توانید انتخاب کنید. ستون آخر می‌گوید هر کشور را کدام موتورها دارند (**Psiphon**، **Hola**)؛ فهرست **Type** در فرم افزودن فقط منطقه‌های موتوری را نشان می‌دهد که انتخاب کرده‌اید. موتورهای دیگر: **Opera** سه منطقه دارد: `EU` (اروپا)، `AS` (آسیا) و `AM` (قاره‌های آمریکا)؛ **WARP** انتخابی ندارد (Cloudflare خروجی نزدیک سرور شما را می‌دهد). Psiphon گزینهٔ **Any (no preference)** را هم دارد که انتخاب را به خود Psiphon می‌سپارد.

Psiphon: 29 کشور · Hola: 49 کشور · هر دو: 26.

**اروپا 🌍**

| | منطقه | کد | موتورها |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1f9.svg" width="20" alt="AT"> | Austria | `AT` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1ea.svg" width="20" alt="BE"> | Belgium | `BE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1ec.svg" width="20" alt="BG"> | Bulgaria | `BG` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1ed.svg" width="20" alt="CH"> | Switzerland | `CH` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1ff.svg" width="20" alt="CZ"> | Czechia | `CZ` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e9-1f1ea.svg" width="20" alt="DE"> | Germany | `DE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e9-1f1f0.svg" width="20" alt="DK"> | Denmark | `DK` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1ea.svg" width="20" alt="EE"> | Estonia | `EE` | Psiphon |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1f8.svg" width="20" alt="ES"> | Spain | `ES` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1eb-1f1ee.svg" width="20" alt="FI"> | Finland | `FI` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1eb-1f1f7.svg" width="20" alt="FR"> | France | `FR` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ec-1f1e7.svg" width="20" alt="GB"> | United Kingdom | `GB` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ec-1f1f7.svg" width="20" alt="GR"> | Greece | `GR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ed-1f1f7.svg" width="20" alt="HR"> | Croatia | `HR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ed-1f1fa.svg" width="20" alt="HU"> | Hungary | `HU` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1ea.svg" width="20" alt="IE"> | Ireland | `IE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f8.svg" width="20" alt="IS"> | Iceland | `IS` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f9.svg" width="20" alt="IT"> | Italy | `IT` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f1-1f1f9.svg" width="20" alt="LT"> | Lithuania | `LT` | Psiphon |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1f1.svg" width="20" alt="NL"> | Netherlands | `NL` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1f4.svg" width="20" alt="NO"> | Norway | `NO` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1f1.svg" width="20" alt="PL"> | Poland | `PL` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1f9.svg" width="20" alt="PT"> | Portugal | `PT` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f7-1f1f4.svg" width="20" alt="RO"> | Romania | `RO` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f7-1f1f8.svg" width="20" alt="RS"> | Serbia | `RS` | Psiphon |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f7-1f1fa.svg" width="20" alt="RU"> | Russia | `RU` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1ea.svg" width="20" alt="SE"> | Sweden | `SE` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1f0.svg" width="20" alt="SK"> | Slovakia | `SK` | Hola |

**آسیا 🌏**

| | منطقه | کد | موتورها |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1ea.svg" width="20" alt="AE"> | United Arab Emirates | `AE` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1e9.svg" width="20" alt="BD"> | Bangladesh | `BD` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ed-1f1f0.svg" width="20" alt="HK"> | Hong Kong | `HK` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1e9.svg" width="20" alt="ID"> | Indonesia | `ID` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f1.svg" width="20" alt="IL"> | Israel | `IL` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ee-1f1f3.svg" width="20" alt="IN"> | India | `IN` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ef-1f1f5.svg" width="20" alt="JP"> | Japan | `JP` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f0-1f1f7.svg" width="20" alt="KR"> | South Korea | `KR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1ed.svg" width="20" alt="PH"> | Philippines | `PH` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1e6.svg" width="20" alt="SA"> | Saudi Arabia | `SA` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f8-1f1ec.svg" width="20" alt="SG"> | Singapore | `SG` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f9-1f1f7.svg" width="20" alt="TR"> | Turkey | `TR` | Hola |

**آمریکای شمالی 🌎**

| | منطقه | کد | موتورها |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1e6.svg" width="20" alt="CA"> | Canada | `CA` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f2-1f1fd.svg" width="20" alt="MX"> | Mexico | `MX` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1fa-1f1f8.svg" width="20" alt="US"> | United States | `US` | Psiphon, Hola |

**آمریکای جنوبی 🌎**

| | منطقه | کد | موتورها |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1f7.svg" width="20" alt="AR"> | Argentina | `AR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1f7.svg" width="20" alt="BR"> | Brazil | `BR` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1f1.svg" width="20" alt="CL"> | Chile | `CL` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1f4.svg" width="20" alt="CO"> | Colombia | `CO` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1ea.svg" width="20" alt="PE"> | Peru | `PE` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1fb-1f1ea.svg" width="20" alt="VE"> | Venezuela | `VE` | Hola |

**اقیانوسیه 🌏**

| | منطقه | کد | موتورها |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1fa.svg" width="20" alt="AU"> | Australia | `AU` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1ff.svg" width="20" alt="NZ"> | New Zealand | `NZ` | Hola |

**آفریقا 🌍**

| | منطقه | کد | موتورها |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1ec.svg" width="20" alt="EG"> | Egypt | `EG` | Hola |

Psiphon و Hola فقط کشور خروجی را انتخاب می‌کنند، نه یک شهر مشخص.

## منطقهٔ خروجی

به‌محض این‌که یک لوکیشن وضعیت **active** را نشان دهد، ستون پرچم در داشبورد،
منطقهٔ سروری از Psiphon که تونل واقعاً به آن متصل شده را همراه با پرچمش نشان
می‌دهد. این اطلاعات از اعلان اختصاصی `ConnectedServerRegion` خودِ
`psiphon-tunnel-core` در لاگ سیستم خوانده می‌شود — بدون هیچ درخواست خروجی و
بدون هیچ سرویس شخص‌ثالثی.

## موتورهای خروجی: Psiphon، WARP، Opera، Hola

هر لوکیشن را یک **موتور** اجرا می‌کند که هنگام افزودن انتخاب می‌شود (در پنل از فهرست *Type*، یا در ربات تلگرام). همهٔ موتورها در نهایت یک پروکسی SOCKS5 روی `127.0.0.1:<port>` می‌شوند؛ پس تست، فایروال، ری‌استارت خودکار، outboundهای 3x-ui، بکاپ و ربات برای همه یکسان کار می‌کند.

| موتور | رایگان و بدون ثبت‌نام | انتخاب خروجی | نکته‌ها |
|---|---|---|---|
| **Psiphon** (پیش‌فرض) | به کانفیگ Psiphon خودتان نیاز دارد | هر کشور از فهرست یا *Any* | موتور اصلی |
| **WARP** | بله: یک حساب ناشناس رایگان Cloudflare برایتان ساخته می‌شود | **خیر**: Cloudflare خروجی نزدیک سرور شما را می‌دهد | ری‌استارت یک حساب جدید می‌سازد، یعنی معمولاً آی‌پی جدید |
| **Opera** | بله: VPN رایگان مرورگر Opera | فقط **اروپا، آسیا یا آمریکا** (نه کشور) | پروکسی HTTPS با آی‌پی دیتاسنتر، فقط TCP |
| **Hola** | بله: پروکسی‌های رایگان افزونهٔ Hola | بیش از ۴۰ کشور | آی‌پی دیتاسنتر، غیررسمی |
| **Hola + WARP** | بله | بیش از ۴۰ کشور | Hola از پشت یک حساب WARP مخصوص خودش؛ هر تعداد می‌شود داشت و یک پرش اضافه دارد |

**Hola مستقیم فقط یکی برای هر سرور مجاز است**؛ Hola لوکیشن دوم را از همان IP رد می‌کند (`407 Auth Failed suspicious`). برای بیشتر از «Hola + WARP» استفاده کنید: هر کدام یک حساب WARP مخصوص خودش می‌سازد و Hola از پشت آن وصل می‌شود؛ پس Hola آدرس Cloudflare را می‌بیند نه آدرس سرور. کشور را مثل Hola خودتان انتخاب می‌کنید.

پیش از تکیه بر سه موتور آخر این‌ها را بدانید:

- **غیررسمی هستند.** WARP، Opera و Hola برای این کار API عمومی ندارند و موتورها همان فراخوانی‌هایی را می‌زنند که برنامه‌های خودشان می‌زنند. ممکن است بدون اطلاع از کار بیفتند یا عوض شوند. آن‌وقت لوکیشن *connecting* می‌ماند و `psictl logs <name>` دلیلش را نشان می‌دهد. Psiphon قابل‌اتکاترین است.
- **خروجی‌های دیتاسنتر** را سایت‌هایی مثل گوگل بیشتر بلاک می‌کنند. با تب **Google** روی لوکیشن ببینید.
- **آی‌پی جدید:** *Restart*، دکمهٔ *New IP* در ربات و ری‌استارت خودکار برای WARP با ثبت یک حساب تازه آی‌پی جدید می‌دهند؛ برای Opera و Hola کلاینت دوباره پروکسی انتخاب می‌کند. تنظیم Upstream روی Psiphon، Opera و Hola اعمال می‌شود، نه WARP.
- برنامه‌های Opera و Hola ([opera-proxy](https://github.com/Alexey71/opera-proxy) و [hola-proxy](https://github.com/snawoot-proxies-forks/hola-proxy)، هر دو MIT) در workflow ریلیز از یک کامیت **ثابت‌شده** ساخته می‌شوند، نه آخرین نسخه، و با `psictl update` نصب می‌شوند. لوکیشن‌های این نوع‌ها به سروری نیاز دارند که به این نسخه به‌روز شده باشد.

## Upstream

اگر شبکهٔ سرور Psiphon را مسدود یا کند می‌کند، در صفحهٔ **Psiphon config** پنل یک upstream تنظیم کنید. از آن به بعد لوکیشن‌های Psiphon، Opera و Hola از طریق آن وصل می‌شوند (WARP همیشه مستقیم وصل می‌شود) و لوکیشن‌های در حال اجرا برای اعمال تغییر ری‌استارت می‌شوند:

- **پراکسی SOCKS / HTTP** — آدرسی مانند `socks5://127.0.0.1:1080` یا `http://user:pass@host:3128` (به پارامتر `UpstreamProxyUrl` خودِ Psiphon داده می‌شود).
- **V2Ray** — یک لینک `vless://`، `vmess://`، `trojan://` یا `ss://`، یا JSON خروجی Xray را وارد کنید. regionhop آن را با Xray داخلی (`regionhop-upstream.service`) پشت یک ورودی SOCKS فقط روی `127.0.0.1:18999` اجرا می‌کند و پیش از اعمال، کانفیگ را با `xray run -test` بررسی می‌کند.

## ربات تلگرام

پنل را با دکمه‌های شیشه‌ای از تلگرام مدیریت کنید.

1. در تلگرام با **@BotFather** یک ربات بسازید و **توکن** آن را بردارید.
2. **آیدی عددی** خودتان را پیدا کنید: ربات تازه را باز کنید و `/start` بفرستید تا عددتان را بگوید (نام کاربری مثل `@name` کار نمی‌کند).
3. در پنل **Settings ← Telegram bot** را باز کنید، تیک روشن‌کردن ربات را بزنید، توکن و آیدی عددی را وارد کنید (برای چند ادمین با کاما جدا کنید) و ذخیره کنید. پنل نام ربات را از تلگرام می‌خواند و نشان می‌دهد و به هر ادمین یک پیام سلام می‌فرستد. اگر ادمینی هنوز ربات را باز نکرده، اول در آن **Start** را بزند.

کارهایی که در ربات می‌شود:

- **منو** (`/menu`): 📋 لوکیشن‌ها، ➕ افزودن لوکیشن، 🔄 ری‌استارت همه، 💾 بکاپ و راهنما.
- **لوکیشن‌ها**: هر لوکیشن با وضعیت و کشور خروجی. روی هر کدام بزنید تا کارتش باز شود: 🔄 *آی‌پی جدید*، 🧪 *تست* (پینگ و آی‌پی خروجی)، 🔎 *Google* (باز بودن Google/Gemini از آن آی‌پی)، ⏹ *توقف* / ▶ *شروع*، 🗑 *حذف*. کارت همان‌جا به‌روز می‌شود.
- **افزودن لوکیشن**: کشور را از دکمه‌ها انتخاب کنید و تأیید کنید. اسم لوکیشن از کد کشور ساخته می‌شود (`gb`، `gb-2`، …).
- **بکاپ**: `/backup` همان فایل JSON بخش *Settings ← Backup* را می‌فرستد.
### دستورها

| دستور | کاربرد |
|---|---|
| `/menu` | منوی اصلی |
| `/list` | لوکیشن‌ها و وضعیتشان |
| `/add` | انتخاب کشور با دکمه و افزودن لوکیشن |
| `/add <name> <REGION>` | افزودن با اسم دلخواه، مثلاً `/add uk GB` |
| `/restart <name>` | ری‌استارت یک لوکیشن (آی‌پی جدید) |
| `/on <name>  ·  /stop <name>` | روشن یا خاموش کردن یک لوکیشن |
| `/test <name>` | پینگ و آی‌پی خروجی |
| `/google <name>` | باز بودن Google/Gemini از آی‌پی آن |
| `/remove <name>` | حذف لوکیشن (تأیید می‌خواهد) |
| `/regions` | فهرست کد کشورها |
| `/backup` | ارسال فایل بکاپ |
| `/help` | راهنما |

فقط آیدی‌هایی که در پنل وارد کرده‌اید، و فقط در چت خصوصی با ربات، دستور می‌دهند؛ به بقیه فقط آیدی خودشان نشان داده می‌شود. پیام‌های قدیمی بعد از ری‌استارت نادیده گرفته می‌شوند و حذف لوکیشن و ری‌استارت همه تأیید می‌خواهند. پنل فقط باید به `api.telegram.org` دسترسی داشته باشد (polling است؛ وب‌هوک و پورت باز لازم نیست). توکن در `/opt/psi-panel/data/telegram.json` (دسترسی 0600) ذخیره می‌شود و دوباره نمایش داده نمی‌شود. توجه: بکاپی که از تلگرام می‌گذرد شامل کانفیگ Psiphon شماست؛ فقط به کسانی ادمین بدهید که به آن‌ها اعتماد دارید.

## مدیریت از طریق SSH

```bash
psictl list                 # نمایش همهٔ سرویس‌های لوکیشن‌ها
psictl start de-1           # فعال و روشن‌کردن یک لوکیشن
psictl stop de-1
psictl restart de-1
psictl logs de-1            # ۲۰۰ خط آخر لاگ
psictl panel-url             # نمایش دوبارهٔ آدرس پنل (با root اجرا کنید)
psictl panel-restart
psictl panel-logs
psictl check-update          # مقایسهٔ نسخهٔ نصب‌شده با آخرین انتشار در GitHub
psictl update                # به‌روزرسانی پنل به آخرین انتشار و ری‌استارت آن
```

## به‌روزرسانی

داشبورد وقتی انتشار جدیدی منتشر شود یک بنر نشان می‌دهد (بررسی به‌صورت
ساعتی، یا به‌صورت دستی با دکمهٔ **Check for updates** پایین صفحه)، و همان‌جا
دکمهٔ **Update now** هم قرار دارد — با کلیک روی آن، به‌روزرسانی در پس‌زمینه
اجرا و پنل به‌طور خودکار ری‌استارت می‌شود.

این دکمه عمداً **تنها** کاری است که پنل می‌تواند به‌عنوان root اجرا کند: فقط
یک اسکریپت ثابت که مالکیتش با root است را از طریق یک قانون `sudoers` با
NOPASSWD اجرا می‌کند که دقیقاً به همان مسیر محدود شده است (به بخش
[مدل امنیتی](#مدل-امنیتی) مراجعه کنید) — این یعنی دسترسی باز به شل نیست.
همان روندی را طی می‌کند که این دستور طی می‌کند:

```bash
psictl update
```

یا بدون نصب `psictl`:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/freeb5d/regionhop/master/install.sh) update
```

هرکدام از این سه روش، آخرین انتشار را دریافت می‌کند، پنل را (در صورت امکان
از باینری آماده) به‌روزرسانی می‌کند، سرویس‌های systemd را دوباره نصب می‌کند
و پنل را ری‌استارت می‌کند. هیچ‌کدام از این‌ها به `ConsoleClient`ی که قبلاً
ساخته شده دست نمی‌زند — اگر می‌خواهید هستهٔ Psiphon را هم بر اساس آخرین
سورس بازسازی کنید، از گزینهٔ منوی نصب‌کننده با عنوان **Rebuild core only**
استفاده کنید.

## ساختار ریپازیتوری

| مسیر | کاربرد |
|---|---|
| `install.sh` | نصب‌کنندهٔ تعاملی/منو، اجرای دوباره‌اش بی‌خطر است |
| `panel/` | پنل وب به زبان Go (احراز هویت، داشبورد، تنظیمات) |
| `systemd/psi-tunnel@.service` | یک قالب سرویس systemd که برای هر منطقه به‌صورت `psi-tunnel@<name>` نمونه‌سازی می‌شود |
| `systemd/psi-panel.service` | سرویس systemd مخصوص خودِ پنل |

روی سرور، همه‌چیز در `/opt/psi-panel/` قرار دارد:

```
/opt/psi-panel/
├── core/ConsoleClient       # باینری ساخته‌شدهٔ Psiphon tunnel-core
├── configs/<name>.json      # تنظیمات تولیدشدهٔ Psiphon برای هر لوکیشن
├── data/<name>/             # پوشهٔ دادهٔ Psiphon مخصوص هر لوکیشن
├── data/tunnels.json        # فهرست لوکیشن‌های پنل
├── panel/psi-panel          # باینری پنل (دانلودشده یا ساخته‌شده)
├── panel/extra-config.json  # تنظیمات دیپلوی Psiphon که شما وارد کرده‌اید
└── VERSION                  # نسخهٔ نصب‌شدهٔ فعلی regionhop
```

## مدل امنیتی

- مقادیر `LocalSocksProxyPort` و `ListenInterface: "lo"` هر لوکیشن *پس از*
  ترکیب‌شدن با تنظیمات Psiphon شمایی که وارد کرده‌اید اعمال می‌شوند، بنابراین
  هیچ‌چیزی که وارد کنید نمی‌تواند پورت SOCKS را از loopback خارج کند — این
  تضمین اصلاً به محتوای تنظیمات شما وابسته نیست.
- قوانین فایروال هم به‌صورت مستقل از تنظیمات، ترافیک بیرونی به پورت SOCKS
  هر لوکیشن را به‌عنوان یک لایهٔ دفاعی اضافه مسدود می‌کنند. این قوانین فقط
  پورت‌هایی را پوشش می‌دهند که خودِ regionhop اختصاص داده (در زنجیرهٔ
  جداگانهٔ iptables به نام `REGIONHOP-SOCKS`)، بنابراین نرم‌افزارهای دیگر
  روی همان سرور — مثلاً پنل یا inbound برنامهٔ 3x-ui روی پورتی در بازهٔ
  ۱۹۰۰۰ تا ۱۹۹۹۹ — هرگز مسدود نمی‌شوند. لوکیشن‌های جدید هم پورت‌هایی را که
  برنامهٔ دیگری روی آن‌ها گوش می‌دهد رد می‌کنند.
- خودِ پنل: هش bcrypt برای رمز عبور، کوکی‌های نشست امضاشده با HMAC،
  `HttpOnly`/`SameSite=Strict`، و قفل‌شدن پس از ۵ تلاش ناموفق ورود از هر
  IP. هر مسیری که تونل‌ها را تغییر می‌دهد نیاز به نشست احرازهویت‌شده دارد.
- فرآیند پنل با کاربر سیستمی غیرمجاز `psipanel` اجرا می‌شود. این کاربر
  هیچ دسترسی دائمی به root ندارد. هر کاری که به‌عنوان root می‌تواند انجام
  دهد، محدود به یک قانون بسیار مشخص در `sudoers` است: دقیقاً
  `systemctl {enable --now|disable --now|restart}` برای واحد هر لوکیشن با نام دقیق آن (به‌صورت صریح فهرست شده، نه با الگوی `psi-tunnel@*`)،
  `systemctl restart psi-panel`، و اجرای یک اسکریپت ثابت با مالکیت root
  به‌نام `self-update.sh` (بدون آرگومان، با مسیر دقیق) برای دکمهٔ
  **Update now** — چیز دیگری روی سرور، ازجمله دسترسی باز به شل، از این
  طریق در دسترس نیست.
- سرویس systemd هر لوکیشن هم علاوه‌بر این با `NoNewPrivileges`،
  `ProtectSystem=strict` و `ReadWritePaths` محدودشده اجرا می‌شود.
- **پنل روی HTTP ساده سرو می‌شود.** رمز عبور و کوکی نشست شما بدون رمزنگاری از شبکه عبور می‌کند و هر کسی در مسیر میان شما و سرور می‌تواند آن‌ها را بخواند. فقط از شبکه‌ای که به آن اعتماد دارید استفاده کنید، یا یک reverse proxy با HTTPS جلوی آن بگذارید، یا آن را روی `127.0.0.1` ببندید (`PANEL_LISTEN` در `/opt/psi-panel/panel/panel.env`) و از طریق تونل SSH واردش شوید.

## حذف کامل

نصب‌کننده را دوباره اجرا کنید و گزینهٔ **Uninstall everything** را انتخاب
کنید — همهٔ سرویس‌ها متوقف و حذف می‌شوند، `/opt/psi-panel` پاک می‌شود، و
ابزار `psictl`، قانون sudoers، و کاربر سیستمی `psipanel` نیز حذف می‌شوند.

## مجوز

[MIT](LICENSE)

</div>
