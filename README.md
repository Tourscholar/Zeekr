# ZeekrLite

轻量极氪车况 App（Android），手机号 + 短信验证码登录，只读展示车辆状态：
电量 / 续航、充电、本月里程与电耗、上次充电、胎压、门窗、座舱、哨兵、
保养、车辆位置（高德地图）与三维车模。

> 非官方项目，与极氪（Zeekr）无任何关联。数据来自官方 App 后台的非官方
> 接口，随时可能因后台更新失效。令牌只保存在本机应用私有目录，请勿外发；
> 同一账号在官方 App 与本 App 之间单会话互踢，建议用小号分享车辆后登录。

## 技术栈

- 界面与应用逻辑：Go + [MyGo](https://github.com/egoist/mygo)（`main.go`、`view.go`）
- Android 宿主：Kotlin（`internal/phone/kotlin/`），内嵌 Chaquopy Python
- 车辆数据客户端：Python（`internal/phone/kotlin/src/main/python/`），
  短信登录通道基于 [RexzeLu/zeekr_ha](https://github.com/RexzeLu/zeekr_ha)（MIT）
- 三维车模：WebView + three.js（`assets/localviewer/`），模型运行时下载缓存
- 极氪 7X：按车型识别，车模页提供 GLB 导入入口。可用模型：Sketchfab「Zeekr 7X 2025」by ItsDiyor（CC BY 4.0，https://sketchfab.com/3d-models/665a30d4c74048e4aec4749411844062 ，下载需登录 Sketchfab，下载后在 App 内导入）
- 地图与位置：高德 Android SDK + 高德 Web 服务（逆地理 / 静态地图）

## 配置（构建前必填）

本仓库不包含任何个人密钥，两个高德 key 需要自己申请
（[高德开放平台](https://lbs.amap.com/)）：

1. **Android SDK key**：把 `internal/phone/kotlin/src/main/AndroidManifest.xml`
   里的 `YOUR_AMAP_ANDROID_KEY` 换成自己的 key（包名 `app.zeekrlite.vehicle`）。
2. **Web 服务 key**：通过环境变量注入，留空则位置 POI 与静态地图预览自动禁用，
   其余功能不受影响：

   ```sh
   export AMAP_WEB_KEY="你的高德 Web 服务 key"
   ```

## 构建

需要 Go 与 MyGo 工具链、Android SDK（arm64-v8a，minSdk 26）：

```sh
go build ./...        # 桌面侧编译检查（界面逻辑与单元测试）
go test ./...
mygo build android    # 打包 Android APK（以 MyGo 当前版本命令为准）
```

应用元信息在 `mygo.json`（名称、包名、版本、权限）。

## 目录

```
main.go / view.go        应用状态机与全部界面
session.go               加密会话存储（令牌只存本机）
regeo.go / staticmap.go  高德逆地理与静态地图预览
place.go                 坐标系转换
internal/zeekr/          只读客户端边界（Go）
internal/phone/          Kotlin 宿主 + 内嵌 Python 客户端
art/                     应用图标
car.png                  静态车图（车模加载前垫底）
```

## 第三方与许可

- `internal/phone/kotlin/src/main/python/zeekr_ev/`：源自 RexzeLu/zeekr_ha，MIT，
  见目录内 `LICENSE.txt`。其中网关签名常量为上游公开代码的一部分。
- `assets/localviewer/three.js`：three.js，MIT，见 `LICENSE-three.txt`。
- 界面图标路径来自 [Lucide](https://lucide.dev/)（ISC）。
- 高德地图 SDK 与 Web 服务归高德所有，使用需遵守其服务条款。
- 本项目采用 [MIT 协议](LICENSE) 开源。
