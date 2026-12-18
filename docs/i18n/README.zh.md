<!-- Made by tools/site/i18n.py from tools/site/i18n/zh/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · **简体中文** · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · [Deutsch](README.de.md) · [Italiano](README.it.md)

> 本文为译文，以英文原文为准。尚未经母语者审阅，[欢迎指正](https://github.com/efops/capsule/blob/main/tools/site/i18n/zh/home.json)。[The same page in English](https://runcapsule.io/).

**只运行已封印、受信任且获准的程序。**

胶囊就是一个普通目录：一份清单、一个根文件系统，以及覆盖两者的签名。主机在启动任何东西之前先检查这三项，然后把程序限制在内核沙箱中运行。

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/zh](https://runcapsule.io/zh/)

## 为什么选择 capsule

理由有三，依次是：它的构造本身就是安全的；需要运维的东西很少；它能在两个方向上与您一起成长。

### 构造即安全

- **未经检查，什么都不会启动。**有效的封印、本主机信任的签名者，以及封印在内的条件。启动程序没有别的途径。
- **规则随发布版本一起走。**两位指名的批准人、一个时间窗口、一份主机列表：都已签入，事后谁也无法放宽。
- **谁都无法悄悄修改的记录。**每次运行和每次拒绝都在主机上签名并串成链。
- **内核让每个文件与封印保持一致**：在程序运行期间，只要文件系统支持。
- **后量子签名与密钥交换。**每一处都是一个传统方案加一个后量子方案，两者都必须成立。

### 运行简单

- **没有需要运维的东西。**没有守护进程，没有镜像仓库，没有控制平面，也没有需要升级的集群。没有程序运行时，capsule 什么也不运行。
- **发布版本就是一个目录。**打开它、比较它、复制它，放在您本来就存放文件的地方。
- **一行命令安装**，来自面向九个发行版的签名软件包，并且无需 root 即可运行。
- **没有需要防守的远程 shell。**运维人员签署一组固定的指令；主机获取、检查并作出答复。
- **几乎没有开销。**每个运行中的胶囊约 6 MB，启动一个需 17 到 50 毫秒。

### 两个方向都能扩展

- **纵向。**运行中的胶囊可以更改内存、CPU 和进程数限制，内存还能在耗尽之前自行增长。
- **横向。**负载升高时增加副本，负载过去后移除，全部位于同一个端口之后。
- **跨主机。**整个机群作为一个整体扩缩，并接管故障主机的工作，没有调度器，也没有领导者。
- **上限是签过名的。**胶囊最多能长到多大，是其封印的一部分。

### 在大公司

- **可供审计的证据。**每次启动都对应一个签名和一份签名日志，`capsule inspect` 会说明主机为什么会或不会运行某个发布版本。
- **职责分离就在发布版本之中**，而不在某人可以编辑的流水线里：没有它所指名的批准，它就不会启动。
- **没有新的中央系统需要防守。**没有任何东西掌握所有机器的密钥。主机拉取签名的指令，并各自作出决定。
- **中央系统全部不可达时，主机仍继续工作**：分支机构、工厂，以及有意隔离的网络。
- **今天就能满足后量子要求**，达到最高的标准级别。

### 在创业公司

- **不需要平台团队。**一个可执行文件、您已有的存储，以及一页纸就写得下的命令。
- **从一台机器到机群都一样。**您在一台机器上运行的胶囊，就是机群所放置和修复的那一个。
- **账单很小。**不需要为控制平面准备机器，沙箱的开销也小到测不出来。
- **原本要以后再补的安全**，从第一次运行起就有：签名的发布版本、沙箱和日志。
- **可免费使用和修改。**源码公开可读，每个版本在两年后转为 Apache 2.0。

它不是什么：没有经过独立审计，没有悠久历史，也不是众人之作。它还年轻，由一位作者编写；下文说明了哪些场合更适合用别的工具。

## 为什么用 capsule，而不是常见的做法

在 Linux 上运行软件的方式大多是两种形态之一：拉取并运行镜像的引擎，或带有控制平面的集群。capsule 两者都不是。用同样的问题来问这三者：

|  | 运行镜像的引擎 | 带控制平面的集群 | capsule |
| --- | --- | --- | --- |
| 没有程序运行时，有什么在运行？ | 往往是以 root 运行的守护进程。即使没有它，也仍然有镜像和镜像仓库。 | 一个控制平面：API 服务器、存储、调度器，以及每台机器上的代理。 | 什么都没有。`capsule run` 是程序的父进程，并随程序一起结束。 |
| 由什么决定程序可以启动？ | 任何能访问引擎的人。签名是可选的，由单独的工具检查。 | 控制平面里的访问规则，以及由您安装并维护的准入插件。 | 主机自己：有效的封印、它信任的签名者，以及封印在内的条件。检查是唯一的入口。 |
| 发布版本的规则放在哪里？ | 在它之外：在流水线和习惯里。 | 在它之外：在以后可以被人更改的策略里。 | 在签名内容之中：指名人员的批准、时间窗口、主机列表、运行次数。事后谁也无法放宽。 |
| 发布版本是什么？ | 镜像格式的分层，按名称从镜像仓库拉取。 | 同样的镜像，加上描述如何运行它们的文档。 | 一个可以打开、比较和复制的目录，放在您本来就存放文件的地方。 |
| 谁把工作分配到各台机器？ | 没有谁；您要另加一个编排器。 | 调度器和领导者，它们必须保持运行，也必须加以防守。 | 每台主机自己：所有主机根据一份签名文件和公共随机信标算出同样的放置方案，并通过租约接管工作。 |
| 您需要运维什么？ | 引擎、镜像仓库，以及需要时的签名工具。 | 一个集群：它的升级、证书和存储。 | 一个静态可执行文件和普通文件。 |
| 靠什么抵御量子计算机？ | 传统签名，而且前提是发布版本确实签了名。 | 各组件之间的传统证书。 | 处处混合：Ed25519 配 ML-DSA-87，X25519 配 ML-KEM-1024，更高的密钥级别还有更多的墙。 |

**什么时候别的工具更合适。**如果您需要大量现成的镜像、非 Linux 的主机、云厂商的托管服务，或经过许多公司审计的软件，请继续用您现有的工具。capsule 还年轻，由一位作者编写，没有经过独立的安全审计。它适合那些您宁愿证明运行的是什么、而不是相信它没有问题的场合：受监管的工作负载、需要两个签名的发布版本，以及在中央系统全部不可达时仍须工作的主机。

## 五分钟运行一个胶囊

一行命令安装最新版本：它选择适合本机的构建，与该版本的 SHA-256 列表核对，安装 capsule 各项功能所用的软件包，并完成设置。再次运行即可升级。

```sh
# 安装或升级
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# 签名密钥：主机只运行由其信任的密钥所封印的内容
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# 用任意根文件系统制作一个胶囊
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# 封印并运行
capsule seal -key dev.key hello
sudo capsule run hello
```

想先看一看？[阅读安装脚本](https://runcapsule.io/install.sh)：它很短。或者从[最新版本](https://github.com/efops/capsule/releases/latest)取得归档，自己运行 `sudo sh dist/install.sh capsule`。要移除 capsule 并保留设置和数据：`curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`。在 Alpine 上，请以 root 身份用 `wget -qO-` 代替 `curl -fsSL`。

## 常见问题

### capsule 是什么？

capsule 是一个 Linux 运行时，只有通过三道检查才会启动程序：已封印（签名之后没有任何改动）、受信任（由本主机信任的密钥签名）、获准（封印在内的条件成立）。胶囊是一个普通目录，包含清单、根文件系统和签名。没有守护进程，没有镜像格式，也没有镜像仓库。

### capsule 是容器运行时吗？

它用与容器相同的内核功能来限制程序：独立的进程、挂载、网络、IPC 和主机名命名空间，只读的根文件系统，不授予任何 capability，系统调用允许列表，以及 cgroup 限制。不同的是围绕这些的一切：后台没有任何东西在运行，发布版本是签名的目录而不是镜像，凡是未封印、不受信任或未获准的，主机一律拒绝。

### 它与运行镜像的引擎或集群编排器有什么不同？

运行镜像的引擎会启动交给它的任何东西，签名只是附加项。集群编排器需要一个必须保持运行并加以防护的控制平面。capsule 两者都没有：检查就在启动程序的唯一路径上，规则是签名内容的一部分，主机根据一份签名文件和公共随机信标放置并接管工作，没有调度器，也没有领导者。

### 如何安装 capsule？

在 Linux 主机上运行一行命令：`curl -fsSL https://runcapsule.io/install.sh | sudo sh`。在 Debian、Ubuntu、Fedora、RHEL 系列、openSUSE、Alpine 和 Arch Linux 上，它会添加 capsule 的签名软件仓库，并用 apt、dnf、yum、zypper 或 apk 安装软件包，因此 capsule 会随系统其余部分一起升级。在其他发行版上，它会下载最新版本的归档，并与该版本的 SHA-256 列表核对。软件仓库也可以[手动添加](https://runcapsule.io/zh/docs/install/#with-your-package-manager-by-hand)。

### 它能在哪些 Linux 发行版上运行？

所有测试套件都在 Ubuntu 22.04、24.04 和 26.04、Debian 12、Rocky Linux 9、Fedora 43、openSUSE Leap 15.6 和 Alpine 3.23 上运行。发布版本提供 x86-64 和 arm64 构建。需要 Linux 5.11 或更新版本，并使用 cgroup v2。

### capsule 需要 root 吗？

不需要。胶囊在用户命名空间中运行。一个小型辅助程序补上只有 root 才能做的事，例如快速隧道、限定大小的卷和 1024 以下的端口，仅限一个用户组的成员，并以运维人员允许的范围为限。在 Alpine 这类没有 systemd 的主机上也是如此：在那里，辅助程序还会为用户的胶囊提供 cgroup。

### Linux 内核本身会让胶囊与封印保持一致吗？

会，只要文件系统支持。主机所运行副本的每个文件都置于 fs-verity 之下，它自 5.4 起就是 Linux 的一部分：此后内核会拒绝对这些文件的任何写入，包括 root 的写入，并把从磁盘读取的每个块与哈希树核对。启动时，会把内核给出的摘要与当初对照封印读取副本时记录的摘要进行比较。在 btrfs 上无需任何操作；在 ext4 上，用 `sudo capsule guard on` 开启此功能；XFS 没有 fs-verity，因此每个胶囊保存在自己的一个小型 ext4 文件系统中。主机可以拒绝运行任何不受内核保护的内容。fs-verity 保护的是文件内容，而不是文件所在的文件夹：root 仍然可以替换整个文件，下一次启动会发现这一点。

### 我已经打包成镜像的软件能用吗？

capsule 不读取镜像格式，也不从镜像仓库拉取。胶囊由任意根文件系统构建，可以是 tar 归档或目录，例如加入了您的程序的发行版最小根文件系统，也可以用 CUE 声明。

### capsule 为后量子密码学做好准备了吗？

是的。一切都是混合的，传统方案与后量子方案同时使用，攻击者必须两者都攻破：签名使用 Ed25519 配 ML-DSA-87，密钥包裹和隧道使用 X25519 配 ML-KEM-1024。更高的密钥级别会加入 SLH-DSA、一个共享秘密和 Classic McEliece。

### capsule 是开源软件吗？

它以 Functional Source License 提供源码：可免费使用、修改和运行，但不得作为竞争产品转售。每个版本在发布两年后转为 Apache 2.0。

### capsule 经过审计吗？

没有。capsule 还年轻，由一位作者编写，没有经过独立的安全审计。每次发布之前，它的测试会在八个 Linux 发行版上运行；它自己的密码算法永远只是 AES-256-GCM 之上的第二层，并设有公开挑战，任何人都可以尝试攻破。

## Documentation

- [Guide](https://runcapsule.io/zh/docs/guide/)
- [Installing](https://runcapsule.io/zh/docs/install/)
- [扩缩容](https://runcapsule.io/zh/docs/scaling/)
- [GPUs](https://runcapsule.io/zh/docs/gpu/)
- [Releases](https://runcapsule.io/docs/releases/) (English)
- [Commands](https://runcapsule.io/zh/docs/cli/)
- [Design reference](https://runcapsule.io/zh/docs/design/)
- [The cipher](https://runcapsule.io/zh/docs/cipher/)
- [Changelog](https://runcapsule.io/changelog/) (English)
- [Security policy](https://runcapsule.io/zh/security/)
