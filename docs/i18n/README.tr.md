<!-- Made by tools/site/i18n.py from tools/site/i18n/tr/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · **Türkçe** · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Bu bir çeviridir. Geçerli olan İngilizce metindir. Henüz ana dili Türkçe olan biri tarafından gözden geçirilmedi. [Düzeltmelerinizi bekliyoruz](https://github.com/efops/capsule/blob/main/tools/site/i18n/tr/home.json). [Bu sayfanın İngilizcesi](https://runcapsule.io/).

**Yalnızca onayladığınız çalışır. Her çalıştırma kayıt altındadır.**

capsule, Linux için daemon'suz küçük bir çalışma zamanıdır. Bir programı yalnızca güvendiğiniz bir anahtarla imzalanmışsa ve onunla birlikte imzalanan kurallara uyuyorsa başlatır; her çalıştırmayı ve her reddi kaydeder.

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/tr](https://runcapsule.io/tr/)

## Neden capsule

Şu sırayla üç nedenle: yapısı gereği güvenlidir, işletilecek çok az parçası vardır ve sizinle birlikte iki yönde de büyür.

### Yapısı gereği güvenli

- **Hiçbir şey denetlenmeden başlamaz.** Geçerli bir mühür, bu sunucunun güvendiği bir imzacı ve içine mühürlenmiş koşullar. Bir programı başlatmanın başka yolu yoktur.
- **Kurallar sürümle birlikte taşınır.** Adı belirtilmiş iki onaylayan, bir zaman aralığı, bir sunucu listesi: hepsi imzanın içindedir, sonradan kimse gevşetemez.
- **Kimsenin sessizce değiştiremeyeceği bir kayıt.** Her çalıştırma ve her ret, sunucuda imzalanır ve zincirlenir.
- **Çekirdek her dosyayı mühre bağlı tutar**; program çalışırken ve dosya sisteminin desteklediği yerde.
- **Kuantum sonrası imza ve anahtar değişimi.** Her biri klasik bir yöntemle kuantum sonrası bir yöntemin birleşimidir ve ikisinin de tutması gerekir.

### İşletmesi basit

- **İşletilecek bir şey yok.** Daemon yok, kayıt deposu yok, kontrol düzlemi yok, yükseltilecek küme yok. Hiçbir şey çalışmıyorsa capsule'den de hiçbir şey çalışmaz.
- **Sürüm bir dizindir.** Açın, karşılaştırın, kopyalayın, dosyalarınızı zaten tuttuğunuz yerde saklayın.
- **Tek satırla kurulur**; dokuz dağıtım için imzalı paketlerden gelir ve root olmadan çalışır.
- **Korunacak uzak kabuk yok.** Operatörler belirli bir kümeden emirler imzalar; sunucular bunları alır, denetler ve yanıtlar.
- **Neredeyse hiç maliyeti yok.** Çalışan kapsül başına yaklaşık 6 MB ve başlatmak için 17 ile 50 ms arası.

### İki yönde de ölçeklenir

- **Yukarı.** Bellek, CPU ve süreç sınırları çalışan kapsülde değişir; bellek tükenmeden önce kendiliğinden büyüyebilir.
- **Yana.** Yük altında kopyalar eklenir, yük geçince kaldırılır; hepsi tek bir portun arkasındadır.
- **Sunucular arasında.** Filo tek parça olarak ölçeklenir ve çöken sunucunun işini devralır; zamanlayıcı da lider de yoktur.
- **Tavan imzalıdır.** Bir kapsülün ne kadar büyüyebileceği mührünün parçasıdır.

### Büyük bir şirkette

- **Denetim için kanıt.** Her başlatma bir imzaya ve imzalı bir günlüğe bağlıdır; `capsule inspect` bir sunucunun bir sürümü neden çalıştıracağını ya da çalıştırmayacağını söyler.
- **Görevler ayrılığı sürümün kendisindedir**, birinin düzenleyebileceği bir iş hattında değil: adını verdiği onaylar olmadan başlamaz.
- **Savunulacak yeni bir merkezî sistem yok.** Bütün makinelerin anahtarlarını tutan hiçbir şey yoktur. Sunucular imzalı emirleri çeker ve her biri kendi karar verir.
- **Merkezdeki hiçbir şeye ulaşılamadığında sunucular çalışmaya devam eder**: şubeler, fabrikalar, bilerek dışarıya kapatılmış ağlar.
- **Kuantum sonrası gereksinimlere bugünden hazır**, en yüksek standart düzeyde.

### Bir startup'ta

- **Platform ekibi gerekmez.** Tek bir çalıştırılabilir dosya, zaten sahip olduğunuz depolama ve bir sayfaya sığan komutlar.
- **Tek makineden filoya kadar aynı.** Tek makinede çalıştırdığınız kapsül, filonun yerleştirip ayakta tuttuğu kapsülün ta kendisidir.
- **Küçük bir fatura.** Kontrol düzlemi için makine yok; korumalı alanın maliyeti de, kendine ayrılmış çekirdeklerde, ölçülemeyecek kadar az.
- **Normalde sonradan ekleyeceğiniz güvenlik** ilk çalıştırmadan itibaren vardır: imzalı sürümler, korumalı alan, günlük.
- **Kullanması ve değiştirmesi ücretsiz.** Kaynak kodu okumaya açıktır ve her sürüm iki yıl sonra Apache 2.0 olur.

Ne değildir: bağımsız biri tarafından denetlenmiş, eski ya da çok kişinin emeği değildir. Gençtir ve tek bir yazarı vardır; başka bir şeyin nerede daha uygun olduğu aşağıda yazıyor.

## Neden alışılmış yol değil de capsule

Linux'ta yazılım çalıştırmanın çoğu yolu iki biçimden birindedir: imaj çekip çalıştıran bir motor ya da kontrol düzlemi olan bir küme. capsule ikisi de değildir.

[Üçüne birden sorulan yedi soru](https://runcapsule.io/tr/compare/)

## Çalışan bir kapsüle beş dakika

Tek satır en son sürümü kurar: makineye uygun derlemeyi seçer, sürümün SHA-256 listesiyle karşılaştırır, capsule'ün özelliklerinin kullandığı paketleri kurar ve ayarları yapar. Yükseltmek için yeniden çalıştırın.

```sh
# kur ya da yükselt
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# imza anahtarı: sunucular yalnızca güvendikleri anahtarın mühürlediğini çalıştırır
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# herhangi bir kök dosya sisteminden bir kapsül
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# mühürle ve çalıştır
capsule seal -key dev.key hello
sudo capsule run hello
```

Önce bakmak mı istersiniz? [Kurulum betiğini okuyun](https://runcapsule.io/install.sh): kısadır. Ya da arşivi [son sürümden](https://github.com/efops/capsule/releases/latest) alıp `sudo sh dist/install.sh capsule` komutunu kendiniz çalıştırın. Ayarlarınızı ve verilerinizi koruyarak capsule'ü kaldırmak için: `curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`. Alpine'de `curl -fsSL` yerine, root olarak, `wget -qO-` kullanın.

## Sık sorulan sorular

### capsule nedir?

capsule, bir programı ancak üç denetimden sonra başlatan bir Linux çalışma ortamıdır: mühürlü (imzalandığından beri hiçbir şey değişmemiş), güvenilen (bu sunucunun güvendiği bir anahtarla imzalanmış) ve izin verilen (içine mühürlenmiş koşullar sağlanıyor). Kapsül; manifesti, kök dosya sistemi ve imzası olan düz bir dizindir. Daemon, imaj biçimi ve kayıt deposu yoktur.

### capsule bir konteyner çalışma ortamı mı?

Programları, konteynerlerin kullandığı çekirdek özellikleriyle sınırlar: kendi süreç, bağlama, ağ, IPC ve makine adı ad alanları, salt okunur kök dosya sistemi, sıfır yetenek (capability), sistem çağrıları için izin listesi ve cgroup sınırları. Farklı olan, bunun çevresindeki her şeydir: arka planda hiçbir şey çalışmaz, sürüm bir imaj değil imzalı bir dizindir ve sunucu mühürlü, güvenilen ve izin verilen olmayan her şeyi reddeder.

### capsule root gerektirir mi?

Hayır. Kapsüller bir kullanıcı ad alanında çalışır. Küçük bir yardımcı; hızlı tüneller, boyutu belirli birimler ve 1024 altındaki portlar gibi yalnızca root'un yapabildiklerini, tek bir grubun üyelerine ve operatörün izin verdiği ölçüde ekler. Bu, Alpine gibi systemd olmayan sunucularda da geçerlidir: orada yardımcı, kullanıcının kapsülüne cgroup'unu da verir.

### capsule açık kaynak mı?

Kaynağı, Functional Source License altında erişilebilirdir: kullanması, değiştirmesi ve çalıştırması ücretsizdir, ancak rakip bir ürün olarak yeniden satılamaz. Her sürüm, çıkışından iki yıl sonra Apache 2.0 olur.

### capsule denetlendi mi?

Hayır. capsule gençtir, tek bir yazarı vardır ve bağımsız bir güvenlik denetiminden geçmemiştir. Testleri her sürümden önce sekiz Linux dağıtımında çalışır; her zaman yalnızca AES-256-GCM üzerinde ikinci bir katman olan kendi şifresinin de herkesin kırmayı deneyebileceği açık bir yarışması vardır.

[On bir sorunun tamamı](https://runcapsule.io/tr/questions/)

## Belgeler

- [Kılavuz](https://runcapsule.io/tr/docs/guide/)
- [Kurulum](https://runcapsule.io/tr/docs/install/)
- [Ölçekleme](https://runcapsule.io/tr/docs/scaling/)
- [GPU'lar](https://runcapsule.io/tr/docs/gpu/)
- [Ajanlar](https://runcapsule.io/tr/docs/agent/)
- [Sürümler](https://runcapsule.io/docs/releases/) (English)
- [Komutlar](https://runcapsule.io/tr/docs/cli/)
- [Tasarım başvurusu](https://runcapsule.io/tr/docs/design/)
- [Şifre](https://runcapsule.io/tr/docs/cipher/)
- [Sürümler](https://runcapsule.io/versions/) (English)
- [Değişiklik günlüğü](https://runcapsule.io/changelog/) (English)
- [Güvenlik politikası](https://runcapsule.io/tr/security/)
