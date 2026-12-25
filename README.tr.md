<p align="center">
  <img src="https://cdn.simpleicons.org/counterstrike/FFB400" width="88" alt="Counter-Strike ikonu">
</p>

<p align="center">
  <img src="assets/banner.svg" alt="CS-FPS-OS">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Counter--Strike%202-only-FFB400?logo=counterstrike&logoColor=white&style=for-the-badge" alt="CS2">
  <img src="https://img.shields.io/badge/FACEIT%20AC-uyumlu-FF5500?logo=faceit&logoColor=white&style=for-the-badge" alt="FACEIT AC uyumlu">
  <img src="https://img.shields.io/badge/Windows-11-0078D4?style=for-the-badge" alt="Windows 11">
  <a href="https://github.com/Zazzop/CS-FPS-OS/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Zazzop/CS-FPS-OS/ci.yml?branch=main&label=safety%20tests&style=for-the-badge" alt="CI"></a>
  <img src="https://img.shields.io/badge/lisans-MIT-39FF88?style=for-the-badge" alt="MIT">
</p>

<p align="center"><a href="README.md">English</a> · <b>Türkçe</b></p>

---

**CS-FPS-OS**, normal bir Windows 11 kurulumunu tek iş yapan bir makineye çevirir: **Steam'de CS2 ve FACEIT AC**.
AtlasOS ve Tiny11 kadar agresif temizler, ama FACEIT'in kontrol ettiği her şeyi yerinde bırakır.
Bu yüzden *"missing security updates"*, TPM ya da HVCI hatası vermez.

**Ne kazandırır:** daha az arka plan işlemi, daha az RAM kullanımı, oyunun üstüne açılmayan pencereler, daha fazla gizlilik ve daha küçük bir saldırı yüzeyi.
**Neyi vaat etmez:** FPS. Bu servislerin, görevlerin ya da uygulamaların kapatılmasının CS2'de FPS veya gecikme kazancı sağladığını ölçen hiçbir kaynak bulamadık. Kendi bilgisayarını **Snapshot** (aşağıda) ve bir CS2 benchmark'ı ile ölç.

| | Normal Windows 11 | Varsayılan | `-Extended` ile |
|---|---|---|---|
| `svchost.exe` | [yaklaşık 67-74](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring) | birkaç tane daha az | [yaklaşık 17-21](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring) |
| Boştaki tüm işlemler | 130-160 | henüz ölçülmedi | genellikle 35-45 (Defender açık) |
| FACEIT AC | çalışır | **çalışır** | **çalışır** |

*İşlem sayıları tipik değerlerdir, garanti değildir. Ekran kartı, ses ve fare/klavye yazılımları kendi işlemlerini ekler. Daha küçük bir sayı daha derli toplu bir sistem demektir, daha hızlı bir oyun demek değildir.*

## ⚡ Kurulum

PowerShell'i **yönetici olarak** aç:

```powershell
$v='v1.2.0'; $sha='4C3D8D596A7028E7733215999CD2BCA5689ECE29D6FA0929E32DA2DB5A02114C'; $z="$env:TEMP\CS-FPS-OS-$v.zip"; $d="$env:TEMP\CS-FPS-OS-$v"
iwr "https://github.com/Zazzop/CS-FPS-OS/releases/download/$v/CS-FPS-OS-$v.zip" -OutFile $z -UseBasicParsing
if ((Get-FileHash $z -Algorithm SHA256).Hash -ne $sha) { Remove-Item $z; throw 'SHA-256 mismatch: download not trusted' }
Expand-Archive $z $d -Force; powershell -ExecutionPolicy Bypass -File "$d\CS-FPS-OS.ps1"
```

Yenilikler için [değişiklik günlüğüne](CHANGELOG.md) bak. **v1.1.0 ya da daha eski bir sürümden mi geliyorsun?** Önce [Artık değiştirilmeyenler](#artık-değiştirilmeyenler) bölümünü oku.

Komut sabit bir sürümü indirir. Dosyanın SHA-256 değeri eşleşmezse çalıştırmayı reddeder ([sürüm notları](https://github.com/Zazzop/CS-FPS-OS/releases/latest)).

Ya da ZIP'i [Releases](https://github.com/Zazzop/CS-FPS-OS/releases/latest) sayfasından indir, SHA-256 değerini kontrol et ve klasöre çıkar. **`CS-FPS-OS.ps1`** dosyasına sağ tıkla ve **PowerShell ile çalıştır**'ı seç. Menü bir kez yönetici izni ister.

```
[1] Audit         işlem sayısı, RAM, donanım, ekran kartı, ekranlar, başlangıç, ağ, FACEIT uygunluğu (salt okunur)
[H] Audit report  aynısı; ayrıca masaüstüne HTML + JSON olarak kaydeder
[S] Snapshot      arka plan yükünü ölç, önce ve sonra (salt okunur, 1 dakika)
[P] Preview ALL   Apply ALL'ın yapacağı her değişikliği göster (hiçbir şeyi değiştirmez)
[2] Apply ALL     aşağıdaki tüm adımlar (3-8)
[3] Services      CS2 bilgisayarının ihtiyaç duymadığı servisleri kapat (donanıma göre)
[4] Tweaks        telemetri, öneriler, Widgets, Game Bar kaydı, fare, Yapışkan Tuşlar penceresi, görünüm
[5] Tasks         zamanlanmış görevler + başlangıç uygulamaları
[6] Network       adaptör güç tasarrufu kapalı, NetBIOS/keşif/dosya paylaşımı kapalı
[7] CS2           yüksek performanslı GPU (iki GPU'lu bilgisayarlar için)
[G] GPU           destekleniyorsa donanım hızlandırmalı GPU zamanlamasını aç (isteğe bağlı, yeniden başlatma ister)
[8] Apps          ~30 hazır uygulamayı kaldır (GERİ ALINAMAZ)
[9] Restore       CS-FPS-OS'un yaptığı her şeyi geri al (kaldırılan uygulamalar hariç)
[R] Restore old   yalnızca eski sürümlerin değiştirip bu sürümün artık değiştirmediklerini geri al
[E] Extended set  aç/kapat: kanıtlanmamış ya da bir özelliğe mal olan değişiklikleri de ekler
```
(Menü İngilizcedir.)

Her menü seçeneği [`scripts/`](scripts) klasöründeki bir betiği çalıştırır. Her adım kendi yedeğini alır, bu yüzden adımları tek tek de çalıştırabilirsin.

**Sıra:** Audit → **Preview ALL** → Apply ALL (ya da istediğin adımlar) → **yeniden başlat** → Audit.

Her adım betiği `-Preview` seçeneğini de kabul eder. Aynı algılamayı çalıştırır ve yapacağı her değişikliği listeler, ama hiçbir şey yazmaz.

### Audit raporu

Audit hiçbir şeyi değiştirmez. Sonucu dosyaya kaydedebilir ve iki sonucu karşılaştırabilir:

```powershell
.\scripts\Audit.ps1 -Html -Json                    # masaüstüne kaydeder; başka yer için -OutputFolder <klasör>
.\scripts\Audit.ps1 -Compare before.json           # before.json ile bilgisayarın şu anki hâli
.\scripts\Audit.ps1 -Compare before.json -With after.json
```

- Karşılaştırma, arka plan yükünü (işlem, servis, RAM) ve değişen kontrolleri gösterir. FPS ölçmez.
- Monitör en yüksek yenileme hızında çalışmıyorsa, Oyun Modu kapalıysa ya da Windows sürümün artık güvenlik güncellemesi almıyorsa Audit uyarır ([Microsoft'un destek tarihleri](https://learn.microsoft.com/windows/release-health/supported-versions-windows-client)).
- Dosyalarda bilgisayar adı, kullanıcı adı veya adres yer almaz. İşlem, başlangıç uygulaması ve ağ bağdaştırıcısı adları vardır; paylaşmadan önce göz at.
- Yönetici olarak çalıştır. Yoksa Secure Boot, TPM ve önyükleme ayarları atlanır.

## 🧩 Varsayılan ve Extended

**Varsayılan**, kaybettireceği en az olan settir. **Extended** (`-Extended` ya da menüde **[E]**), geri alınabilen ama faydası kanıtlanmamış, ya da bir özelliğe veya servisler arası yalıtıma mal olan her şeydir. Bunun da CS2'de ölçülmüş bir FPS kazancı yoktur, bu yüzden varsayılan değildir.

| Alan | Varsayılan | Extended'ın eklediği | Extended'ın bedeli |
|---|---|---|---|
| **Servisler** | En fazla 84 servis. Çoğu yalnızca gerektiğinde başlar ve zaten çalışmıyordur: telemetri (DiagTrack), Xbox ağ servisleri, Uzak Masaüstü ve uzak kayıt defteri, WinRM, dosya paylaşım sunucusu, UPnP/SSDP, IP Helper, mobil etkin nokta, P2P, haritalar, konum, telefon, cüzdan ve aşağıdaki donanım grupları | En fazla 17: arama dizinleyici, SysMain, hata raporları (WER), tanılama (DPS), bağlı cihazlar, pano geçmişi, medya paneli, akıllı kart, WSL dosya erişimi | Başlat, Dosya Gezgini ve Outlook'ta arama yavaşlar ya da eksik sonuç verir. CS2 veya bir sürücü çökünce rapor oluşmaz. Sorun gidericiler çalışmaz. Gece ışığı, Phone Link, `Win+V` geçmişi ve akıllı kartla oturum açma gider |
| **Kayıt defteri** | Telemetri "yalnızca gerekli" düzeyinde; reklam, öneri, arama kutusu, Widgets, Recall verisi ve Game DVR yok; Oyun Modu açık; fare ivmesi kapalı; Yapışkan Tuşlar penceresi yok; etkin saatler; animasyon ve saydamlık yok | svchost birleştirme (`SvcHostSplitThresholdInKB`), Store uygulamaları arka planda çalışamaz, `SystemResponsiveness = 10`, OneDrive eşitlemesi kapalı | **Servisler arasında daha az yalıtım** (biri çökünce birkaçı birden gider): Microsoft bunları [güvenilirlik ve güvenlik için](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring) ayırdı. Store uygulamalarından bildirim gelmez |
| **Zamanlanmış görevler** | 12 görev: CEIP, geri bildirim, disk tanılama, haritalar, başlangıç istatistikleri | Hata raporu kuyruğu, cihaz sayımı, OneDrive görevleri | Yukarıya bak |
| **Başlangıç uygulamaları** | Run anahtarları ve Başlangıç klasörleri, Görev Yöneticisi'nin yaptığı şekilde kapatılır. Açık kalanlar: Steam, FACEIT, sesli sohbet, ekran kartı/ses/kulaklık/çevre birimi yazılımları, touchpad sürücüleri, OEM fan ve güç araçları, antivirüs, VPN, şifre yöneticileri, yayın araçları ve OneDrive. `-KeepStartup 'Spotify,Notion'` ile daha fazlası açık kalır | OneDrive de kapanır | OneDrive başlamaz |
| **Ağ adaptörü** | Güç tasarrufu kapalı, RSS açık, keşif, dosya paylaşımı ve NetBIOS kapalı | Interrupt Moderation kapalı, `cs2.exe` için DSCP 46 | İndirme sırasında daha fazla CPU kullanımı. Bazı ağ cihazları [işaretli paketlerle sorun çıkarır](https://learn.microsoft.com/en-us/gaming/gdk/_content/gc/networking/overviews/qos-packet-tagging) |
| **CS2** | Yüksek performanslı GPU | Tam ekran iyileştirmeleri kapalı | Alt-Tab yavaşlar, oyunun üstünde katman (overlay) görünmez |
| **Uygulamalar (GERİ ALINAMAZ)** | Sana ait veri tutmayan yaklaşık 30 uygulama: Copilot, Widgets, Teams, Bing uygulamaları, Solitaire, Office merkezi, Xbox uygulaması, Haritalar, Dev Home, Geri Bildirim Merkezi, Hızlı Yardım... | OneDrive, Xbox Game Bar, Outlook, Posta, Yapışkan Notlar, OneNote, To Do, Clipchamp, Power Automate, Kamera, Saat, Ses Kaydedici, Medya Oynatıcı, Phone Link, Yardım Al | **Yalnızca bu uygulamalarda duran notlar, posta hesapları, kayıtlar ve projeler kaybolabilir** |

`-Extended` ile birlikte `-KeepOneDrive` verirsen OneDrive kalır. Masaüstü, Belgeler ya da Resimler klasörün OneDrive'a yedekleniyorsa zaten kaldırılmaz.
Otomatik uygulama kurulumunu engelleyen ilkeler (`CloudContent`) yalnızca Enterprise ve Education sürümlerinde işler; Home ve Pro'da işi kullanıcıya özel değerler yapar.

### Artık değiştirilmeyenler

Eski sürümler (v1.1.0 dahil) aşağıdakileri de değiştiriyordu. Bu sürüm onlara dokunmaz, Restore ise hâlâ geri alabilir. **Eski bir sürüm kullandıysan** `scripts\Restore.ps1 -Retired` (menüde **[R]**) çalıştır: yalnızca bunları geri alır. Eski sürümlerin sormadan uyguladığı diğer şeyler (Extended'ın çoğu) kalır. Bugünkü varsayılan sete geçmek için: tam Restore, yeniden başlatma, sonra yeniden uygulama.

| Ayar | Neden çıkarıldı |
|---|---|
| Edge ve WebView2 güncelleyicilerini kapatmak | WebView2 birçok uygulamanın içinde bulunur ve güvenlik düzeltmelerini bu yolla alır. Microsoft: [kapatmayın](https://learn.microsoft.com/en-us/windows/iot/iot-enterprise/optimize/services) |
| Compatibility Appraiser görevleri ve InventorySvc | Windows, sana bir sonraki sürümü sunup sunamayacağına bunlarla karar verir. FACEIT de desteklenen bir sürüm ister |
| Dosya Geçmişi, Windows Yedekleme ve ebeveyn denetimlerini kapatmak | Yedeklerini ve aile ayarlarını durdurmak bize düşmez |
| Defender simgesini gizlemek | Korumanın kapandığını görmenin en hızlı yolu odur |
| "Oturum açıkken yeniden başlatma" ilkesi | [Windows 11 için geçerli değil](https://learn.microsoft.com/windows/deployment/update/waas-restart). Yerine etkin saatler geldi |
| Large Send Offload ve Flow Control'ü kapatmak | Microsoft'un düşük gecikme önerisi [send offload'ı açık bırakmaktır](https://learn.microsoft.com/en-us/windows-server/networking/technologies/network-subsystem/net-sub-performance-tuning-nics). Akış denetimi olmadan dolan kuyruk paket düşürür |
| `StartupDelayInMSec`, `VisualFXSetting`, Cortana, Sohbet ve Copilot ilkeleri, karma gerçeklik servisleri, tetikleyicisi olmayan görevler | Güncel Windows'ta etkisi yok ya da artık bulunmuyor |

### Tek bir PC için değil, tüm oyuncu bilgisayarları için

Servis grupları yalnızca bilgisayarın onlara ihtiyacı yoksa kapanır. Neyin algılandığını **Audit** gösterir.

| Grup | Ne zaman açık kalır |
|---|---|
| Yazıcı | Gerçek bir yazıcı kuruluysa (PDF/XPS sayılmaz) |
| Bluetooth | Bilgisayarda Bluetooth varsa; böylece sonradan aldığın kulaklık da çalışır |
| Wi-Fi / WWAN | Devre dışı bırakılmamış bir kablosuz adaptör varsa **veya** bilgisayar laptopsa |
| Sensörler | Laptopsa (otomatik parlaklık, ekran döndürme) |
| Kalem servisi | Dokunmatik ekran ya da kalem varsa |
| Xbox aksesuar servisi | Xbox kolu ya da kablosuz adaptörü takılıysa |
| Game Bar, kayıt servisi ve ilkeleri | İşlemci çift CCD'li bir X3D ise (aşağıda) |
| SysMain (Extended) | Windows sabit diskteyse (önbellek HDD'de işe yarar) |
| Akıllı kart (Extended) | Akıllı kart okuyucu ya da güvenlik anahtarı takılıysa |
| Netlogon, NetBIOS | Bilgisayar şirket/okul etki alanına bağlıysa |

Bir denetim çalışmazsa o grup açık kalır.

**Çift CCD'li Ryzen 9 X3D** (7900X3D, 7950X3D, 9900X3D, 9950X3D ve HX3D laptop işlemcileri): V-Cache yalnızca bir CCD'dedir ve Windows'un oyunu oraya yerleştirmesi gerekir. AMD'nin 7000 serisi kılavuzu yonga seti sürücüsünü, Oyun Modu'nu ve güncel [Xbox Game Bar uygulamasını](https://www.tomshardware.com/news/amd-ryzen-7000x3d-install-guide) ister; [XDA](https://www.xda-developers.com/your-high-performance-power-plan-might-be-hurting-your-cpus-gaming-performance/) buna Dengeli güç planını ekler. Yeni modellere de aynı şekilde davranılır. CS-FPS-OS bu işlemcilerde `-Extended` ile bile Game Bar'ı kaldırmayı reddeder, **Audit** de dördünü birden denetler.

Algılama Windows'un dilinden bağımsız çalışır. Adaptör ayarları çevrilmiş adları değil, sürücünün kayıt anahtar kelimelerini kullanır.
Ad eşleştirme kültürden bağımsızdır; örneğin Türkçe `I/ı` sorunu yaşanmaz.
Bir grubu zorla açık tutmak için: `scripts\Services.ps1 -KeepWifi -KeepBluetooth -KeepPrinter`.

## 🌐 Ağ adaptörü ayarları

Ayarlar, üreticiden bağımsız olarak kablolu ya da kablosuz her fiziksel adaptöre uygulanır (Intel, Realtek, Killer, Marvell, ASIX ve diğerleri).
Bir ayar yalnızca sürücüde varsa **ve** sürücü o değeri kabul ediyorsa değiştirilir.

| Ayar | Değer | Set | Neden |
|---|---|---|---|
| Energy-Efficient Ethernet, Green Ethernet, Advanced EEE, GigaLite, Power Saving Mode, Auto Disable Gigabit, ULP, SIPS, Reduce Speed On Power Down | kapalı | Varsayılan | Güvenilirlik: Intel, [I225-V'deki hız düşüşlerine karşı](https://www.intel.com/content/www/us/en/support/articles/000093989/ethernet-products.html) EEE'yi kapatmayı önerir. Oyun içinde ölçülmüş bir gecikme kazancı yok |
| Selective Suspend (USB adaptörler) | kapalı | Varsayılan | Askıya alınan USB ağ kartı geç uyanır |
| "Bilgisayar bu aygıtı kapatabilir" | kapalı | Varsayılan | Aynı sorunun Windows tarafı |
| Receive Side Scaling | açık | Varsayılan | Windows varsayılanı; bir şey kapattıysa yeniden açılır |
| Bağlantı katmanı keşfi, LLDP, Dosya ve Yazıcı Paylaşımı bağlamaları | kapalı | Varsayılan | Daha sessiz ve güvenli bir yerel ağ. Diğer bilgisayarlar bu PC'nin paylaştığı dosya ve yazıcılara erişemez, PC ağ haritasında görünmez |
| NetBIOS over TCP/IP | kapalı | Varsayılan | Eski yayın trafiği (etki alanındaki bilgisayarlarda açık kalır) |
| Interrupt Moderation | kapalı | Extended | Her paket hemen kesme üretir. Kazanç mikrosaniyelerle ölçülür; bedeli, indirme sırasında [daha fazla CPU kullanımıdır](https://learn.microsoft.com/en-us/windows-server/networking/technologies/network-subsystem/net-sub-performance-tuning-nics) |
| QoS ilkesi: `cs2.exe` → DSCP 46 | açık | Extended | Yalnızca **kendi** modemin bu işarete öncelik veriyorsa işe yarar; internet sağlayıcın yok sayabilir ya da silebilir. Wi-Fi'da varsayılan eşleme [Voice değil Video kuyruğudur](https://www.rfc-editor.org/rfc/rfc8325.html). Ayrıca bilgisayardaki diğer QoS ilkelerini de her ağda geçerli kılar. Etki alanına bağlı olmayan bir Windows 11'in paketleri gerçekten işaretleyip işaretlemediği doğrulanmadı |

Değiştirilmeyenler: TCP auto-tuning, Nagle/`TcpNoDelay`, send offload, akış denetimi ve alım tamponları. CS2 UDP kullanır (Steam Datagram Relay), klasik TCP ayarlarının ona etkisi yoktur.

**Evde biri indirme ya da yayın yaparken oluşan gecikmeyi bunların hiçbiri çözmez.** O kuyruk modemdedir: herhangi bir "bufferbloat" testiyle ölç, modemde SQM (fq_codel ya da CAKE) açarak veya Wi-Fi yerine kablo kullanarak çöz.

## 🎯 CS2 için ayarlar

- `cs2.exe` tüm Steam kütüphanelerinde aranır ve **yüksek performanslı GPU**'ya atanır. Bu yalnızca iki GPU'lu bilgisayarlarda önemlidir. Oyun için yaptığın diğer grafik ayarları korunur.
- Extended ayrıca **tam ekran iyileştirmelerini kapatır**. CS2'de kazanç gösteren bir ölçüm yok. Diğer uyumluluk ayarların korunur.
- Defender açık kalır ve istisna eklenmez. `-DefenderExclusion` ile CS2 klasörü için istisna eklenebilir; ayrıntı için [Güvenlik](#-güvenlik) bölümüne bak.
- **Oyun Modu açılır**, Game Bar kaydı kapanır. Game Bar uygulaması varsayılan olarak kalır.
- Masaüstünde fare ivmesi kapanır. CS2 zaten raw input kullanır.
- Shift'e beş kez basınca oyunun üstüne Yapışkan Tuşlar penceresi açılmaz. Yapışkan, Filtre ya da Geçiş Tuşları'nı kullanıyorsan veya ayarını değiştirdiysen ona dokunulmaz.
- Windows Update indirmeye ve kurmaya devam eder (FACEIT güncellenmemiş bilgisayarı engeller), ama sürücü yüklemez: ekran kartı, yonga seti ve Wi-Fi sürücülerini kendin güncelle. Etkin saatler 08:00-02:00 olarak ayarlanır, Windows bu sürede kendiliğinden yeniden başlamaz. Etkin saatleri kendin seçtiysen seçimin kalır. Ayarlar'da "kuruluşunuz tarafından yönetiliyor" yazısı görünebilir.
- Delivery Optimization P2P kapanır.
- **Güç planına dokunulmaz.** Kendi planını ya da üreticinin planını kullanmaya devam edersin.

## 🖥️ Ekran kartı

Ekran kartı PCI üretici kimliğinden tanınır (NVIDIA, AMD, Intel). İki ekran kartlı laptoplar da desteklenir.
Bu adım varsayılan olarak **yalnızca rapor verir**: ekran kartı, sürücüsü ve aşağıdaki ayarların durumu. Apply ALL hiçbir ekran kartı ayarını değiştirmez.

| Ayar | CS-FPS-OS ne yapar | Neden |
|---|---|---|
| Donanım hızlandırmalı GPU zamanlaması (HAGS) | İsteğe bağlı: menüde **[G]** ya da `-Hags`. Yalnızca ekran kartı ve sürücü desteklediğini bildirirse açılır. Yeniden başlatma ister, Restore geri alır. | [Microsoft](https://devblogs.microsoft.com/directx/hardware-accelerated-gpu-scheduling/) belirgin bir fark beklenmemesi gerektiğini söylüyor. Kendi bilgisayarında dene ve ölç. |
| Multiplane overlay (MPO) | Daha önce kapatılmışsa bildirir, asla değiştirmez | Kapatmak ekran titremesine karşı bir geçici çözümdür, FPS ayarı değildir |

Değiştirilmeyenler: ekran kartı sürücüsü, sürücü paneli ayarları, sürücü zaman aşımı (TDR) ve "Pencereli oyunlar için iyileştirmeler". Sonuncusu pencerede çalışan DirectX 10/11 oyunları içindir; Windows Ayarları'ndan açabilirsin.

## 🛡️ Asla dokunmadıkları

FACEIT AC bunların çoğunu denetler, kalanı da Windows'a gerekir.

| Korunan | Neden |
|---|---|
| **TPM 2.0, Secure Boot** | Kasım 2025'ten beri tüm FACEIT oyuncuları için zorunlu |
| **VBS, hypervisor, IOMMU** | FACEIT, VBS ve IOMMU'yu yüksek Elo'dan başlayarak [dalgalar halinde](https://support.faceit.com/hc/en-us/articles/23117181142556) zorunlu kılıyor |
| **Bellek Bütünlüğü (HVCI)** | FACEIT isteyebilir; ayrıca açık içeren sürücüleri çekirdekten uzak tutar. Açık bırak |
| **bcdedit**: `testsigning`, `nointegritychecks`, `debug`, `nx AlwaysOff` ve `hypervisorlaunchtype off` hiç kullanılmaz | Hepsi *"Your Windows kernel has been modified"* hatası verir |
| **Edge ve WebView2 güncellemeleri** | Birçok uygulamanın içindeki tarayıcı motorunun güvenlik düzeltmeleri |
| **Windows Update** (wuauserv, UsoSvc, WaaSMedic, BITS, CryptSvc, TrustedInstaller) | Güncellemesi eksik sistemde *"missing important Windows security updates"* hatası çıkar |
| **FACEIT servisi ve sürücüsü, Steam Client Service** | Yoksa *"The service cannot be started"* ya da VAC hatası çıkar |
| **W32Time, CryptSvc, kök sertifikalar** | Saat yanlışsa imza doğrulama ve TPM doğrulaması başarısız olur |
| **Defender, Windows Güvenliği arayüzü** | Bellek Bütünlüğü anahtarı buradadır. Defender sökülürse güncelleme altyapısı bozulur. |
| **RasMan, SstpSvc, TapiSrv, RasAuto** | PPPoE ile internete bağlanan (birçok ülkede DSL/fiber) bilgisayarlar bunlara ihtiyaç duyar |
| **UnistoreSvc, UserDataSvc** | Görev çubuğu takvimi, Başlat ve Ayarlar |
| **Exploit korumaları, zararlı sürücü engel listesi** | Kernel bütünlük kontrolü bunlara bakar |
| **Ses, ağ, güvenlik duvarı, WMI, TextInput, camsvc, CaptureService** | Ses, internet ve giriş ekranı çalışsın; Discord mikrofonu ve ekran paylaşımı bozulmasın |
| **Güç planı** | Olduğu gibi kalır |

`tests/Static.Tests.ps1`, kodun bu listedeki hiçbir şeyi değiştirmemesini sağlar.

## 🚫 Bilerek uygulanmayan efsaneler

| Ayar | Gerçek |
|---|---|
| `SystemResponsiveness = 0` | 10'un altı 20'ye yuvarlanır ([Microsoft belgesi](https://learn.microsoft.com/windows/win32/procthread/multimedia-class-scheduler-service)). 10'un bile CS2'de ölçülmüş bir etkisi yok, bu yüzden Extended'da |
| `bcdedit useplatformclock true` (HPET) | Her zaman sorgusunu yavaşlatır. FACEIT'in [bunu geri alma yazısı](https://support.faceit.com/hc/en-us/articles/14605964372124) var. Açıksa **Audit** uyarır |
| `disabledynamictick` / `tscsyncpolicy` | Hata ayıklama seçenekleri, ölçülmüş kazanç yok |
| Timer resolution araçları ("0,5 ms") | Windows 10 2004'ten beri bir programın isteği [yalnızca kendisi için geçerli](https://learn.microsoft.com/en-us/windows/win32/api/timeapi/nf-timeapi-timebeginperiod) ve CS2'nin kendi dosyalarında bu çağrı var |
| `NetworkThrottlingIndex = 0xFFFFFFFF` | Sınır saniyede yaklaşık 10.000 pakettir ve yalnızca medya oynarken geçerlidir. CS2 bunun çok altında kalır |
| `TcpAckFrequency` / `TCPNoDelay` (Nagle) | CS2 UDP kullanır, etkisi yok |
| TCP auto-tuning kapatmak | İndirmeler yavaşlar, oyuna faydası yok |
| `Win32PrioritySeparation = 0x26` | İstemci varsayılanıyla (2) aynı davranış |
| MMCSS "GPU Priority = 8" | Belgelere göre kullanılmıyor |
| HAGS ile büyük FPS artışı | Microsoft belirgin bir fark beklemiyor, bu yüzden burada isteğe bağlı |
| `MouseDataQueueSize` / `KeyboardDataQueueSize` | Gecikme değil, tampon uzunluğu. Küçültmek yalnızca girdi kaybettirebilir |
| MPO kapatmak (`OverlayTestMode`) | Titreme hataları için belgelenmemiş bir anahtar. Kenarlıksız modu yavaşlatabilir |
| MSI modu araçları, zorla Resizable BAR | CS2'de ölçülmüş kazanç yok |
| Bellek sıkıştırmayı ya da sayfa dosyasını kapatmak | Diske daha çok yazılır, bellek dolunca programlar çöker |
| Process Lasso, CPU affinity | CS2 iş parçacıklarını kendisi yerleştirir. Bir CS2 geliştiricisi [bu programı kullanmamalarını istedi](https://cybersport.metaratings.ru/news/razrabotchik-cs2-prosit-igrokov-ne-ispolzovat-programmu-process-lasso-386276/) |
| "FPS için" VBS/HVCI kapatmak | Bulduğumuz iki 2026 CS2 testinde ortalama FPS'te yaklaşık %2-3; karşılığında daha az güvenlik, ayrıca FACEIT oynatmayabilir |

## ↩️ Geri alma

Menü → **[9] Restore**. Tüm çalıştırmalar en yeniden başlayarak geri alınır. Şunlar eski haline döner:

- servis başlangıç türleri
- kayıt defteri değerleri
- zamanlanmış görevler
- başlangıç uygulamaları
- ağ adaptörü ayarları, bağlamalar ve QoS ilkesi
- Defender istisnaları (eklediysen)
- Recall özelliği (açıktıysa)
- eski sürümlerin değiştirdiği her şey, bu sürüm artık değiştirmese bile. Tek istisna: ilk sürüm hazırda bekletmeyi kapatıyordu, Restore yalnızca bunu söyler. Açmak için: `powercfg -h on`

Her çalıştırma, **hiçbir şeyi değiştirmeden önce** `C:\ProgramData\CS-FPS-OS\backup-<zaman>.json` dosyasına yedek yazar ve bir Sistem Geri Yükleme noktası oluşturur (saatte bir tane yeter; aynı saatteki ikinci adım yenisini oluşturmaz). Yalnızca o an için Windows'un günde bir nokta sınırı kaldırılır ve hemen geri konur.
Tamamlanan yedekler `C:\ProgramData\CS-FPS-OS\restored\` klasörüne taşınır. Bir şey geri alınamazsa (örneğin USB ağ adaptörü takılı değilse) o girdi yedekte kalır ve Restore bunu söyler. Daha sonra yeniden çalıştır.
Restore her yedeği kullanmadan önce denetler; ayrıntı için [Güvenlik](#-güvenlik) bölümüne bak.

**Kaldırılan uygulamalar geri gelmez.** İstediklerini Microsoft Store'dan yeniden kurabilirsin (Xbox Game Bar: `9NZKPSTSNW4P`).

## 📏 Öncesi ve sonrası

`Audit` şu anki durumu gösterir. **Snapshot** ise arka plan yükünü bir dakika ölçer, böylece karşılaştırabilirsin:

```powershell
.\scripts\Audit.ps1 -Save before      # önce yeniden başlat, 5 dakika bekle, her şeyi kapat
# uygula, yeniden başlat, 5 dakika bekle
.\scripts\Audit.ps1 -Save after
.\scripts\Audit.ps1 -Compare before,after
```

İşlem sayısını, çalışan servisleri, RAM'i, CPU yükünü, bağlam geçişlerini, kesmeleri, DPC süresini ve açılış süresini yalnızca Windows'un kendi araçlarıyla gösterir. **Bu arka plan yüküdür, FPS değildir.** Her tarafta tek açılış varsa sonuç yalnızca o iki açılışı gösterir, bir şey kanıtlamaz; her tarafta üç açılıştan itibaren %95 aralığı da yazılır. Dosyalar: `%LOCALAPPDATA%\CS-FPS-OS\snapshots`.

## ⚙️ Betikler

| Betik | Ne yapar |
|---|---|
| `CS-FPS-OS.ps1` | Menü (yönetici iznini kendisi ister) |
| `scripts\Audit.ps1 [-Html] [-Json] [-OutputFolder <klasör>]` | Salt okunur rapor |
| `scripts\Audit.ps1 -Compare <before.json> [-With <after.json>]` | İki raporu karşılaştırır |
| `scripts\Audit.ps1 -Save <ad>`, `-Compare <a>,<b>` | Arka plan yükünü ölçer, iki ölçümü karşılaştırır |
| `scripts\All.ps1 [-Extended] [-KeepWifi] [-KeepBluetooth] [-KeepPrinter] [-KeepOneDrive] [-KeepStartup <adlar>] [-DefenderExclusion] [-Hags] [-SkipApps] [-Preview]` | Tüm adımlar |
| `scripts\Services.ps1 [-Extended] [-KeepWifi] [-KeepBluetooth] [-KeepPrinter]` | Servisler |
| `scripts\Tweaks.ps1 [-Extended] [-KeepOneDrive]` | Kayıt defteri ayarları |
| `scripts\Tasks.ps1 [-Extended] [-KeepOneDrive] [-KeepStartup <adlar>]` | Zamanlanmış görevler + başlangıç uygulamaları |
| `scripts\Network.ps1 [-Extended]` | Ağ adaptörleri |
| `scripts\CS2.ps1 [-Extended] [-DefenderExclusion]` | cs2.exe; isteğe bağlı Defender istisnası |
| `scripts\GPU.ps1 [-Hags]` | Ekran kartı raporu; isteğe bağlı GPU zamanlaması |
| `scripts\Apps.ps1 [-Extended] [-KeepOneDrive]` | Uygulama kaldırma |
| `scripts\Restore.ps1 [-Retired] [-BackupFile <yol>]` | Geri alma |

Betiklerin her biri yönetici olarak açılmış `powershell -ExecutionPolicy Bypass -File ...` ile tek başına çalıştırılabilir. Her adım betiği `-Preview` da kabul eder; önizleme yönetici izni gerektirmez. Çıkış kodu 1, bir değişikliğin başarısız olduğunu gösterir; hangisi olduğunu `[!]` satırları söyler.
Tüm listeler [`src/profile.psd1`](src/profile.psd1) dosyasındadır; düzenleyerek kendine göre ayarlayabilirsin. Ama girdileri silme, `Retired` listesine taşı: Restore yalnızca listelerde olanı geri alır.
Güvenlik testleri için: `Invoke-Pester .\tests`. CI bu testleri her push'ta PSScriptAnalyzer ve tam bir önizleme çalıştırmasıyla birlikte koşturur. Ayrıca varsayılan ve Extended setlerini tek kullanımlık bir Windows makinesinde gerçekten uygular (uygulama kaldırma ve adaptör ayarları hariç), geri alır, v1.1.0'ın yazdığı biçimdeki bir yedeği de geri alır ve fark kalırsa hata verir.

Her çalıştırma, yedeğinin yanına bir kayıt dosyası da yazar: `C:\ProgramData\CS-FPS-OS\log-<zaman>.txt`.

## 🔒 Güvenlik

CS-FPS-OS yönetici olarak çalışır. Bu yüzden hem çalıştırması hem geri alması güvenli olacak şekilde tasarlandı. Tehdit modelinin tamamı [SECURITY.md](SECURITY.md) dosyasında.

- **Korumalı yedekler.** `C:\ProgramData\CS-FPS-OS` klasörüne yalnızca Administrators ve SYSTEM erişebilir. Restore her yedeğin sahibini denetler ve yalnızca CS-FPS-OS'un kendisinin yazabileceği girdileri uygular. Klasöre bırakılmış sahte bir yedekle başka ayarlar değiştirilemez.
- **Varsayılan olarak antivirüs kör noktası yok.** Defender açık kalır ve istisna eklenmez. `-DefenderExclusion` CS2 klasörünü taramadan çıkarır. Ancak Steam kütüphanelerine kullanıcı yazabildiği için zararlı yazılım o klasörde Defender'dan saklanabilir. Kazancı yalnızca biraz daha hızlı yüklemedir.
- **Güvenlik yamaları gelmeye devam eder.** Windows Update, Edge ve WebView2 güncellenmeyi sürdürür. Windows Update duraklatılmaz, yalnızca etkin saatlerde yeniden başlatmaz.
- **Extended'ın bir bedeli var.** svchost birleştirme servisleri yeniden ortak işlemlere koyar ve aralarındaki yalıtımı zayıflatır. Hata raporları ve tanılama kapanır.
- **Kernel bütünlüğüne dokunulmaz.** `bcdedit` kullanılmaz; VBS/HVCI/Secure Boot/TPM ve exploit korumaları değiştirilmez. Testler ve CI bunu zorunlu kılar.
- **Doğru hesap.** Yönetici izni veren hesap oturum açmış oyuncu değilse uyarı alırsın. Aksi halde kullanıcıya özel ayarlar yanlış profile yazılırdı.

## ⚠️ Çalıştırmadan önce oku

- **Bu PC bir CS2 makinesine dönüşür.** Varsayılan setle şunlar gider:
  - bu bilgisayara Uzak Masaüstü ve uzaktan yönetim
  - bu bilgisayardan dosya ve yazıcı paylaşımı
  - mobil etkin nokta ve UPnP ile yayınlama/keşif
  - konum ve "cihazımı bul"
  - Xbox ağ oturumu (Game Pass, Minecraft ve başka oyunlar buna ihtiyaç duyar)
  - Widgets, Copilot, Teams ve kaldırılan diğer uygulamalar
  - açık kalacaklar listesinde olmayan uygulamaların otomatik başlaması
- `-Extended` ile [yukarıdaki tabloda](#-varsayılan-ve-extended) yazanlar da gider.
- **Desteklenmeyen:** Windows Insider sürümleri (FACEIT desteklemez).
- **Windows sürümü:** FACEIT Windows 10'u hâlâ kabul ediyor, ama [yalnızca Extended Security Updates açık 22H2'yi ve yalnızca Ekim 2027'ye kadar](https://support.faceit.com/hc/en-us/articles/23117181142556). Windows 11 **24H2 Home ve Pro** [artık güncelleme almıyor](https://learn.microsoft.com/windows/release-health/windows11-release-information): 25H2 ya da 26H2 kur. **Audit** bunu denetler.
- **Şirket veya okul bilgisayarları:** Etki alanı girişi algılanır ve korunur, ama önce BT birimine sor.
- **Aylık Windows güncellemesini kurmaya devam et.** FACEIT bunu kontrol eder.
- **Yasaklı sürücüler yine yasaktır.** Şu yazılımlar FACEIT'te *Forbidden driver* hatası verir: eski MSI Afterburner (RTCore64), WinRing0 kullanan RGB ve fan araçları, Interception. FACEIT, [güncel MSI Afterburner'ın sorunsuz olduğunu](https://support.faceit.com/hc/en-us/articles/360014237259) söylüyor. CS-FPS-OS sürücü kurmaz ve kaldırmaz.
- Sorumluluk kullanıcıya aittir. Apply'dan sonra geri yükleme noktasının oluştuğunu kontrol et.

<sub>Valve veya FACEIT ile bağlantısı yoktur. Counter-Strike, Valve Corporation'ın ticari markasıdır. İkon Simple Icons'tan alınmıştır.</sub>
