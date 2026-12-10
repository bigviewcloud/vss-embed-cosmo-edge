# 源码构建说明

引擎和页面使用 CosmoEdge 的 `v1.2.0` 标签，基线提交为 `88b3bd727ed89f35ec789f10650362787156d684`。建议在独立的上游检出目录应用补丁。[CosmoEdge x86 构建说明](https://github.com/cosmo-wander-ai/cosmo-edge/blob/v1.2.0/docs/en/guide/build.md#x86-docker-development-runtime)

```bash
# 在干净的 CosmoEdge v1.2.0 源码目录执行
PATCH_SOURCE=/path/to/vss-embed-cosmo-edge/src
git apply --check "$PATCH_SOURCE/cosmo-engine.patch" "$PATCH_SOURCE/cosmo-web.patch"
git apply "$PATCH_SOURCE/cosmo-engine.patch" "$PATCH_SOURCE/cosmo-web.patch"
mkdir -p src/web/src/vss-access
cp "$PATCH_SOURCE"/web/* src/web/src/vss-access/
```

继续按上游构建说明生成 x86-64 的 `cosmo-engine` 和前端 `src/web/dist`。组装安装包时还需要与前端适配代码配套的 VSS Web 播放 SDK。离线包已带适配后的引擎、页面、播放器和安装器。

## 构建取流服务

使用 Go 1.24 或兼容版本。在本项目根目录执行以下命令。

```bash
cd src/bridge
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o vss-access .
```

`TestRTSPForwardsLargeKeyframe` 在实际 TCP 连接上校验大关键帧的 RTP 转发。最初的 256 槽位队列会在同样的输入下丢分片。

## 打包和安装

[package.py](package.py) 将预构建的引擎、页面、取流服务、大视景播放器及许可文件组装为离线包。它使用现有 Windows 构建材料目录，预期其中已有 `cosmo-engine`、`vss-access`、`ca-certificates.crt`、`go/bin/go.exe`、`go-mod/` 和 `web-source/`。命令接收构建材料、播放器和输出目录三个路径参数。

```powershell
python src/package.py 'C:\build\vss-access' 'C:\sdk\videoPlay' '.\downloads'
```

为不同的 CosmoEdge 引擎构建适配包时，先验证该构建与补丁引擎兼容，再更新原引擎指纹列表。已发布包的安装、配置更新和卸载方式见 [安装说明](README.md)。
