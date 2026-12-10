# vss-embed-cosmo-edge

**简体中文** · [English](README.en.md) · [Apache-2.0 开源许可证](LICENSE)

本补丁为 CosmoEdge 的「视频接入」增加 **VSS** 类型。演示使用大视景 VSS 管理的一台室外球机，在同一个 CosmoEdge 通道里完成原画播放、实时车辆检测和抓图分析。

[了解大视景 VSS](#vss-提供什么) · [体验流程](#体验流程) · [安装与配置](#安装与配置) · [下载 0.1.1 离线补丁](https://github.com/bigviewcloud/vss-embed-cosmo-edge/releases/download/v0.1.1/bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64.tar.gz) · [接入源码](src/)

## VSS 提供什么

![大视景 VSS 产品图，展示视频预览和资源管理界面](images/vss-product-introduction.png)

图中是大视景 VSS 的视频预览和资源管理界面。本演示使用 VSS 的设备目录和实时码流。[产品图来源 · 大视景 VSS RGB MoCap Demo](https://github.com/bigviewcloud/vss-realtime-RGBMocap#vss-提供什么)

| VSS 在本项目中提供的能力 | 对项目的价值 |
| --- | --- |
| **提供视频源和设备目录** | 在 CosmoEdge 添加通道时，可从已配置的 VSS 站点直接选用已有机位，并指定主码流或辅码流。[选择设备](#1-从-vss-目录选设备) |
| **提供原画码流** | 在「实时展示」中可查看 VSS 原画，核对所选机位的视野和画面细节。启用检测任务后，可在同一通道切换至检测叠加画面。[播放原画](#2-播放-vss-原画) |
| **为分析提供实时视频** | 同一通道的视频可用于 CosmoEdge 实时车辆检测，以及抓取当前帧做单图分析。车辆告警可在 CosmoEdge 的事件中心查看。[实时检测与告警](#3-实时车辆检测与告警) · [抓图分析](#4-从-vss-通道抓图分析) |

如果想确认自己的摄像机或视频平台如何接入 VSS，可以通过官网的「联系我们」提供设备型号、现有协议、并发路数和使用场景。[大视景科技官网](https://www.bigviewcloud.com/)

## 体验流程

### 1. 从 VSS 目录选设备

进入「视频接入 → 添加」，将接入类型设为 **VSS**。依次选择 **VSS 平台、视频源、设备**，选主码流或辅码流后保存。接入多台摄像机时，每台保存为一个通道，并可分配各自的算法任务。

![选择 VSS 平台、视频源、室外球机和主码流](images/select-vss-device.png)

「办公区 VSS」是演示实例的显示名，来自站点配置 `sites.json` 里的 `sites[].name`。选中站点后，视频源和设备由该 VSS 的目录接口返回，图中视频源使用了演示名称。只配置一套 VSS 时，表单会自动选中它。

### 2. 播放 VSS 原画

进入「实时展示」，双击上一步保存的通道，把画面下方的「算法叠加」设为「无」。大视景播放器通过同源 WebSocket 接收媒体，在浏览器中使用 WASM 解码、WebGL 渲染。下图直接从室外球机的白天 VSS 主码流取帧，分辨率为 2560 × 1440。

![直接从 VSS 主码流提取的白天道路原画，2560 × 1440](images/outdoor-vss-preview.png)

### 3. 实时车辆检测与告警

在「视频接入 → 场景任务分配」为同一通道选择视频分析场景并启用任务。回到「实时展示」，从「算法叠加」选择「VSS车辆检测」，即可看到车辆类别、检测框和置信度。下图取自 CosmoEdge 的 1920 × 1088 实时叠加输出。

![白天道路实时车辆检测，画面叠加车辆类别和检测框](images/outdoor-live-vehicle-overlay.png)

进入「事件中心 → 检测/分析」，可按通道、场景和时间查询告警。关闭浏览器后，已启用的场景任务仍在 CosmoEdge 后台运行。[查看车辆告警截图](images/outdoor-vehicle-alarm.png) · [下载约 9 秒实时检测片段](images/outdoor-live-vehicle-overlay.mp4?raw=true)

### 4. 从 VSS 通道抓图分析

在「图片分析」选择单图场景，点击「从 VSS 通道抓图」，选择同一通道。点「抓取当前帧」后再点「开始分析」。下面的 1920 × 1088 标注图记录了本次白天抓图检出的 23 个目标。

![CosmoEdge 从同一 VSS 通道抓图并标注 23 个目标](images/outdoor-vss-analysis-result.png)

演示使用预先配置的车辆检测场景和模型。部署后可在 CosmoEdge 为自己的通道分配场景。[抓图分析界面](images/vss-picture-analysis.png) · [CosmoEdge 图片分析文档](https://github.com/cosmo-wander-ai/cosmo-edge/blob/v1.2.0/docs/en/guide/image-analysis.md)

## 接入链路

打开原画或启动分析时，补丁按选定的设备和码流向 VSS 建立播放会话。浏览器通过大视景 Web 播放 SDK 播放原画。后台取流服务把 H.264 或 H.265 视频转封装为容器内 RTSP，由 CosmoEdge 解码、推理、抓图和生成告警。

```mermaid
flowchart LR
    A["摄像机"] --> V["大视景 VSS"]
    V -->|目录 API| D["CosmoEdge · 选设备"]
    V -->|WebSocket 经补丁代理| P["VSS Web 播放 SDK · 看原画"]
    V -->|WebSocket| B["补丁取流服务"]
    B -->|容器内 RTSP| C["CosmoEdge · 检测、告警与抓图分析"]
```

## 安装与配置

补丁适用于 **CosmoEdge v1.2.0 的 Linux x86-64 Docker Compose 构建**。宿主机需要 Python 3 和 Docker Compose v2。安装器会校验原引擎指纹，匹配列表见 [supported-engine.sha256](src/supported-engine.sha256)。容器需要能访问自己的 VSS StdMedia、MediaManager 和媒体 WebSocket 服务。[CosmoEdge x86 构建说明](https://github.com/cosmo-wander-ai/cosmo-edge/blob/v1.2.0/docs/en/guide/build.md#x86-docker-development-runtime)

### 1. 解压安装包

下载后在 Docker 宿主机上选一个长期保留的目录。安装后的容器会从该目录挂载补丁文件。

```bash
tar -xzf bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64.tar.gz
cd bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64
install -m 600 sites.example.json sites.json
```

将校验文件和压缩包下载到同一目录后，可运行 `sha256sum -c SHA256SUMS` 校验文件。[SHA256SUMS](https://github.com/bigviewcloud/vss-embed-cosmo-edge/releases/download/v0.1.1/SHA256SUMS)

### 2. 换成自己的 VSS

编辑刚创建的 `sites.json`。将示例服务地址和 API Key 换成自己环境的实际值，并把 `name` 改为想在 CosmoEdge 中显示的站点名。

```json
{
  "sites": [
    {
      "id": "site-a",
      "name": "我的园区 VSS",
      "stdMedia": "https://stdmedia.example.com",
      "mediaManager": "https://mediamanager.example.com",
      "webSocket": "",
      "authHeader": "bv-api-key",
      "credential": "YOUR_VSS_API_KEY"
    }
  ]
}
```

| 配置项 | 填写方式 |
| --- | --- |
| `id` | 站点唯一标识。新装时可以自定，例如 `site-a`。通道用这个标识关联站点，已有通道只改站点显示名时保留原 `id`。 |
| `name` | 「VSS 平台」下拉框的显示名，可以把示例里的「办公区 VSS」改成自己的名称。 |
| `stdMedia`、`mediaManager` | 填写实际 VSS 的 StdMedia 和 MediaManager 服务根地址，包含 HTTP 或 HTTPS。 |
| `webSocket` | 留空时使用 StdMedia 返回的媒体地址。若该地址从容器不可达，填写容器可访问的 `ws://` 或 `wss://` 根地址。 |
| `authHeader`、`credential` | API Key 模式填 `bv-api-key` 和具有目录查询、播放权限的 Key。真实配置文件权限设为 `600`。 |

接入第二套 VSS 时，在 `sites` 数组再添加一项并使用新的 `id`。已安装的实例修改配置后，在原 Compose 项目中重启 `vss-access` 并刷新页面。把已有通道换到另一套 VSS 时，在「编辑通道」重新选择该站点下的视频源和设备。[配置更新命令](src/README.md#安装)

### 3. 安装补丁

```bash
python3 install.py --config sites.json
```

默认目标容器为 `cosmo-x86`。容器名不同时，追加 `--container 实际容器名`。安装会短暂重建原 CosmoEdge 容器并沿用其数据卷。看到 `VSS access is active` 后刷新控制台，在「视频接入」确认出现 **VSS**。

从 0.1.0 升级时，先在旧安装目录运行 `python3 install.py --uninstall`，再在新目录运行安装脚本。使用已有 `sites.json` 的绝对路径即可复用站点配置。需要卸载时，在当前补丁目录运行 `python3 install.py --uninstall`，恢复原 Compose 配置。

## 补丁与源码

**0.1.1** 修复了高分辨率主码流在后台缩放和回环 RTSP 中出现的彩条、绿屏。已验证室外球机 2560×1440、室内枪机 2048×1536 的 VSS 原画和后台抓图，两路主码流的算法叠加各实播 60 秒。

- [Go 取流服务](src/bridge/)负责读取 VSS 目录、建立播放会话和转封装。
- [CosmoEdge 引擎补丁](src/cosmo-engine.patch)增加 VSS 通道类型并接入现有解码、推理和抓图。
- [CosmoEdge 页面补丁](src/cosmo-web.patch)与 [Vue 组件](src/web/)提供设备选择、原画播放和图片分析入口。
- [安装脚本](src/install.py)和[打包脚本](src/package.py)用于部署离线补丁。[源码构建说明](src/BUILD.md) · [CosmoEdge v1.2.0 基线](https://github.com/cosmo-wander-ai/cosmo-edge/releases/tag/v1.2.0)

接入源码按 [Apache-2.0](LICENSE) 提供。安装包附带可运行的 VSS Web 播放 SDK，各组件沿用原有许可，详情见 [NOTICE](NOTICE) 和包内的 `licenses/`。
