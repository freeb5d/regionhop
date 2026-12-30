<div align="center">

**[English](README.md) · [Русский](README.ru.md) · [فارسی](README.fa.md) · 中文**

# regionhop

**单台 Linux 服务器或 Windows 电脑上的多地区隧道管理器：Psiphon、WARP、Opera 和 Hola 出口。**
Web 面板、Telegram 机器人和 SSH 命令行。每个出口都是一个始终只在本机可访问的 SOCKS5 代理。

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

## 目录

- [功能介绍](#功能介绍)
- [环境要求](#环境要求)
- [安装](#安装)
- [Windows](#windows)
- [添加线路前需要做的事](#添加线路前需要做的事)
- [使用方法](#使用方法)
- [可用地区](#可用地区)
- [出口地区](#出口地区)
- [出口引擎：Psiphon、WARP、Opera、Hola](#出口引擎psiphonwarpoperahola)
- [Upstream](#upstream)
- [Telegram 机器人](#telegram-机器人)
- [通过 SSH 管理](#通过-ssh-管理)
- [更新](#更新)
- [目录结构](#目录结构)
- [安全模型](#安全模型)
- [卸载](#卸载)
- [许可证](#许可证)

## 功能介绍

regionhop 在一台服务器上运行多个
[`psiphon-tunnel-core`](https://github.com/psiphon-labs/psiphon-tunnel-core)
实例，每个实例配置为从不同的 Psiphon 地区出口。每个实例都开放自己独立的
SOCKS5 代理——仅绑定在 `127.0.0.1`，因此**永远无法从服务器外部访问**。一个
用 Go 编写的轻量 Web 面板可以添加、删除、启动/停止各条线路、查看日志，
并实时查看哪条线路真正连接成功；同样的操作也可以通过 SSH 用 `psictl`
命令完成。

- 🌍 **一台服务器多地区** — 想开多少条线路都行，每条都运行在独立的 systemd 服务中
- 🔒 **默认只在本机可访问** — SOCKS 端口在 Psiphon 配置中绑定回环地址，防火墙层面再加一道封锁；面板本身无法把它们暴露到外部
- 🖥 **Web 面板** — 密码使用 bcrypt 哈希存储、签名会话 Cookie、登录失败次数超限自动锁定、安装时随机分配监听端口
- 📡 **真实连接状态** — 面板依据隧道自身发出的通知区分 *connecting*（连接中）与 *active*（已连接），连接成功后还会显示出口地区和对应国旗
- 🔀 **上游代理** — 在本机网络屏蔽 Psiphon 的服务器上，让所有隧道先经过 SOCKS/HTTP 代理或 V2Ray 链接（VLESS/VMess/Trojan/Shadowsocks，由内置的 Xray 运行）——见 [Upstream](#upstream)
- 🤖 **Telegram 机器人** — 用按钮在 Telegram 里管理面板：添加线路、重启、测试、删除、获取备份
- 🧩 **不止 Psiphon** — WARP、Opera 和 Hola 作为额外的“引擎”，可按线路选择，最终都是同样的本地 SOCKS5 代理
- ⌨️ **SSH 端控制** — 喜欢命令行的话可以用 `psictl list|start|stop|restart|logs`
- ⚙️ **完全基于 systemd** — 每条隧道以及面板本身都是普通的 systemd 服务：`systemctl status`、`journalctl`、失败自动重启,一应俱全
- 🔄 **自我更新** — 一条命令即可拉取最新版本并重启面板；有新版本时面板会自动提示

## 环境要求

- 一台装有 systemd，并带有 `apt-get`、`dnf` 或 `pacman` 之一的服务器，可以用 root（或拥有 `sudo` 权限的用户）通过 SSH 登录。预期可在以下系统运行：Debian 11/12 及更新版本、Ubuntu 20.04/22.04/24.04 及更新版本、Fedora、Arch Linux（及 Manjaro 等衍生版）。**不支持**没有 systemd 的发行版（例如 Alpine）
- `amd64`、`arm64` 或 `armv7` 架构可走最快路径（一个预编译的整合包，完全不需要 Go）；其他架构会自动安装 Go 并从源码构建——安装流程其余部分完全相同
- 你自己的 Psiphon 部署配置（参见[添加线路前需要做的事](#添加线路前需要做的事)）

## 安装

```bash
bash <(curl -Ls https://raw.githubusercontent.com/freeb5d/regionhop/master/install.sh)
```

这会打开一个交互式菜单。首次运行请选择 **1) Full setup** ——它会检测
服务器架构，从[最新版本](https://github.com/freeb5d/regionhop/releases/latest)
下载一个整合包，其中已包含面板和 `psiphon-tunnel-core` 的 `ConsoleClient`
（`amd64`/`arm64`/`armv7` 无需安装 Go；其他架构会安装 Go 并从源码构建），
安装 systemd 服务，添加防火墙规则阻止外部访问每条线路的 SOCKS 端口，并引导你
设置面板管理员密码。安装结束时会打印出面板的访问地址——其中包含随机的路径
前缀（例如 `http://1.2.3.4:34521/a1b2c3d4e5f6/`），而不仅仅是随机端口。请保存
完整地址；缺少路径时面板无法打开。

**忘记地址了？** 在服务器上运行 `sudo psictl panel-url`，或打开安装菜单选择
**Show panel address**（第 11 项）。地址由 `/opt/psi-panel/panel/panel.env`
中的 `PANEL_LISTEN` 和 `PANEL_PATH_PREFIX` 组成。（`psictl panel-url` 是
shell 命令，不是在菜单里输入的内容——菜单只接受数字。）

同一条命令可以随时重新运行以再次打开菜单（重新构建核心、更换密码、查看
状态、卸载等）——它是幂等的，重复执行不会造成问题。

> 面板和 `ConsoleClient`（Psiphon 自己的隧道核心）每个版本都打包在同一个
> `regionhop-linux-<arch>.tar.gz` 中发布，支持 `amd64`、`arm64` 和 `armv7`。
> 每个 regionhop 版本都会固定它所带的 `ConsoleClient` 版本，`psictl update`
> 始终安装这个固定的整合包，而不是去拉取 Psiphon 的最新源码。

## Windows

从[最新版本](https://github.com/freeb5d/regionhop/releases/latest)下载
`regionhop-windows-amd64.zip`（64 位 Windows 10 或 11），解压到普通文件夹（不要放在
*Program Files*），然后运行 `psi-panel.exe`。窗口中会显示面板地址
（`http://127.0.0.1:8443`），以及仅在首次运行时显示的随机密码。

- 窗口打开时线路才会运行，关闭窗口会停止所有线路。下次启动时，未被你手动停止的线路会自动恢复。
- 面板和代理只能从本机访问。在浏览器或 v2rayN 中填写 `127.0.0.1` 和线路端口（SOCKS5）。
- 文件没有数字签名，SmartScreen 可能会提示：*更多信息 → 仍要运行*。
- **忘记密码？** 关闭程序，删除 `panel.env` 后重新启动，线路会保留。
- **更新：** 关闭程序，把新的 zip 解压覆盖到原文件夹。`data`、`configs` 和 `panel.env` 会保留。Windows 上没有 `psictl` 命令。

## 添加线路前需要做的事

**WARP、Opera 和 Hola 线路无需你准备任何东西**，直接添加即可（见[出口引擎](#出口引擎psiphonwarpoperahola)）。下面是 **Psiphon** 线路需要的：

Psiphon 需要一份由 [Psiphon Inc.](https://psiphon.ca) 作为注册合作伙伴
颁发给你的配置（`PropagationChannelId`、`SponsorId`，通常还包括
`RemoteServerListUrl`/签名公钥等）——regionhop 无法生成或获取这些内容，
也不会随程序附带。在添加第一条线路之前，请把你自己的配置以 JSON 对象的
形式粘贴到面板的 **Psiphon config** 页面（或通过安装脚本菜单中的
**Set Psiphon PropagationChannelId/SponsorId** 选项）；此后添加的每一条
线路都会自动使用这份配置。

`EgressRegion`、`LocalSocksProxyPort`、`ListenInterface` 和
`DataRootDirectory` 始终由 regionhop 自身设定，你粘贴的配置无法覆盖它们
——正是这一点确保了无论你的配置内容是什么，每个 SOCKS 代理都始终绑定在
`127.0.0.1`。

## 使用方法

打开安装结束时打印出的面板地址，登录后：

1. **Psiphon config**（右上角）——粘贴一次你的部署配置
2. **Add location** ——填写名称和地区；SOCKS 端口会自动分配
3. 观察状态徽标从 **connecting** 变为 **active**，Flag 一列会显示 Psiphon 实际落地的地区
4. 按需对每条线路进行 **Restart** / **Stop** / **Remove** / **Logs** 操作

## 可用地区

添加线路时可以选择这些地区。最后一列说明哪些引擎提供该国家（**Psiphon**、**Hola**）；添加表单中的 **Type** 列表只显示你所选引擎的地区。其他引擎：**Opera** 有三个地区——`EU`（欧洲）、`AS`（亚洲）和 `AM`（美洲）；**WARP** 无法选择（由 Cloudflare 在你服务器附近提供出口）。Psiphon 还有 **Any (no preference)**，由 Psiphon 自行选择。

Psiphon：29 个国家 · Hola：49 个国家 · 两者都有：26 个。

**欧洲 🌍**

| | 地区 | 代码 | 引擎 |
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

**亚洲 🌏**

| | 地区 | 代码 | 引擎 |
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

**北美洲 🌎**

| | 地区 | 代码 | 引擎 |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1e6.svg" width="20" alt="CA"> | Canada | `CA` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f2-1f1fd.svg" width="20" alt="MX"> | Mexico | `MX` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1fa-1f1f8.svg" width="20" alt="US"> | United States | `US` | Psiphon, Hola |

**南美洲 🌎**

| | 地区 | 代码 | 引擎 |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1f7.svg" width="20" alt="AR"> | Argentina | `AR` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e7-1f1f7.svg" width="20" alt="BR"> | Brazil | `BR` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1f1.svg" width="20" alt="CL"> | Chile | `CL` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e8-1f1f4.svg" width="20" alt="CO"> | Colombia | `CO` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f5-1f1ea.svg" width="20" alt="PE"> | Peru | `PE` | Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1fb-1f1ea.svg" width="20" alt="VE"> | Venezuela | `VE` | Hola |

**大洋洲 🌏**

| | 地区 | 代码 | 引擎 |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1e6-1f1fa.svg" width="20" alt="AU"> | Australia | `AU` | Psiphon, Hola |
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1f3-1f1ff.svg" width="20" alt="NZ"> | New Zealand | `NZ` | Hola |

**非洲 🌍**

| | 地区 | 代码 | 引擎 |
|---|---|---|---|
| <img src="https://cdn.jsdelivr.net/gh/twitter/twemoji@14.0.2/assets/svg/1f1ea-1f1ec.svg" width="20" alt="EG"> | Egypt | `EG` | Hola |

Psiphon 和 Hola 只能指定出口国家，不能指定具体城市。

## 出口地区

一旦某条线路显示 **active**，面板的 Flag 列就会显示 Psiphon 实际连接到
的服务器地区及对应国旗。这个信息来自 `psiphon-tunnel-core` 自身在日志中
发出的 `ConnectedServerRegion` 通知——不发起任何外部请求，不涉及任何第
三方服务。

## 出口引擎：Psiphon、WARP、Opera、Hola

每条线路由一个**引擎**运行，添加时选择（在面板的 *Type* 列表里，或在 Telegram 机器人里）。它们最终都是 `127.0.0.1:<port>` 上的 SOCKS5 代理，所以测试、防火墙规则、自动重启、3x-ui 出站、备份和机器人对它们都一样适用。

| 引擎 | 免费、无需注册 | 能否选择出口 | 说明 |
|---|---|---|---|
| **Psiphon**（默认） | 需要你自己的 Psiphon 配置 | 列表中的任一国家，或 *Any* | 原有引擎 |
| **WARP** | 是：自动为你创建免费匿名 Cloudflare 账号 | **不能**：由 Cloudflare 在你服务器附近提供出口 | 重启会创建新账号，通常意味着新 IP |
| **Opera** | 是：Opera 浏览器的免费 VPN | 只有**欧洲、亚洲、美洲**（不是国家） | 数据中心 IP 的 HTTPS 代理，仅 TCP |
| **Hola** | 是：Hola 扩展的免费代理 | 40 多个国家 | 数据中心 IP，非官方 |
| **Hola + WARP** | 是 | 40 多个国家 | Hola 通过专属的 WARP 账号；数量不限，多一跳 |

**直连的 Hola 每台服务器只能有一个**：Hola 会拒绝同一 IP 的第二条线路（`407 Auth Failed suspicious`）。更多请使用“Hola + WARP”：每条都会注册自己的 WARP 账号，并让 Hola 通过它连接，因此 Hola 看到的是 Cloudflare 地址而不是服务器地址。国家的选择与 Hola 相同。

依赖后三者之前请注意：

- **它们都是非官方的。** WARP、Opera、Hola 没有为此提供公开 API，引擎使用的是它们自家应用所用的调用，可能随时失效或改变。这时线路会一直显示 *connecting*，`psictl logs <name>` 会显示原因。Psiphon 最可靠。
- **数据中心 IP 的出口**更容易被 Google 等网站屏蔽。用线路上的 **Google** 测试页签查看。
- **换新 IP：** *Restart*、机器人里的 *New IP* 按钮和自动重启，对 WARP 会通过注册新账号换 IP；对 Opera 和 Hola 则由客户端重新选择代理。Upstream 设置对 Psiphon、Opera 和 Hola 有效，对 WARP 无效。
- Opera 和 Hola 程序（[opera-proxy](https://github.com/Alexey71/opera-proxy) 与 [hola-proxy](https://github.com/snawoot-proxies-forks/hola-proxy)，均为 MIT）在发布工作流中从**固定的**提交构建，而不是最新提交，并由 `psictl update` 安装。这些新类型的线路需要已更新到此版本的服务器。

## Upstream

如果服务器自身的网络屏蔽或限速 Psiphon，可以在面板的 **Psiphon config** 页面设置上游。设置后 Psiphon、Opera 和 Hola 线路都会先经过它（WARP 始终直连），正在运行的线路会被重启以应用变更：

- **SOCKS / HTTP 代理** — 形如 `socks5://127.0.0.1:1080` 或 `http://user:pass@host:3128` 的地址（交给 Psiphon 自带的 `UpstreamProxyUrl`）。
- **V2Ray** — 粘贴 `vless://`、`vmess://`、`trojan://` 或 `ss://` 链接，或 Xray 出站 JSON。regionhop 用内置的 Xray（`regionhop-upstream.service`）运行它，SOCKS 入口仅监听 `127.0.0.1:18999`，并在应用前用 `xray run -test` 检查配置。

## Telegram 机器人

用按钮在 Telegram 里管理面板。

1. 在 Telegram 中找到 **@BotFather**，创建机器人并复制它的 **令牌（token）**。
2. 查出你自己的 **数字 ID**：打开新机器人并发送 `/start`，它会回复你的数字（`@name` 这样的用户名不行）。
3. 在面板中打开 **Settings → Telegram bot**，勾选启用，粘贴令牌和你的 ID（多个管理员用逗号分隔），然后保存。面板会从 Telegram 读取机器人名称并显示，同时给每位管理员发一条问候消息。如果某位管理员还没打开过机器人，请先在里面点 **Start**。

机器人里可以做的事：

- **菜单**（`/menu`）：📋 线路、➕ 添加线路、🔄 全部重启、💾 备份、帮助。
- **线路**：每条线路及其状态和出口国家。点某条线路打开它的卡片：🔄 *换新 IP*、🧪 *测试*（延迟和出口 IP）、🔎 *Google*（该 IP 能否访问 Google/Gemini）、⏹ *停止* / ▶ *启动*、🗑 *删除*。卡片会原地更新。
- **添加线路**：用按钮选国家并确认。线路名取自国家代码（`gb`、`gb-2`……）。
- **备份**：`/backup` 发送与 *Settings → Backup* 相同的 JSON 文件。
### 命令

| 命令 | 作用 |
|---|---|
| `/menu` | 主菜单 |
| `/list` | 线路及其状态 |
| `/add` | 用按钮选择国家并添加线路 |
| `/add <name> <REGION>` | 用自定义名称添加，例如 `/add uk GB` |
| `/restart <name>` | 重启线路（换新 IP） |
| `/on <name>  ·  /stop <name>` | 启动或停止线路 |
| `/test <name>` | 延迟和出口 IP |
| `/google <name>` | 该 IP 能否访问 Google/Gemini |
| `/remove <name>` | 删除线路（需确认） |
| `/regions` | 地区代码列表 |
| `/backup` | 发送备份文件 |
| `/help` | 帮助 |

只有你在面板里填写的 ID，并且只能在与机器人的私聊中，才能使用它；其他人只会被告知他们自己的 ID。重启后旧消息会被忽略，删除线路和“全部重启”都需要确认。面板只需能访问 `api.telegram.org`（使用 polling，不需要 webhook 或开放端口）。令牌保存在 `/opt/psi-panel/data/telegram.json`（权限 0600），不会再次显示。注意：通过 Telegram 发送的备份包含你的 Psiphon 配置，请只添加你信任的管理员。

## 通过 SSH 管理

```bash
psictl list                 # 列出所有线路对应的 systemd 服务
psictl start de-1           # 启用并启动某条线路
psictl stop de-1
psictl restart de-1
psictl logs de-1            # 最近 200 行日志
psictl panel-url             # 再次显示面板地址（需 root 权限）
psictl panel-restart
psictl panel-logs
psictl check-update          # 比较当前版本与 GitHub 最新版本
psictl update                # 将面板更新到最新版本并重启
```

## 更新

有新版本发布时，面板会显示一条横幅提示（每小时自动检查一次，也可以点击
页面底部的 **Check for updates** 按钮手动检查），旁边就有一个
**Update now** 按钮——点击后会在后台执行更新并自动重启面板。

这个按钮是面板唯一能以 root 身份触发的操作：它通过一条限定了精确路径的
NOPASSWD `sudoers` 规则，运行一个固定的、由 root 所有的脚本（详见
[安全模型](#安全模型)）——这并不是开放的 shell 访问权限。它执行的流程和
下面这条命令完全相同：

```bash
psictl update
```

或者在未安装 `psictl` 的情况下：

```bash
bash <(curl -Ls https://raw.githubusercontent.com/freeb5d/regionhop/master/install.sh) update
```

以上三种方式都会拉取最新版本、更新面板（尽量使用预编译二进制文件）、重新
安装 systemd 服务并重启面板。它们都**不会**改动已经构建好的
`ConsoleClient`——如果还想用 Psiphon 上游最新源码重新构建核心，请使用
安装脚本菜单中的 **Rebuild core only** 选项。

## 目录结构

| 路径 | 作用 |
|---|---|
| `install.sh` | 交互式安装脚本/菜单，可安全地重复运行 |
| `panel/` | Go 编写的 Web 面板（鉴权、仪表盘、设置） |
| `systemd/psi-tunnel@.service` | systemd 服务模板，为每个地区实例化为 `psi-tunnel@<name>` |
| `systemd/psi-panel.service` | 面板自身的 systemd 服务 |

在服务器上，所有内容都存放在 `/opt/psi-panel/` 下：

```
/opt/psi-panel/
├── core/ConsoleClient       # 已构建的 Psiphon tunnel-core 二进制文件
├── configs/<name>.json      # 每条线路生成的 Psiphon 配置
├── data/<name>/             # 每条线路对应的 Psiphon 数据目录
├── data/tunnels.json        # 面板维护的线路清单
├── panel/psi-panel          # 面板二进制文件（下载或本地构建）
├── panel/extra-config.json  # 你粘贴的 Psiphon 部署配置
└── VERSION                  # 当前已安装的 regionhop 版本号
```

## 安全模型

- 每条线路的 `LocalSocksProxyPort` 和 `ListenInterface: "lo"` 是在与你
  粘贴的 Psiphon 配置合并**之后**才应用的，因此你粘贴的任何内容都无法把
  SOCKS 端口移出回环地址——这个保证与你的配置内容完全无关。
- 防火墙规则会额外、独立于配置内容地拦截所有指向每条线路自身 SOCKS 端口的
  外部流量，作为纵深防御的一层。规则只覆盖 regionhop 自己分配的端口（放在
  单独的 iptables 链 `REGIONHOP-SOCKS` 中），因此同一台服务器上的其他软件——
  例如恰好使用 19000–19999 范围内端口的 3x-ui 面板或入站——永远不会被拦截。
  新增线路时也会跳过已有程序正在监听的端口。
- 面板自身：密码使用 bcrypt 哈希，会话 Cookie 使用 HMAC 签名，带有
  `HttpOnly`/`SameSite=Strict` 属性，同一 IP 连续 5 次登录失败会被锁定。
  任何会改动线路状态的路由都必须先通过身份验证。
- 面板进程以无特权的系统用户 `psipanel` 运行，不具备任何常驻的 root
  权限。它能以 root 身份执行的操作被严格限定在一条 `sudoers` 规则内：
  仅有 `systemctl {enable --now|disable --now|restart}`，对象是每条线路自己的单元，按其确切名称显式列出（而不是 `psi-tunnel@*` 通配符）、
  `systemctl restart psi-panel`，以及为 **Update now** 按钮执行一个固定
  的、归 root 所有的 `self-update.sh` 脚本（不带任何参数，路径完全固定）
  ——服务器上没有任何其他东西、也没有任何开放的 shell 权限可以通过这条
  规则被触及。
- 每条线路自身的 systemd 服务还额外启用了 `NoNewPrivileges`、
  `ProtectSystem=strict`，以及受限的 `ReadWritePaths`。
- **面板通过明文 HTTP 提供服务。** 你的密码和会话 Cookie 会不加密地在网络上传输，你与服务器之间路径上的任何人都能读取。请只在可信网络中使用，或在前面加一层 HTTPS 反向代理，或让它只绑定到 `127.0.0.1`（`/opt/psi-panel/panel/panel.env` 中的 `PANEL_LISTEN`），再通过 SSH 隧道访问。

## 卸载

重新运行安装脚本并选择 **Uninstall everything**——它会停止并删除所有
服务、删除 `/opt/psi-panel`、移除 `psictl` 辅助命令、sudoers 规则，以及
`psipanel` 系统用户。

## 许可证

[MIT](LICENSE)
