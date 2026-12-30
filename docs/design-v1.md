# xshr 设计与实施方案

2026-12-29 · v1.0 设计定稿 · 待开发。此文件可独立交给实施模型，覆盖早期草案。本文中的命令、接口、测试与部署均为交付要求，尚未运行。

## 1. 先确定交付体验

在任意工作目录里，让 Agent 把一份已经审阅的报告发布出去。发布者只看见一个可复制链接和到期时间。接收方点开阅读，无须注册或输入密码。没有链接的人访问根目录、Space 或任意附件都看不到内容。发布端不依赖 Agent workspace 仓库。

项目、仓库、二进制和镜像统一使用 `xshr`，环境变量前缀为 `XSHR_`。分享域名为 `share.example.com`。

最短验收路径是用模板发布一份含图表的合成报告，浏览器打开完整链接，验证过滤和折叠，换一个无痕窗口验证裸链接与附件均不可读，再轮换密钥并验证旧会话失效。

```sh
xshr serve
xshr token generate
xshr doctor --space example
xshr template list --json
xshr template show report --json
xshr template example report > report.html
xshr publish --space example --template report --ttl 7d --json report.html
xshr publish --space example --template none ./app/
echo '# Hello' | xshr publish - --name hello.md --space personal
xshr publish --space personal ./notes.md
xshr list --space example --json
xshr info --space example ID
xshr update --space example ID ./report/ --ttl 3d
xshr rotate --space example ID
xshr delete --space example ID
xshr gc --dry-run
```

单文件入口为该文件。目录优先 index.html，其次 index.md，否则需 --entry 指定。CLI 支持 --json，成功结果包含 space、id、url、entry、expires_at、revision；仅创建和轮换返回含密钥 URL。单独的 list、update 不能找回明文密钥。Agent 只向请求方交付链接，避免把链接写进仓库、工单或公共日志。

示例链接 https://share.example.com/example/{id}/?key={secret} 。也可以直接给 /example/{id}/report.md?key=… 。同一份分享下的所有文件彼此可见，不能把内部原稿和对外摘要放进一个目录。不同受众使用不同分享。

## 2. 调研与选型

| 参考 | 可借鉴的做法 | 本项目取舍 |
|---|---|---|
| [Hushdrop](https://github.com/maxtechera/hushdrop) | CLI、Skill、整站目录、稳定地址更新 | 复用交互思路，采用单 VPS 和文档链接授权 |
| [Plik](https://github.com/root-gg/plik/blob/master/server/plikd.cfg) | 独立配置默认 TTL、上限与访问续期 | 固定过期时间，访问不续期，避免扫描器或预览机器人使内容一直保留 |
| [Go os.Root](https://go.dev/blog/osroot) | 在受限目录内打开文件 | 以当前版本的 files 为根，配合严格的文件名校验 |
| [MDN Cookie Path](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie) 和 [CSP sandbox](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/sandbox) | 路径只决定 Cookie 的发送范围；沙箱限制文档能力 | 每次请求做授权，脚本运行在受限沙箱中 |

适用边界为一台 Linux VPS、单进程、一个本地数据卷、低频发布。已有反代负责 TLS，Go 默认仅监听回环地址。Docker 单容器或直接运行二进制均可。默认无公网目录、无账号后台、无 Git 同步、无云存储。受公司约束的生产材料需先确认允许存放在个人境外 VPS，并做脱敏。没有授权时只用合成样例或已批准环境。

## 3. 仓库结构与依赖

```text
cmd/xshr/main.go         子命令分发、启动和信号处理
internal/cli/              参数、目录遍历、上传与 JSON 输出
internal/httpapi/          管理接口、浏览器入口、Cookie 和响应头
internal/share/            发布、更新、撤销、TTL 与访问规则
internal/share/index.go    进程内索引、快照查询与过期候选筛选
internal/store/            本地目录、元数据、原子提交、扫描与回收
internal/config/           YAML、环境变量、启动校验
internal/render/           Markdown、模板注册表、组件、嵌入资源
internal/render/assets/    样式、受信任脚本、许可证与示例
skills/publish/SKILL.md    Agent workspace 与其他 Agent 可调用的说明
deploy/                    Dockerfile、Compose、反代和环境示例
testdata/                  多文件报告、中文路径与异常样本
```

一个 Go module，一个可执行文件。CLI 通过 HTTP 调服务，只有 serve 直接操作数据。gc 命令调用管理员接口，避免两个进程同时改数据。测试与所在包同目录。各包按实际复杂度拆分，不预建多存储后端及通用框架。

目标 Go 1.25 或以上，部署时采用仍受维护的稳定版本及最新补丁。计划锁定以下四项主要直接依赖，提交 go.mod 和 go.sum。

| 依赖 | 使用范围 |
|---|---|
| [Chi v5](https://github.com/go-chi/chi) | internal/httpapi 内分组注册发布、管理和阅读路由。沿用 http.Handler 与 httptest。用 slog 记录脱敏信息，禁用原始 URI 日志 |
| [Cobra](https://github.com/spf13/cobra) | internal/cli 定义命令与参数，业务层不引用 Cobra。JSON 写 stdout，诊断写 stderr。首版不引入 Viper |
| [Goldmark](https://github.com/yuin/goldmark) | Markdown 和 GFM 表格，禁用原始 HTML 和不安全 URL |
| [go.yaml.in/yaml/v3](https://pkg.go.dev/go.yaml.in/yaml/v3) | 严格解析 YAML，未知字段或无效值报错 |

前端资源与 Go 依赖分别锁版本。用 go:embed 打包自有语义 CSS、原生 JS、Highlight.js、ECharts 和 Mermaid 浏览器构建产物。按声明加载，禁止运行时 CDN。提交许可证、版本、校验值和可重复生成步骤。模板片段白名单清洗需使用成熟解析组件，允许为此引入 x/net/html 等辅助依赖并记录理由。
### 运行时索引与恢复

每份分享的 meta.json 是持久化依据。服务维护一个由 sync.RWMutex 保护的 map[ShareKey]ShareMeta，键由 Space 和 ID 组成。索引保存元数据值快照，包括密钥摘要、凭证代次、版本、入口和绝对到期时间。索引不存文件正文、明文密钥或独立倒计时。单进程内无需 Redis、Valkey、SQLite 或第三方缓存库。

- 启动时先占用数据目录锁，再从磁盘构建新索引。核对 schema、目录身份、版本和入口。已过期项只作回收候选，损坏项隔离告警。根目录扫描失败时不进入就绪状态。完成重建后才接受流量。
- 访问时从索引取值，逐次校验授权和 expires_at，再打开文件。索引缺失直接拒绝，不从磁盘临时回填。列表和过期候选筛选从内存快照读取，过滤已过期项。扫描为 O(N)，单次查找平均 O(1)。
- 写操作先取得该分享的锁，完成磁盘提交后同步替换或移除索引项，再解锁并返回成功。读取在同一分享锁内完成鉴权与文件打开。固定按分享锁、索引锁顺序获取，索引锁只用于内存操作。GC 先释放快照读锁，再逐项取得分享锁复查。可采用固定数量的分片锁以避免随机 ID 导致锁表无限增长。
- 磁盘替换前失败保留原记录。若替换后持久化状态不明，立即将该项标记为不可读并告警，确认磁盘状态后再恢复。服务运行期间禁止绕过 API 手工变更数据，需要手工维护时先停服。

## 4. 存储与发布一致性

```text
data/                         权限 0700，专用卷
  .staging/{upload}/          未提交内容
  .trash/{random}/            已撤销，待物理删除
  spaces/example/{id}/
    meta.json                 唯一生效指针，不可通过读接口访问
    versions/{revision}/files/
      index.html
      report.md
      assets/chart.png
```

以下片段只展示结构。正式环境用完整随机 ID 和摘要。

```json
{
  "schema": 1, "space": "example", "id": "example",
  "revision": "v1", "entry": "index.html",
  "template": "report", "template_version": "1", "features": ["charts"],
  "key_sha256": "<digest>", "key_generation": 1,
  "created_at": "2026-12-29T03:00:00Z",
  "updated_at": "2026-12-29T03:00:00Z",
  "expires_at": "2027-01-05T03:00:00Z",
  "file_count": 3, "bytes": 48210
}
```

1. CLI 只遍历指定文件或专用输出目录，默认排除隐藏文件，拒绝软链、设备和凭据文件。先展示 --dry-run 清单。发布端通过流式 multipart 发送清单及逐个编号的文件，路径取自清单，避免依赖 multipart filename 保留目录。无需 ZIP 和临时解压。
2. 服务先验证发布凭证，再限制请求体、文件总量和数量。逐段校验 UTF-8 相对路径，拒绝绝对路径、空段、点段、反斜杠、控制字符、重复和文件目录冲突。URL 只解码一次，拒绝编码分隔符。写入专属暂存目录，核对清单、字节数与入口，失败清除暂存。
3. 新建时在同卷准备完整目录，再 rename 到最终位置。更新时先写新版本，再以同目录临时文件替换 meta.json。先同步文件与相关目录再确认成功。旧版本不提供外部 URL。异常重启以 meta 指向的版本为准，遗留目录进入回收。元数据损坏时拒绝访问，记录告警，禁止据此盲删。
4. 同一分享的提交、轮换、删除及 GC 用同一把进程内锁串行化。长上传在锁外完成，提交前复核授权、到期、存在性与 revision，冲突返回 409。读取在锁内打开文件，随后解锁并流式返回。已开始下载的数据无法追回。更新期间跨请求可能看到新旧资源混合，建议图片使用内容指纹文件名。需要整页快照时重新发布一份独立分享。
5. 删除时先将目录移入 .trash，立即停止新访问，后台再删除。数据卷仅本服务可写。不能把 data 作为反代静态目录。多进程误启动用数据目录独占锁拒绝。

## 5. 授权与阅读

管理接口按 Space 配置独立 Bearer 凭证，服务端配置保存摘要。发布端通过环境变量或权限 0600 的文件读取明文。全局 GC 仅管理员可调，默认仅开启自动清理。管理凭证和阅读凭证互不通用。 同一 Space 允许多枚带独立 ID 的 Token，均可管理该空间全部分享。Admin Token 仅用于全局 GC，不能替代阅读 Key。每份 Share Key 只读。三类凭证互不通用。

每次创建用 crypto/rand 生成 16 字节随机 ID 和独立 32 字节 key，Base64URL 无填充。服务只保存 key 的 SHA-256 摘要，常量时间比较。更新保留链接与到期时间，旧持有人也能看见更新内容。轮换增加 key_generation，旧链接与旧 Cookie 同时失效。丢失链接时轮换。忽略通过文件路径提供的任何身份信息。

- 首次浏览器 GET 校验 key，签发短期签名 Cookie，303 到去掉 key 的同一路径。签名覆盖 space、id、generation 和过期时间。Cookie 采用 host-only、HttpOnly、Secure、SameSite=Lax、Path 限定到该 Share，有效期取 30 分钟与剩余 TTL 的较小值。重定向地址复制给新读者无效，需转发最初完整链接。Cookie 到期后重新打开原链接。显式错误 key 不回退到已有 Cookie。
- 每个请求，包括图片、HEAD、Range 和原始 Markdown，都检查当前元数据与过期状态。Agent 可用阅读 Bearer 直接请求文件。匿名访问、无效链接和越权统一 404，禁止目录列表。仅返回 files 内的常规文件。根入口渲染 index.md 时保留原文 URL，单文件 Markdown 用服务模板阅读。嵌套入口按实际路径解析相对资源。
- 响应设置 Cache-Control: private, no-store、Referrer-Policy: no-referrer、nosniff 和 noindex。应用与反代均不记录查询串、Cookie、Authorization 或完整链接。禁用 CDN 缓存，限制失败请求速率，链接可能被聊天预览、浏览器历史或转发方保存。任何持有者都能读，不能验证真实身份。
- 所有可能作为文档打开的路径均走下节策略，禁止原始 HTML 绕过。未知类型、用户 SVG、脚本源码直接导航时按附件处理。通过阅读 Bearer 获取原始文件时也强制下载，禁止跨域读取。

### 5.1 模板与交互契约

| 参数 | 输入和预期结果 |
|---|---|
| default | Markdown 默认值或语义 HTML 片段，适合长文、表格和代码 |
| report | 结论、指标、证据、时间线和可折叠细节，适合故障分析 |
| dashboard | 响应式指标网格、筛选、排序、图表 |
| minimal | 精简排版，保留可读宽度、打印样式 |
| none | 独立 HTML 及本地资源，不注入模板 CSS，仍执行授权与沙箱策略 |

默认按入口推断，Markdown 用 default，完整 HTML 用 none，HTML 片段显式指定模板。Markdown 配 none 时返回纯文本。模板仅作用于入口，其他 HTML 始终按独立页面隔离。提供深浅主题、手机窄屏表格滚动、键盘操作和打印样式。模板版本包含 CSS、JS 和结构。发布时将选中版本的资源及渲染产物固化到版本目录下的独立 rendered/，按摘要硬链接同卷只读公共资源以减少重复。保留源文件，旧页面无需当前模板即可打开。更新未指定模板时沿用原模板名，记录实际渲染版本。保留路径 _xshr/ 仅映射该版本允许的生成文件，拒绝同名上传。

**Agent 写作示例**（合成数据）

```html
<header><h1>接口延迟排查</h1></header>
<section class="alert warning">延迟集中在连接等待阶段。</section>
<section class="metrics">
  <div class="metric"><span>P99</span><strong>320 ms</strong></div>
</section>
<details><summary>证据</summary><pre>样例请求等待 230 ms</pre></details>
<div class="chart" data-source="latency.json"></div>
```

组件约定包括 .alert、.badge、.metrics、.metric、.timeline、.card、.compare、.chart，以及 table[data-sortable] 和 input[data-filter]。每个模板的注册信息包含版本、支持的输入、组件属性、可选功能及可运行例子。CLI 的 list/show/example 均支持 --json，与渲染器共用注册表。Skill 按需读取 show，避免把组件文档塞入每次对话。

图表源只允许分享内的相对 JSON 文件，如 {"type":"line","labels":["10:00","10:01"],"values":[180,320]}。发布时校验类型、有限数值、等长数组及点数上限，转为安全转义的内嵌 JSON，客户端不请求数据接口。代码块按语言启用高亮；mermaid 围栏启用严格模式，禁用链接、HTML 标签和外部资源。解析失败保留可读代码或数据表。模板片段清除事件属性、任意脚本、内联样式和危险 URL，拒绝无法安全处理的输入并给出定位。只将受信任布局交给 html/template 编译，不执行用户输入中的 Go 模板表达式。

### 5.2 浏览器隔离与限制

为单 VPS 和单域名选用响应头 CSP sandbox。模板模式只允许运行内置脚本，独立模式支持自定义 JS。所有 HTML 响应包括直接访问的子页面都必须设置 sandbox allow-scripts，禁止 allow-same-origin、弹窗、表单和顶层导航权限。无脚本页面使用更严格 sandbox。禁止把管理 Token、浏览器阅读 Key 或 Cookie 注入页面。只有完成去密钥跳转后才能运行用户脚本。

- CSP 以 default-src 'none' 为起点，限制 base-uri、object-src、frame-ancestors、frame-src、worker-src、form-action、connect-src 为 'none'。模板只允许受信任构建脚本哈希，数据使用纯文本 DOM API。独立模式允许内联脚本及本 Share 路径下的经典 JS、CSS 和图片。按固定 HTTPS 公共来源和经校验的 Space/ID 构造资源前缀，禁止任意外域及资源重定向。内置脚本优先内嵌。禁用 CORS 通配和 null 来源授权。
- 首版支持离线式交互，如过滤、排序、图表和计算器。沙箱具有不透明来源，不能依赖 fetch、ES modules、浏览器持久存储或远程 API。独立应用使用相对路径、经典脚本与内嵌数据。多文件资源在真实浏览器中验证 Cookie、CSP、Content-Type 与嵌套相对路径。验证失败时将受影响资源在发布阶段打包内联，禁止以解除沙箱修复。
- 沙箱不能保证用户脚本不会主动泄露本页数据，例如通过页面导航。仅允许受信任发布者提交独立应用。Space 可通过 allow_scripts: false 关闭用户脚本，仍支持受控组件。跨分享读取、外部网络和直接访问原文件是上线前必测项。

## 6. 生命周期、接口和运维

| 项目 | 建议默认值及语义 |
|---|---|
| TTL | 默认 7d，范围 1m 至 30d，1d 固定为 24h，拒绝负值、零和溢出 |
| 永久 | 默认关闭，可按 Space 显式允许 permanent，expires_at 为 null |
| 起算 | 创建提交时按 UTC 起算，访问不续期。更新默认沿用原到期时间，显式 --ttl 从更新提交时间重新计算 |
| 失效 | now >= expires_at 时立即拒绝，过期不可更新或复活 |
| GC | 启动执行一次，随后用 time.Ticker 每 30 分钟运行，分批处理内存过期候选并独立检查磁盘残留，跳过进行中的任务，锁内复查后移入回收区 |
| 残留 | 无活动引用且超过 1 小时的暂存和旧版本清理，回收失败下轮重试，支持 dry-run |
| 容量 | 初始每份 100 MB（100000000 字节）、500 文件、路径深度 12，最多 2 个并行上传，空闲低于 1 GiB 时暂停写入，均可调 |

采用独立数据卷或文件系统配额限制总容量。达到上限时拒绝新上传，不自动淘汰未过期文档。服务停止期间无法物理删除，恢复后补扫。GC 不删除接收者已保存的副本或 VPS 快照。运行日志保留状态、耗时、字节数及清理结果，磁盘满和持续清理失败需要告警。

| HTTP 接口 | 语义 |
|---|---|
| POST /api/v1/spaces/{space}/shares | 创建，201 返回完整链接 |
| GET /api/v1/spaces/{space}/shares | 列出该空间元数据，排除密钥与摘要 |
| GET /api/v1/spaces/{space}/shares/{id} | info 返回单条元数据与 ETag |
| GET /api/v1/spaces/{space}/check | doctor 验证凭证、限制与模板版本，无写入 |
| PUT /api/v1/spaces/{space}/shares/{id} | 整目录替换，If-Match 指定当前 revision |
| POST /api/v1/spaces/{space}/shares/{id}/rotate | 换密钥并返回新链接 |
| DELETE /api/v1/spaces/{space}/shares/{id} | 撤销，成功 204 |
| POST /api/v1/gc | 管理员清理，支持 dry_run |
| GET 或 HEAD /{space}/{id}/{path} | 只读入口与附件，保留 api 等系统路径 |

服务固定配置 XSHR_PUBLIC_URL 生成链接，不使用客户端 Host。CLI 不向不同主机转发发布凭证，超时后先查列表，避免盲目重发造成重复分享。部署示例仅开放反代 443，容器非 root，数据卷持久挂载，服务端签名密钥与 Space 管理凭证独立配置，禁止提交真实 .env。

### 6.1 配置、凭证与调用约定

服务端示例（占位符须替换，实际密钥不入库）

```yaml
listen: "127.0.0.1:8080"
public_url: "https://share.example.com"
data_dir: "./data"
gc_interval: "30m"
max_upload_bytes: 100000000
cookie_secret_file: "/run/secrets/xshr-cookie"
admin_token_hash: "sha256:<digest>"
spaces:
  example:
    tokens:
      - {id: workstation, hash: "sha256:<digest-a>"}
      - {id: runner, hash: "sha256:<digest-b>"}
    default_ttl: "7d"
    max_ttl: "30d"
    allow_permanent: false
    allow_scripts: true
```

客户端 ~/.config/xshr/config.yaml（0600）

```yaml
server: "https://share.example.com"
default_space: example
spaces:
  example:
    token_env: EXAMPLE_XSHR_TOKEN
```

客户端优先级为显式参数、环境变量、配置文件、默认值。支持 --config、--server、--space、--json、--verbose，XSHR_SERVER、XSHR_SPACE、XSHR_TOKEN。客户端允许 token_env 或 token 二选一，缺少引用的环境变量时失败。更改服务器来源不得自动携带原配置凭证。非回环地址强制 HTTPS，管理请求拒绝重定向。xshr token generate 本地生成 32 字节安全随机值，输出一次明文和对应完整 SHA-256 十六进制摘要。轮换发布凭证时先新增摘要，重启验证后移除旧摘要再重启。独立签名密钥至少 32 随机字节，重启保持不变，轮换会使现有浏览器会话失效。

创建和更新使用 multipart/form-data，首项 manifest 不超过 1 MiB，其余项按清单编号。示例中正文为五字节 hello。严格校验缺项、额外项、重复项、实际大小与总字节上限，在反代留出受限的 multipart 开销。

```json
{"entry":"index.md","ttl":"7d","template":"default","files":[{"part":"f0","path":"index.md","size":5}]}
```

示例创建响应（URL 中密钥为占位符）

```json
{"space":"example","id":"example","revision":"v1","entry":"index.md","template":"default","url":"https://share.example.com/example/example/?key=REDACTED","expires_at":"2027-01-05T03:00:00Z"}
```

Space 名限小写字母、数字、短横线，1–32 字符，保留 api、healthz、readyz。版本号由服务端生成。更新缺少 If-Match 返回 428，版本不符按本项目冲突约定返回 409。CLI 默认通过 info 获取版本，支持 --revision 显式指定。列表按创建时间与 ID 倒序，默认 50 条，游标翻页。管理端错误统一返回 error.code、error.message、request_id，参数错误 400，认证失败 401，权限不足 403，不存在 404，超限 413，容量不足 507。只读端隐藏资源存在性。CLI 成功退出 0，失败非零，--json 模式 stdout 只输出一份 JSON。另提供 version、completion 和无敏感信息的 /healthz、/readyz。

### 6.2 Agent 与部署交付

Skill 先根据内容选择模板，检查专用产物目录并执行 --dry-run，在授权范围内发布。禁止默认上传项目根目录或原始生产日志。stdin 要求 --name，按相同大小限制处理。doctor 检查配置、TLS、Space 权限和模板兼容性。成功后给出完整链接、到期时间和 ID。更新时复用已有链接，禁止静默轮换。链接丢失时由发布者明确执行 rotate。

提供多阶段 Dockerfile、Compose、systemd 示例和反代示例。容器内监听 0.0.0.0:8080，主机只映射 127.0.0.1，挂载持久数据卷和只读配置，进程直跑时监听回环。配置读头、空闲及上传超时，SIGTERM 停止新请求并等待在途操作。发布前在临时数据卷运行 doctor 和合成报告，验证反代日志无 key。升级先备份配置和卷，记录镜像摘要与 schema 兼容性，失败回退镜像；格式不兼容时停止写入并恢复匹配快照，避免旧凭证意外恢复。

## 7. 测试与实施顺序

| 阶段 | 交付 | 必须通过的验收 |
|---|---|---|
| 1 领域与本地存储 | 配置、TTL、元数据、发布与更新、GC | 注入时钟测到期边界、永久、溢出；临时目录测重启、写失败、孤儿回收和损坏元数据 |
| 2 HTTP 与阅读 | 发布鉴权、文件访问、Cookie、Markdown | httptest 测跨 Space、跨 Share、裸附件、过期、轮换、撤销、路径穿越、无目录索引、Range 与缓存头 |
| 3 渲染与隔离 | 四个模板、none、组件、按需资源与版本固化 | 四套模板快照、危险属性过滤、图表与 Mermaid、无外网运行、A 页面无法读取 B、升级不破坏旧报告 |
| 4 CLI 与 Skill | 单文件、目录、列表、替换、撤销、JSON 输出 | 真进程发布合成报告，中文及空格路径、断流、超限、重名、缺入口、凭证脱敏等案例 |
| 5 部署与复核 | Docker、反代、操作手册、CI | 两个浏览器会话验证完整链接可读、裸链接不可读，检查图片相对路径、脚本隔离、日志、重启、磁盘满和过期回收 |

每阶段独立提交。CI 执行 gofmt 检查、go vet ./...、go test ./...、go test -race ./...。对路径解析、TTL 和上传清单加 fuzz 种子。并发测试覆盖读取与更新、GC 与更新、删除与未完成上传。通过故障注入验证任一提交点失败后旧内容仍可读或新版本完整可读，撤销后不会被延迟上传恢复。使用合成数据验证列表和 GC 行为，记录实测值再定规模阈值。

索引专项验收包括同 ID 跨 Space 隔离、过期但尚未 GC 时拒绝访问、重启后保留原到期时间、密钥轮换后旧 Cookie 失效、删除后重启无复活、损坏元数据不误删。用 1 万份合成记录测量启动耗时、堆内存、并发查找、列表和 GC 耗时。检查连续读取附件不重复解析 meta.json。以上均为待执行计划。

## 8. 实施交接与完成标准

1. 接到开发指令后，先查工作目录、AGENTS.md、Git 状态与 Go 工具链。此前 agent-share/ 仅有未提交的早期脚手架。确认没有用户新增文件和目录冲突后沿用并改名 xshr，更新旧模块名和 Go 版本。禁止覆盖已有工作。未给远端时先用本地 module xshr。
2. 将本稿放入 docs/design-v1.md，建立阶段清单。按第 7 节五个阶段提交，每阶段记录测试结果和偏差。首个阶段还应验证沙箱下本地图片、经典脚本和图表的最小样例，尽早发现浏览器限制。验证环境要求真正的 Go 编译器，检查 go version 的输出。
3. 最终交付包括代码、依赖锁、模板示例、Skill、配置样例、部署文件、README、测试与基准结果。用本地临时目录从空数据启动，跑通发布、阅读、更新、轮换、重启、撤销、到期、GC；保留脱敏验收记录。无法实测的项目明确标记，不能计为通过。
4. GitHub 由东东创建，获得目标地址及推送指令后再关联。部署到 VPS、修改 DNS、传输真实资料均不属于本轮设计任务。首版不含 Web 管理后台、用户系统、历史版本浏览、多节点、Redis、SQLite、对象存储、访问分析与 MCP Server。
