<!-- Made by tools/site/i18n.py from tools/site/i18n/tr/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · **Türkçe** · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Bu bir çeviridir. Geçerli olan İngilizce metindir. Henüz ana dili Türkçe olan biri tarafından gözden geçirilmedi. [Düzeltmelerinizi bekliyoruz](https://github.com/efops/capsule/blob/main/tools/site/i18n/tr/home.json). [Bu sayfanın İngilizcesi](https://runcapsule.io/).

**Linux sunucularınız yalnızca onayladığınız şeyi çalıştırır ve her çalıştırmanın imzalı kaydını tutar.**

capsule, mühürlü, güvenilir ve izinli olmayan hiçbir şeyi çalıştırmaz. Bir kapsül sıradan bir dizindir: bir manifest, bir kök dosya sistemi ve ikisinin üzerinde bir imza. Sunucu, herhangi bir şey başlamadan önce üçünü de denetler, sonra programı bir çekirdek korumalı alanına kapatır.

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
- **Küçük bir fatura.** Kontrol düzlemi için makine yok; korumalı alanın maliyeti de ölçülemeyecek kadar az.
- **Normalde sonradan ekleyeceğiniz güvenlik** ilk çalıştırmadan itibaren vardır: imzalı sürümler, korumalı alan, günlük.
- **Kullanması ve değiştirmesi ücretsiz.** Kaynak kodu okumaya açıktır ve her sürüm iki yıl sonra Apache 2.0 olur.

Ne değildir: bağımsız biri tarafından denetlenmiş, eski ya da çok kişinin emeği değildir. Gençtir ve tek bir yazarı vardır; başka bir şeyin nerede daha uygun olduğu aşağıda yazıyor.

## Neden alışılmış yol değil de capsule

Linux'ta yazılım çalıştırmanın çoğu yolu iki biçimden birindedir: imaj çekip çalıştıran bir motor ya da kontrol düzlemi olan bir küme. capsule ikisi de değildir. Aynı sorular, üçüne birden:

|  | İmaj çalıştıran bir motor | Kontrol düzlemi olan bir küme | capsule |
| --- | --- | --- | --- |
| Hiçbir şey çalışmıyorken ne çalışır? | Çoğu zaman root olarak çalışan bir daemon. Olmadığı yerde bile imajlar ve bir kayıt deposu vardır. | Bir kontrol düzlemi: API sunucusu, veri deposu, zamanlayıcı ve her makinede bir ajan. | Hiçbir şey. `capsule run` programın üst sürecidir ve onunla birlikte biter. |
| Bir programın başlayabileceğine ne karar verir? | Motora erişebilen herkes. İmzalar isteğe bağlıdır ve ayrı araçlarla denetlenir. | Kontrol düzlemindeki erişim kuralları ve sizin kurup çalışır tuttuğunuz kabul denetimi eklentileri. | Sunucunun kendisi: geçerli bir mühür, güvendiği bir imzacı ve içine mühürlenmiş koşullar. Denetim tek giriş yoludur. |
| Bir sürümün kuralları nerede durur? | Dışında: iş hatlarında ve alışkanlıklarda. | Dışında: birinin sonradan değiştirebileceği politikalarda. | İmzalanan şeyin içinde: adı belirtilmiş kişilerin onayları, zaman aralıkları, sunucu listeleri, çalıştırma sayıları. Sonradan kimse gevşetemez. |
| Sürüm nedir? | Kayıt deposundan adıyla çekilen, imaj biçiminde katmanlar. | Aynı imajlar ve onların nasıl çalıştırılacağını anlatan belgeler. | Açabileceğiniz, karşılaştırabileceğiniz ve kopyalayabileceğiniz, dosyalarınızı zaten tuttuğunuz yerde duran bir dizin. |
| İşi makinelere kim dağıtır? | Hiç kimse; bir orkestratör eklersiniz. | Ayakta kalması ve savunulması gereken bir zamanlayıcı ve bir lider. | Her sunucu kendi başına: hepsi imzalı tek dosyadan ve herkese açık bir rastgelelik işaretinden aynı yerleşimi hesaplar ve kira yoluyla işi devralır. |
| Neyi işletmeniz gerekir? | Motoru, bir kayıt deposunu ve isterseniz imzalama araçlarını. | Bir kümeyi: yükseltmelerini, sertifikalarını ve veri deposunu. | Tek bir statik çalıştırılabilir dosya ve düz dosyalar. |
| Kuantum bilgisayara karşı ne durur? | Sürümler imzalanıyorsa, klasik imzalar. | Parçaları arasındaki klasik sertifikalar. | Her yerde hibrit: ML-DSA-87 ile Ed25519, ML-KEM-1024 ile X25519 ve daha yüksek anahtar düzeylerinde daha çok duvar. |

**Başka bir şey ne zaman daha uygundur.** Geniş bir hazır imaj kataloğuna, Linux olmayan sunuculara, buluttan yönetilen bir hizmete ya da birçok şirketin denetlediği bir yazılıma ihtiyacınız varsa elinizdekini kullanın. capsule gençtir, tek bir yazarı vardır ve bağımsız bir güvenlik denetiminden geçmemiştir. Çalışanın doğru olduğuna güvenmek yerine bunu kanıtlamak istediğiniz yere uyar: mevzuata tabi iş yükleri, iki imza gerektiren sürümler ve merkezdeki hiçbir şeye ulaşılamadığında da çalışması gereken sunucular.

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

### İmaj çalıştıran bir motordan ya da bir küme orkestratöründen farkı ne?

İmaj çalıştıran bir motor kendisine ne verilirse başlatır; imza bir eklentidir. Küme orkestratörü, ayakta kalması ve korunması gereken bir kontrol düzlemi ister. capsule'de ikisi de yoktur: denetim, program başlatmanın tek yolunun üzerindedir, kurallar imzalanan şeyin parçasıdır ve sunucular işi imzalı tek dosyadan ve herkese açık bir rastgelelik işaretinden, zamanlayıcı ve lider olmadan yerleştirip devralır.

### capsule'ü nasıl kurarım?

Linux sunucuda tek satırla: `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. Debian, Ubuntu, Fedora, RHEL ailesi, openSUSE, Alpine ve Arch Linux'ta capsule'ün imzalı deposunu ekler ve paketi apt, dnf, yum, zypper ya da apk ile kurar; böylece capsule sistemin geri kalanıyla birlikte yükseltilir. Diğer dağıtımlarda son sürümün arşivini indirir ve sürümün SHA-256 listesiyle karşılaştırır. Depolar [elle de eklenebilir](https://runcapsule.io/tr/docs/install/#with-your-package-manager-by-hand).

### Hangi Linux dağıtımlarında çalışır?

Bütün test takımları Ubuntu 22.04, 24.04 ve 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 ve Alpine 3.23 üzerinde çalıştırılır. Sürümler x86-64 ve arm64 için derlenir. cgroup v2 ile Linux 5.11 veya daha yenisi gerekir.

### capsule root gerektirir mi?

Hayır. Kapsüller bir kullanıcı ad alanında çalışır. Küçük bir yardımcı; hızlı tüneller, boyutu belirli birimler ve 1024 altındaki portlar gibi yalnızca root'un yapabildiklerini, tek bir grubun üyelerine ve operatörün izin verdiği ölçüde ekler. Bu, Alpine gibi systemd olmayan sunucularda da geçerlidir: orada yardımcı, kullanıcının kapsülüne cgroup'unu da verir.

### Linux çekirdeğinin kendisi kapsülü mührüne bağlı tutar mı?

Evet, dosya sisteminin desteklediği yerde. Sunucunun çalıştırdığı kopyanın her dosyası, Linux'ta 5.4 sürümünden beri bulunan fs-verity altına alınır: çekirdek artık bu dosyalara yapılan her yazmayı, root'unkiler dahil, reddeder ve diskten okuduğu her bloğu bir özet ağacıyla karşılaştırır. Başlatma, çekirdeğin bildirdiği özetleri, kopya mühürle karşılaştırılırken kaydedilenlerle karşılaştırır. btrfs'te bunun için bir şey gerekmez; ext4'te özelliği `sudo capsule guard on` açar; fs-verity'si olmayan XFS'te her kapsül kendi küçük ext4 dosya sisteminde tutulur. Bir sunucu, çekirdeğin korumadığı hiçbir şeyi çalıştırmamaya ayarlanabilir. fs-verity dosyanın içeriğini korur, bulunduğu klasörü değil: root yine de bir dosyayı bütünüyle değiştirebilir ve bunu bir sonraki başlatma fark eder.

### Zaten imaj olarak paketlediğim yazılımı kullanabilir miyim?

capsule imaj biçimlerini okumaz ve kayıt depolarından bir şey çekmez. Kapsül, tar arşivi ya da dizin olarak herhangi bir kök dosya sisteminden oluşturulur; örneğin bir dağıtımın, programınız eklenmiş en küçük kök dosya sisteminden. CUE ile de tanımlanabilir.

### capsule kuantum sonrası kriptografiye hazır mı?

Evet. Her şey hibrittir; klasik bir yöntem kuantum sonrası bir yöntemle birliktedir, saldırganın ikisini de kırması gerekir: imzalar için ML-DSA-87 ile Ed25519, anahtar sarma ve tüneller için ML-KEM-1024 ile X25519. Daha yüksek anahtar düzeyleri SLH-DSA, paylaşılan bir sır ve Classic McEliece ekler.

### capsule açık kaynak mı?

Kaynağı, Functional Source License altında erişilebilirdir: kullanması, değiştirmesi ve çalıştırması ücretsizdir, ancak rakip bir ürün olarak yeniden satılamaz. Her sürüm, çıkışından iki yıl sonra Apache 2.0 olur.

### capsule denetlendi mi?

Hayır. capsule gençtir, tek bir yazarı vardır ve bağımsız bir güvenlik denetiminden geçmemiştir. Testleri her sürümden önce sekiz Linux dağıtımında çalışır; her zaman yalnızca AES-256-GCM üzerinde ikinci bir katman olan kendi şifresinin de herkesin kırmayı deneyebileceği açık bir yarışması vardır.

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
