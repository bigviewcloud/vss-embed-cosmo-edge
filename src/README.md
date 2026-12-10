# 大视景 VSS 视频接入补丁 0.1.1

适用于 CosmoEdge v1.2.0 的 Linux x86-64 Docker Compose 实例。补丁在「视频接入 → 新增通道 / 编辑通道 → 接入类型」增加 VSS，并在「实时展示」和「图片分析」接入同一设备。v1.2.0 的通道类型由 C++ 枚举和 Vue 表单定义，安装包包含配套引擎、预编译页面、大视景播放器和取流服务。

0.1.1 修复高分辨率主码流在 CPU 缩放时出现的彩条，以及大关键帧在回环 RTSP 发送队列中丢包引起的绿屏。修复覆盖算法叠加和后台抓图。

## 安装

在运行原 CosmoEdge 的 Docker 宿主机上执行。需要 Python 3、Docker Compose v2 和操作该实例的 Docker 权限。选用可长期保留的目录，默认容器名为 `cosmo-x86`。安装时会短暂停止和重新创建此容器，原 Compose 数据卷、算法资源和现有配置仍由原项目管理。

```sh
tar -xzf bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64.tar.gz
cd bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64
install -m 600 sites.example.json sites.json
vi sites.json
python3 install.py --config sites.json
```

在 `sites.json` 为每个 VSS 实例填写唯一的 `id`、显示名称、StdMedia 和 MediaManager 的 HTTP(S) 根地址，以及获准访问这两项服务的 `bv-api-key`。也可将 `authHeader` 设为 `Authorization` 使用有效会话。会话到期后需要更新凭据。浏览器通过 CosmoEdge 同源入口访问，VSS 凭据保存在宿主机的私有文件中。若 StdMedia 返回的媒体地址无法从容器访问，可在 `webSocket` 显式填写该节点可达的 WS(S) 根地址。增加站点或轮换凭据后执行 `docker compose -p 原项目名 -f 原配置文件 -f vss-access.compose.json restart vss-access`，命令需包含原实例使用的所有 Compose 文件。

安装器校验文件摘要、版本和原引擎指纹，继承原容器项目及其已有的 Compose 配置。包中的 `supported-engine.sha256` 列出了匹配的原引擎。其他构建需用相应发行版重新构建和验证。源代码差异、取流服务和 Vue 组件随包放在 `source/`。

从 0.1.0 升级时，先在旧版安装目录执行 `python3 install.py --uninstall`，再在新版目录按上述方式安装，可直接使用已有站点配置文件的绝对路径。原数据卷会保留，装完可读回 VSS 通道和场景任务。

## 使用

1. 打开「视频接入」，新增通道，接入类型选 **VSS**。依次选择平台、视频源、设备、主码流或辅码流，保存。已有 RTSP 通道也可在「编辑通道」中改绑为 VSS，保留原有通道编号和任务。已有其他协议沿用其原编辑方式。
2. 在「实时展示」打开通道。无算法叠加时，大视景播放器通过 WebSocket 收取原始视频包，使用配套解码 Worker 和 WebGL 画布。平台只有一个已启用的算法时会默认进入该算法叠加画面。选择「无」可切换到 VSS 原画，选择算法名称可查看检测框。
3. 在「分配任务」中选择场景并启用。后台取流服务按需创建和保活 VSS 会话，把 H.264 / H.265 压缩视频重新封装为容器回环 RTSP，供 CosmoEdge 解码、推理、叠加和产生事件。关闭浏览器后，已启用的实时任务继续取流。同一设备、同一码流的后台读者共用一路 VSS 会话。
4. 在「图片分析」选择单图算法，点「从 VSS 通道抓图」并选择通道。插件通过 CosmoEdge 从后台正在接收的流中取得新的 JPEG。点「开始分析」即可沿用原有图片推理流程。

通道配置保存 `vss://平台ID/视频源GUID/设备GUID/码流`。服务目录取自 StdMedia 的已启动视频源和 MediaManager 的设备分页接口。后台支持标准视频包中的 H.264 / H.265 Annex B，音频不参与视频推理。两个内部端口 18143 和 18554 仅监听 CosmoEdge 容器网络命名空间的回环地址。

## 卸载

需要继续使用的 VSS 通道可先在页面改绑为 RTSP，或保留通道配置供重装使用。安装目录内执行以下命令恢复原 Compose 配置。原版引擎无法使用 VSS 通道。

```sh
python3 install.py --uninstall
```

补丁按上游标签的源码构建。[CosmoEdge v1.2.0](https://github.com/cosmo-wander-ai/cosmo-edge/releases/tag/v1.2.0)
