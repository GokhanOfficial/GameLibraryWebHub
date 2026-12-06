# GAME LIBRARY WEB HUB PROJECT

## 1) Hedef ve kapsam

### MVP (v0.1)

* **Sadece Steam**: Steam Web API ile kütüphaneyi çek, normalize et, SQLite’a yaz, Web UI’da göster.
* **Çok hesap**: Birden fazla Steam hesabı eklenebilsin (SteamID64), her birine **display name** verilebilsin.
* **Account yönetimi**: UI’dan **enable/disable**, manuel sync, son sync zamanı ve hata logu görülebilsin.
* **Heroic tarzı UI**: Büyük **dikey (portrait) cover** grid, responsive; oyuna tıklayınca **detay sayfası**.

### v0.2+ (altyapı hazır)

* Epic / GOG / Amazon için “connector” iskeleti hazır olacak (stub), sonradan eklemek kolay olacak.

---

## 2) Mimari (connector tabanlı, genişletilebilir)

### Monorepo

* `backend/` → **FastAPI (async)** + SQLAlchemy 2.x + Alembic + SQLite
* `frontend/` → **Next.js (App Router)** + Tailwind + shadcn/ui
* `shared/` → (opsiyonel) ortak tipler / OpenAPI client

### Connector Interface (kritik tasarım)

Her platform şu sözleşmeyi uygular:

* `fetch_library(account) -> list[RawGame]`
* `normalize(raw) -> CanonicalGame`
* (opsiyonel) `fetch_details(game)` (detay sayfası zenginleştirme)

Böylece Steam dışını eklerken sadece yeni bir connector + mapping yazarsın; UI/DB/endpoint aynı kalır.

---

## 3) SQLite performans stratejisi (hızlı search şartına göre)

### 3.1 FTS5 ile hızlı arama

* `games` tablosu + `games_fts` (FTS5) sanal tablo:

  * `title`, `account_display_name`, `platform` gibi alanlar indexlenir.
* `games_fts` **external content** modunda tutulur ve **trigger**’larla `games` değiştikçe güncel kalır (FTS5 bunu öneriyor). ([sqlite.org][1])

### 3.2 Klasik indexler

* `games(account_id, platform)`
* `games(platform_app_id, platform)` (upsert için)
* `games(last_played_at)` ve `games(playtime_minutes)` (sıralamalar için)
* `accounts(platform, is_enabled)` (listeleme için)

### 3.3 SQLite ayarları (pratik)

* `WAL` mode + uygun `busy_timeout`
* Tek kullanıcılı sistemde bu yaklaşım genelde yeterince hızlı olur; FTS ile arama “büyük kütüphanelerde” bile akıcı kalır.

---

## 4) Veri modeli (tek kullanıcı + çok account)

### `accounts`

* `id` (UUID)
* `platform` (şimdilik sadece `steam`)
* `display_name` (UI’da gösterilecek)
* `external_id` (SteamID64)
* `is_enabled` (enable/disable)
* `last_sync_at`, `last_error`
* `created_at`, `updated_at`

### `games` (canonical)

* `id` (UUID)
* `account_id`
* `platform` (`steam`)
* `platform_app_id` (Steam appid)
* `title`
* `playtime_minutes` (Steam API sağlıyorsa)
* `last_played_at` (varsa)
* `cover_portrait_url` (Heroic benzeri dikey)
* `cover_landscape_url` (fallback)
* `store_url`
* `ownership` (owned/free/subscription — şimdilik `owned`)
* `raw_payload` (JSON) (future-proof)

> “Boyut vs.”: Steam Web API her oyunun indirme/kurulum boyutunu güvenilir şekilde vermiyor. Bu yüzden şemaya `install_size_bytes` gibi bir alan koyup **ileride** “lokal Steam kütüphanesi tarama” veya “steamcmd/appinfo” gibi bir modülle doldurmak en mantıklısı.

---

## 5) Steam entegrasyonu (v0.1)

### Kütüphane çekme

* Steam Web API: `IPlayerService/GetOwnedGames` (include_appinfo ile isim/icon verilerini almak için). ([Steamworks][2])
* Not: Profil gizliyse owned-games beklediğin gibi dönmeyebilir.

### Kapak görselleri (Heroic tarzı dikey)

Dikey kapak için “media resolver” katmanı:

1. Steam “library asset” URL dene (bazı oyunlarda 404 olabilir, fallback şart). Lutris loglarında `library_600x900.jpg` 404 örnekleri var. ([GitHub][3])
2. Fallback: header/capsule gibi yatay görsel
3. (v0.2 opsiyonel) SteamGridDB entegrasyonu: Heroic tarafında da cover iyileştirme için bu yaklaşım konuşuluyor. ([GitHub][4])

Bu sayede UI her zaman “büyük kart” gösterebilir.

---

## 6) Backend API (tek kullanıcı)

* `GET /api/accounts`
* `POST /api/accounts` (Steam hesabı ekle: steamid64 + display_name)
* `PATCH /api/accounts/{id}` (display_name değiştir, enable/disable)
* `POST /api/accounts/{id}/sync` (manuel sync)
* `GET /api/games`

  * query: `q` (FTS), `account_id`, `sort` (title/playtime/last_played), `owned_only`
* `GET /api/games/{id}` (detay)
* `GET /api/stats` (toplam oyun sayısı, hesap bazlı dağılım, son sync)

### Background sync (Redis yok)

* Basit: FastAPI startup’ta APScheduler.
* Önemli tasarım notu: Prod’da birden fazla worker ile koşarsan scheduler her worker’da çalışabilir. Çözüm:

  * “worker mode” (ayrı proses) veya
  * tek worker + scheduler.

---

## 7) Frontend UI (Heroic benzeri, responsive)

### Sayfalar

1. **Dashboard**

   * Toplam oyun, hesap sayısı, son sync durumları
2. **Library**

   * Responsive grid (mobilde 2 kolon, tablette 3–4, desktop 6+)
   * Büyük **portrait cover** kartları
   * Üstte search bar (FTS), filtre (account), sort
   * Kart üzerinde küçük “account badge” (display name)
3. **Game Detail**

   * Büyük portrait cover
   * Başlık, appid, store link
   * Playtime, last played
   * (ileriye dönük) boyut/metadata alanları
4. **Accounts**

   * Hesap ekleme formu
   * Liste: display name, steamid64, son sync, **enable/disable toggle**, “Sync now” butonu
   * Hata varsa son hata mesajı

### Görsel kalite

* Skeleton loading
* Image lazy-load
* Hover overlay (Heroic tarzı)
* Dark theme varsayılan (isteğe göre)

---

## 8) Milestone planı

### M1 (Steam + UI temel)

* DB + migrations
* Steam connector (owned games)
* Accounts CRUD + enable/disable
* Library grid + detail page

### M2 (FTS + hız + polish)

* FTS5 + trigger’lar
* Sort/filter optimizasyonları
* Media resolver fallback zinciri
* Basit scheduler + manuel sync logları

### M3 (Connector altyapısını “tak-çalıştır” hale getirme)

* Epic/GOG/Amazon için stub connector
* UI’da “platform” alanları hazır ama gizli/kapalı