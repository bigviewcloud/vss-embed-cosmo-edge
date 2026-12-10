# vss-embed-cosmo-edge

[简体中文](README.md) · **English** · [Apache-2.0 open-source license](LICENSE)

This patch adds **VSS** as a source type under Video Access in CosmoEdge. The demo uses one outdoor camera managed by BigView VSS. The same CosmoEdge channel plays the original stream, runs live vehicle detection, and provides frames for image analysis.

[What BigView VSS provides](#what-bigview-vss-provides) · [Try the integration](#try-the-integration) · [Install and configure](#install-and-configure) · [Download the 0.1.1 offline patch](https://github.com/bigviewcloud/vss-embed-cosmo-edge/releases/download/v0.1.1/bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64.tar.gz) · [Source code](src/)

## What BigView VSS provides

![BigView VSS product overview showing video preview and resource management](images/vss-product-introduction.en.png)

The graphic shows the BigView VSS video preview and resource management interfaces. This demo uses the VSS device catalog and live streams. [Graphic source · BigView VSS RGB MoCap Demo](https://github.com/bigviewcloud/vss-realtime-RGBMocap/blob/main/README.en.md#what-vss-provides)

| VSS capability used in this project | How it helps |
| --- | --- |
| **Video source and device catalog** | When adding a channel in CosmoEdge, pick an existing camera from a configured VSS site and choose its main stream or substream. [Select a device](#1-select-a-device-from-the-vss-catalog) |
| **Original stream** | Use the original picture in Live View to check the selected camera's view and detail. Once a detection task is enabled, switch to its overlay in the same channel. [Play the original stream](#2-play-the-original-vss-stream) |
| **Live video for analysis** | Use the same channel for live vehicle detection and to capture a frame for image analysis. CosmoEdge shows the vehicle alerts in Event Center. [Live detection and alerts](#3-run-live-vehicle-detection-and-review-alerts) · [Frame capture and analysis](#4-capture-and-analyze-a-frame-from-a-vss-channel) |

To check how your cameras or video platform can connect to VSS, share the device models, streaming protocols, expected number of concurrent streams, and intended use through the website's Contact Us section. [BigView website](https://www.bigviewcloud.com/)

## Try the integration

### 1. Select a device from the VSS catalog

Open **Video Access → Add** (视频接入 → 添加) and set the source type to **VSS**. Select a **VSS site**, **video source**, and **device**. Choose the main stream or substream and save. Create one channel per camera to assign analysis tasks independently.

![Selecting a VSS site, a video source, an outdoor PTZ camera, and its main stream](images/select-vss-device.png)

**Office VSS** (办公区 VSS) is the demo site's display name. It comes from `sites[].name` in `sites.json`. When you choose a site, VSS supplies that site's video sources and devices through its catalog API. The screenshot uses a sample video source name. With one configured VSS site, the form selects it automatically.

### 2. Play the original VSS stream

Open **Live View** (实时展示) and double-click the channel. Set **Algorithm Overlay** (算法叠加) to **None** (无). The BigView player receives media over a same-origin WebSocket, decodes it with WASM, and renders it with WebGL. This 2560 × 1440 daylight frame comes directly from the outdoor PTZ camera's VSS main stream.

![2560 × 1440 daylight road scene from the original VSS main stream](images/outdoor-vss-preview.png)

### 3. Run live vehicle detection and review alerts

In **Video Access → Assign Scenario Tasks** (视频接入 → 场景任务分配), choose a video analysis scenario for the same channel and enable the task. Return to **Live View** and set **Algorithm Overlay** to **VSS Vehicle Detection** (VSS车辆检测) to see classes, bounding boxes, and confidence scores. The frame below comes from the 1920 × 1088 live overlay output.

![Daylight road scene with live vehicle detections and bounding boxes](images/outdoor-live-vehicle-overlay.png)

Open **Event Center → Detection/Analysis** (事件中心 → 检测/分析) to filter alerts by channel, scenario, and time. Enabled tasks keep running in CosmoEdge after the browser closes. [Vehicle alert screenshot](images/outdoor-vehicle-alarm.png) · [Download a 9-second live detection clip](images/outdoor-live-vehicle-overlay.mp4?raw=true)

### 4. Capture and analyze a frame from a VSS channel

In **Image Analysis** (图片分析), choose a single-image scenario. Click **Capture from VSS Channel** (从 VSS 通道抓图) and select the same channel. Click **Capture Current Frame** (抓取当前帧), then **Start Analysis** (开始分析). The annotated 1920 × 1088 frame below shows the 23 detections returned for this daylight snapshot.

![CosmoEdge snapshot analysis with 23 detections from the same VSS channel](images/outdoor-vss-analysis-result.png)

The demo uses a preconfigured vehicle detection scenario and model. After installation, assign a scenario to your own channel in CosmoEdge. [Snapshot analysis interface](images/vss-picture-analysis.png) · [CosmoEdge Image Analysis guide](https://github.com/cosmo-wander-ai/cosmo-edge/blob/v1.2.0/docs/en/guide/image-analysis.md)

## How the integration works

When playback or analysis starts, the patch opens a VSS session for the selected device and stream. In the browser, the VSS Web Playback SDK plays the original stream. For backend analysis, the bridge repackages H.264 or H.265 video as RTSP inside the container. CosmoEdge decodes the stream, runs inference, captures frames, and generates alerts.

```mermaid
flowchart LR
    A["Camera"] --> V["BigView VSS"]
    V -->|Catalog API| D["CosmoEdge device selection"]
    V -->|WebSocket through the patch proxy| P["Original playback in the VSS Web SDK"]
    V -->|WebSocket| B["VSS stream bridge"]
    B -->|RTSP inside the container| C["CosmoEdge detection, alerts, and snapshot analysis"]
```

## Install and configure

The patch supports the **CosmoEdge v1.2.0 Linux x86-64 Docker Compose build**. The host needs Python 3 and Docker Compose v2. The installer checks the original engine binary against the supported fingerprints. The container must be able to reach the VSS StdMedia, MediaManager, and media WebSocket services. [Supported engine fingerprints](src/supported-engine.sha256) · [CosmoEdge x86 build guide](https://github.com/cosmo-wander-ai/cosmo-edge/blob/v1.2.0/docs/en/guide/build.md#x86-docker-development-runtime)

### 1. Extract the offline bundle

Choose a persistent directory on the Docker host. The container mounts the patch files from this directory after installation.

To verify the archive, download the checksum file to the same directory and run `sha256sum -c SHA256SUMS`. [SHA256SUMS](https://github.com/bigviewcloud/vss-embed-cosmo-edge/releases/download/v0.1.1/SHA256SUMS)

```bash
tar -xzf bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64.tar.gz
cd bigview-vss-access-0.1.1-cosmoedge-1.2.0-linux-amd64
install -m 600 sites.example.json sites.json
```

### 2. Configure your own VSS instance

Edit `sites.json`. Replace the example endpoints and API key with your environment's values. Set `name` to the label you want to see in CosmoEdge.

```json
{
  "sites": [
    {
      "id": "site-a",
      "name": "My Campus VSS",
      "stdMedia": "https://stdmedia.example.com",
      "mediaManager": "https://mediamanager.example.com",
      "webSocket": "",
      "authHeader": "bv-api-key",
      "credential": "YOUR_VSS_API_KEY"
    }
  ]
}
```

| Field | What to enter |
| --- | --- |
| `id` | A unique site ID, such as `site-a`. Channels use this ID to identify the site. Keep the ID when changing the display name of an existing site. |
| `name` | The label in the VSS site dropdown. Replace the demo label **Office VSS** (办公区 VSS) with your site's name. |
| `stdMedia`, `mediaManager` | The HTTP or HTTPS base URLs for your StdMedia and MediaManager services. |
| `webSocket` | Leave this empty to use the media address returned by StdMedia. If the container cannot reach that address, supply a reachable `ws://` or `wss://` base URL. |
| `authHeader`, `credential` | For API key authentication, enter `bv-api-key` and a key with catalog and playback permissions. Set your `sites.json` permissions to `600`. |

To add a second VSS instance, add an entry to `sites` with a new `id`. To move an existing channel to another site, open **Edit Channel** (编辑通道) and select the new site, video source, and device.

To apply configuration changes after installation, restart `vss-access` from the patch directory and refresh the page. Substitute the original Compose project name and file paths. List all of the original Compose files in order, followed by the patch's generated `vss-access.compose.json`.

```bash
docker compose -p YOUR_PROJECT -f /path/to/original/compose.yml -f vss-access.compose.json restart vss-access
```

### 3. Install the patch

```bash
python3 install.py --config sites.json
```

The installer targets `cosmo-x86` by default. If your container has a different name, pass it with `--container`. Installation briefly recreates the original CosmoEdge container and reuses its data volumes. When the installer reports `VSS access is active`, refresh the console and look for **VSS** under **Video Access**.

To upgrade from 0.1.0, run `python3 install.py --uninstall` from the old patch directory, then run the installer from the new directory. Pass the absolute path to your existing `sites.json` to reuse its configuration. To remove the patch, run `python3 install.py --uninstall` from the current patch directory to restore the original Compose configuration.

## Patch and source code

Version **0.1.1** fixes colored stripes and green frames affecting high-resolution main streams in the backend scaling and loopback RTSP paths. Testing covered original playback and backend snapshots for a 2560 × 1440 outdoor PTZ camera and a 2048 × 1536 indoor fixed camera. Both main streams were played for 60 seconds each with the analysis overlay enabled.

- The stream bridge reads the VSS catalog, opens playback sessions, and repackages video. [Go source](src/bridge/)
- The engine patch adds the VSS channel type to the existing decoding, inference, and snapshot paths. [CosmoEdge engine patch](src/cosmo-engine.patch)
- The UI adds device selection, original playback, and capture for image analysis. [CosmoEdge web patch](src/cosmo-web.patch) · [Vue components](src/web/)
- The scripts install and assemble the offline patch. [Installer](src/install.py) · [Packaging script](src/package.py) · [Build guide (Chinese)](src/BUILD.md) · [CosmoEdge v1.2.0 baseline](https://github.com/cosmo-wander-ai/cosmo-edge/releases/tag/v1.2.0)

The integration source is available under Apache-2.0. The offline bundle includes the VSS Web Playback SDK. Bundled components retain their respective licenses. See `licenses/` in the bundle for details. [Apache-2.0 license](LICENSE) · [Third-party notices](NOTICE)
