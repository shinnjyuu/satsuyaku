<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/readme-hero-dark.png">
    <img src="brand/readme-hero.png" alt="撮訳 Satsuyaku — 拍下，圈出，即译。" width="100%">
  </picture>
</p>

撮訳由自托管 Go 服务、Web 管理控制台和 MyGo 原生 Android 客户端组成。模型自动识别源语言，用户只需选择目标语言。客户端和 Web 界面支持简体中文、英语和日语，默认跟随系统或浏览器，也可独立切换。

*Self-hosted camera translation for Android. Circle text in a photo, translate it with DeepSeek, and browse your translation history by day.*

[Android 下载](https://github.com/shinnjyuu/satsuyaku/releases/latest) · [发布工作流](.github/workflows/release.yml) · [Apache-2.0](LICENSE)

## 自托管 / Deployment

在仓库根目录复制配置，**先填写数据库密码、管理员密码和签名密钥**，再启动服务。Docker 会编译控制台并嵌入 Go 程序，默认同时启动 MySQL 8.4。

```sh
cp .env.example .env
openssl rand -hex 32   # 将输出填入 .env 的 JWT_SECRET
# 编辑 .env
docker compose up -d
curl http://127.0.0.1:8080/api/health
```

| [.env](.env.example) 变量 | 用途 |
| --- | --- |
| `BIND_IP`、`PORT` | 默认发布到 `127.0.0.1:8080`。同机反向代理可直接访问。 |
| `LISTEN_ADDR` | 可选，覆盖 Go 进程的监听地址。容器内端口需与映射匹配。 |
| `MYSQL_PASSWORD`、`MYSQL_DSN` | Compose 要求填写 MYSQL_PASSWORD，默认自动生成连接串。数据保存在 `mysql-data` 卷。 |
| `ADMIN_USER`、`ADMIN_PASS` | Web 管理员凭据。另在控制台创建手机账号。 |
| `JWT_SECRET` | 持久保存随机签名密钥。留空时每次重启都会使已有会话失效。 |
| `DEEPSEEK_BASE_URL` | 默认 `https://api.deepseek.com`，模型为 `deepseek-flash`。API Key 在控制台填写。仅本机测试地址 `localhost` 和 `127.0.0.1` 可用 HTTP。 |
| `APP_VERSION` | 服务端显示的版本号，独立于 APK 版本。 |

**已有 MySQL**　预先创建 UTF-8 数据库，授权服务账号建表、修改表结构及读写。将 `MYSQL_DSN` 指向容器可访问的主机，例如 `satsuyaku:密码@tcp(db.example.net:3306)/satsuyaku?charset=utf8mb4&parseTime=true`。跳过内置 MySQL 启动服务。

```sh
docker compose up -d --build --no-deps satsuyaku
```

**已有 Nginx**　在同机已配置 HTTPS 的域名 `server` 块中代理根路径。以下配置同时转发控制台和 API，并关闭请求体缓冲，避免大图片写入 Nginx 临时文件。

```nginx
location / {
    client_max_body_size 20m;
    proxy_http_version 1.1;
    proxy_request_buffering off;
    proxy_read_timeout 90s;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_pass http://127.0.0.1:8080;
}
```

## 管理与使用 / Web Console & Android

1. 浏览器打开实例根地址进入门户首页，点击右上角进入 `/console` 管理控制台并使用管理员凭据登录。保存 DeepSeek API Key 并点击「测试连通」。
2. 在「用户」中创建账号。管理员重置密码后旧会话失效，删除账号时会一并删除其翻译记录。没有公开注册。
3. 安装 [arm64 APK](https://github.com/shinnjyuu/satsuyaku/releases/latest)（Android 8.0+）。将默认实例地址改为自己的 HTTPS 域名，用刚创建的账号连接。手机上的 `127.0.0.1` 指手机本身。
4. 拍照或从相册选图，支持双指捏合缩放（`1×`–`5×`）与双指平移、单指圈出或涂抹文字后点「譯」。可撤销、清空、在同一张照片上重新圈选，或复制译文。支持 14 种预设目标语言及自定义语言，当前选择置顶。记录按本地日期分组，点开即可复制或删除。
5. 下次启动直接进入相机。会话过期或账号被删除后，客户端会返回登录页。

服务端按直连 IP 限制登录失败次数，管理员和手机账号合计每分钟 10 次。使用反向代理时，同一代理地址后的用户共享额度。

**图片与隐私**　客户端在内存中将整张照片与选区外轮廓合成为长边不超过 1280 像素的 JPEG（质量 82）。圈外内容也会发送至实例及其配置的模型服务。撮訳服务端不保存图片，历史仅含文本、目标语言和时间等信息。移动端使用系统密钥存储保存令牌，无法使用时令牌仅保留在本次运行的内存中，桌面版直接使用偏好文件。

## 构建 / Build

需要 Node.js 22、Go 1.27.3 或兼容工具链、JDK 21、Android SDK 36、Build Tools 36.0.0 和 NDK 27.2.12479018。设置 `JAVA_HOME`、`ANDROID_HOME`，多版本 NDK 可用 `ANDROID_NDK_HOME` 指定。MyGo 固定为 `v1.0.0-beta.17`。

```sh
(cd web && npm ci && npm run build)
(cd server && go test ./...)
cd app
go vet ./...
go test -v ./...
go build ./...
go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17 build -platform android/arm64
```

产物位于 `app/dist/android/`。桌面运行 `go run .` 可用内置日文菜单或本地照片测试，翻译仍需真实实例。开发构建支持 `mygo-automation`，MyGo 正式构建会排除调试插件。本地和发布构建的启动器名称均为 `撮訳`，产物名前缀为 `satsuyaku`。

## 签名与应用内更新 / Releases

首次正式发布前，生成并备份一份长期使用的签名密钥。请勿提交密钥文件、密码或 Base64 内容。

```sh
keytool -genkeypair -keystore satsuyaku.jks -alias satsuyaku -keyalg RSA -keysize 3072 -validity 10000
base64 < satsuyaku.jks | tr -d '\n'   # 只将结果保存至 GitHub Secret
```

在 GitHub 仓库 **Settings → Secrets and variables → Actions** 中配置以下 Secrets。

| Secret | 值 |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | 签名文件的 Base64 |
| `MYGO_ANDROID_KEYSTORE_PASSWORD` | 密钥库密码 |
| `ANDROID_KEY_ALIAS` | 示例为 `satsuyaku` |
| `MYGO_ANDROID_KEY_PASSWORD` | 私钥密码，与密钥库密码相同时可留空 |

推送递增的版本标签（如 `v0.1.0`），或在 Actions 手动指定已有标签。工作流测试两端，将标签版本写入 APK 和 Go 的 `main.Version`，再发布 `satsuyaku-<tag>-android-arm64.apk` 与 `SHA256SUMS`。缺少签名文件、密钥库密码或别名时工作流会停止。

「设置 → 检查更新」查询 `shinnjyuu/satsuyaku` 最新正式 Release。仅下载匹配 satsuyaku 的 arm64 或通用 APK，优先选择 arm64，存在校验清单时会验证 SHA-256。首次安装更新需允许此应用安装未知来源的应用，返回后由 Android 提示确认。**保留包名 `site.shenshou.satsuyaku` 和原签名密钥，并递增版本号**，才能持续覆盖更新并保留本地配置。自建分支发布时请同步修改 [更新仓库](app/update.go)。
