# apicat

[English](README.md) | 简体中文

**Agent 时代的 API 文档基础设施。**

AI Agent 正在成为代码的主要编写者——同时也是主要消费者。当 Agent 对接一个 API 时，它需要结构化、机器可读的文档。而现有 API 文档工具全部为人设计（漂亮的 UI、"Try it" 按钮），spec 反倒成了附属品。

apicat 把这个关系倒过来：

> **OpenAPI spec 是一等公民，HTML 渲染只是它的一个视图。**

Agent 读原始 spec，人读同一份源渲染出的干净 HTML——因为源只有一份，两边永远一致。

## 特性

- **界面语言** — 支持简体中文与英文，默认跟随浏览器语言，可在侧栏手动切换并保存偏好。仅翻译界面文案，API 术语、Schema 类型、文档内容及请求响应数据保持原样。
- **一条命令，零配置** — 指向包含 OpenAPI spec 的目录，即刻获得可浏览的文档
- **多文件 spec** — 跨文件 `$ref` 开箱即用（OpenAPI 3.0 / 3.1）
- **单个二进制** — Go 编译，React 构建产物全部内嵌；运行时无需 Node 或 Python
- **React 工作台** — React + TypeScript + Vite + shadcn/ui + Tailwind CSS，后端使用 Echo v5；包含概览、接口文档、公共组件、环境管理和 HTTP 调试
- **公共定义** — 从侧栏或 `/components` 独立查看 Schema、参数、请求体、响应及其他 `components` 定义
- **接口直达链接** — 使用 `/endpoints/{operationId}`；缺失、重复或不适合 URL 路径的 ID 使用稳定生成的备用 ID，不兼容旧查询参数或锚点链接。
- **搜索** — 按 method、path、summary、operationId、description 过滤接口，也可按分类、名称、说明查找公共定义
- **可折叠导航** — 接口 tag 和公共定义分类默认收起；搜索时展开匹配分类，清空搜索后恢复原状态
- **浅色 / 深色主题** — 默认跟随系统，可手动切换
- **热重载** — `-watch` 在 spec 文件变更时自动重载；改坏了会保留上一个可用版本
- **Lint 提示** — 缺失的 summary、description、operationId、错误响应会在总览页汇总计数，并在出现处以内联标记提示

## 安装

```bash
go install github.com/apicat/apicat/v3/cmd/apicat-cli@latest
```

或从源码构建（Go 1.25+、Node 24+ / npm）：

```bash
git clone https://github.com/apicat/apicat.git
cd apicat
npm --prefix web ci
npm --prefix web run build
go build -o apicat-cli ./cmd/apicat-cli
```

## 使用

apicat 是项目制的：默认情况下，spec 集中存放在 `~/.apicat/projects/` 下，每个项目一个目录，目录名由项目绝对路径编码而来——`[A-Za-z0-9_-]` 之外的字符全部替换为 `-`（如 `/Users/alice/dev/shop` → `-Users-alice-dev-shop`）。在项目根目录直接运行即可自动定位：

```bash
cd path/to/your-project
apicat-cli
```

要配置项目的 spec 目录，在项目根目录创建 `.apicat/setting.json`：

```json
{
  "spec_dir": "docs/api"
}
```

支持相对路径和绝对路径，相对路径以项目根目录为基准。在该根目录运行 `apicat-cli`、`apicat-cli -watch` 或 `apicat-cli check` 即可使用配置。优先读取 `<当前项目>/.apicat/setting.json`，只有该文件不存在时，才读取 `~/.apicat/projects/<项目路径编码>/setting.json`。两处配置中的相对路径都以当前项目根目录为基准，不会向上查找。路径按字面值解析，不展开 `~` 或环境变量。

两处配置文件都不存在，或选中配置中的 `spec_dir` 未设置、为空字符串、仅含空白时，仍使用原来的 `~/.apicat/projects/<编码路径>/` 默认目录。本地配置一旦存在就完整覆盖兜底配置。JSON 格式错误、未知字段、字段类型错误或无法读取配置时会报错，不会继续尝试其他配置。配置只选择目录，不会创建目录或迁移已有文档。修改配置后需重启 CLI；`-watch` 只重载 spec。

显式指定目录的优先级最高，会跳过配置读取：

```bash
apicat-cli path/to/spec-dir
```

无论哪种方式，spec 目录中需包含 `openapi.yaml`、`openapi.yml` 或 `openapi.json` 入口文件，被引用的文件相对它解析。然后打开 http://127.0.0.1:20317。

参数：

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `-port` | `20317` | 监听端口 |
| `-host` | `127.0.0.1` | 绑定地址 |
| `-watch` | 关闭 | spec 文件变更时自动重载 |

## 本地工作台

- **环境管理**（`/environments`）：创建开发、测试、生产环境，配置基础地址及变量。公共变量适用于所有环境，同名且启用的环境变量覆盖公共变量。在地址、参数值、请求头或请求体中使用 `{{变量名}}`。变量按字面值替换，不执行脚本。
- **HTTP 调试**：选择接口并打开“接口调试”，修改路径参数、查询参数、请求头、认证和原始请求体后发送。请求由 Go 发出，目标 API 无需为浏览器配置 CORS。支持 HTTP(S)、Bearer 请求头、JSON/文本/URL 编码表单、取消请求、超时设置以及响应头和正文查看，二进制响应以 Base64 展示。不自动重定向或主动重试，不共享 Cookie jar；响应上限为 2 MiB，超限时明确标记截断。
- **参数处理**：继承路径级参数及接口/路径级服务器地址。常用查询数组和对象支持 form、spaceDelimited、pipeDelimited 和浅层 deepObject。复杂路径编码和 multipart 文件上传暂不自动处理，遇到不支持的情况会提示；可将已编码参数直接填写到地址中。目前提供交互调试，不是带断言的自动化测试运行器。
- **数据保存**：环境数据保存在 `<spec目录>/.apicat/workspace.json`，使用仅当前用户可读写的文件权限、原子替换，并检测同一个运行中工作台的保存版本冲突。“隐藏值”仅遮罩界面，不加密文件；含密钥时应排除在版本控制之外。请求草稿和响应仅保留在页面内存中，不持久化为历史记录。
- **本地访问**：API 校验 Host/Origin，配置写入和请求执行要求会话令牌。默认仍监听 `127.0.0.1`；当前是本地工作台，不是带多用户认证的服务端。

### 前端开发

先运行 `go run ./cmd/apicat-cli -watch /path/to/spec-dir`，再运行 `npm --prefix web run dev`。Vite 提供开发界面，并将 `/api` 代理到 `127.0.0.1:20317`；后端使用其他端口时修改 `web/vite.config.ts` 的代理配置。

`npm --prefix web run build` 执行 TypeScript 检查并生成 `web/dist`，随后重新编译 Go 才会嵌入新资源。构建产物提交到仓库，因此 `go install` 和仅使用 Go 的构建方式仍然可用；修改前端源码时必须同步生成构建产物。`make build` 会安装锁定的前端依赖、构建资源并编译 CLI。使用 `npm --prefix web test` 和 `go test ./...` 运行回归测试。Spec watch 会更新浏览器中的文档并保留请求草稿；加载失败时保留上一份正常文档。

## 检查文档

无需启动网页服务即可检查 spec：

```bash
apicat-cli check                         # 当前项目的 spec 目录
apicat-cli check /path/to/spec-dir       # 显式指定目录
apicat-cli check -json                   # 供 AI 和 CI 使用的结构化输出
apicat-cli check -json /path/to/spec-dir
```

参数放在目录之前。若目录恰好名为 `check`，仍可用 `apicat-cli ./check` 启动预览。

命令加载文档、解析引用，并执行与页面相同的六项文档质量检查。一个接口即使有多个 tag，也只检查一次。报告包含文档级和接口级提示；字段描述缺失按接口汇总数量。

退出码：**0** = 加载成功且无质量提示；**1** = 存在质量提示；**2** = 加载、参数或输出错误。`-json` 在 stdout 输出一个 JSON 对象，包含 `status`（`ok`、`hints` 或 `error`）、`spec_dir`、`errors`、`lint_total` 和 `hints`（`method`、`path`、`message`，文档级提示省略 method/path）。参数错误和解析器诊断写入 stderr。加载失败时 lint 未执行，不能将零计数视为通过，应先检查 `status` 和 `errors`。

这是加载和文档质量检查，不是完整的 OpenAPI 规范校验：不检查 operationId 唯一性、与实现的一致性、未使用的 schema 或超过渲染深度的字段。AI 创建或调整文档后应执行此命令，修复范围内的问题并再次检查，再报告完成情况。

## Agent Skill

[`skills/apicat-spec/`](skills/apicat-spec/SKILL.md) 是一个 [Agent Skill](https://code.claude.com/docs/en/skills)，教会 coding agent 按 apicat 的方式编写 OpenAPI spec——存放到 apicat 的项目目录、渲染出来零 lint 提示。在你的项目中使用：

```bash
mkdir -p .claude/skills
cp -r skills/apicat-spec .claude/skills/
```

之后让 agent 创建或更新 API spec，它会自动遵循这些约定：spec 的存放位置（从本地或兜底 `setting.json` 读取 `spec_dir`，未设置时使用 `~/.apicat/projects/<编码路径>/`）、入口文件命名、多文件 `$ref` 组织、必填的 description、错误响应、example 等。Skill 文件是纯 Markdown，其他支持技能/指令文件的工具同样可用。

如果你明确指定文档存放在当前项目内的某个目录，skill 会配套创建或更新 `.apicat/setting.json`，让它指向该目录，除非你明确要求不保存这项配置。未指定目录时优先遵循已有配置；使用 apicat 默认目录时，无需为了补全配置而创建 setting 文件。

## Cloud 文档托管

`apicat-server` 在浏览器提供只读文档。可以在个人工作区或团队中创建项目，通过 CLI 发布，再分享项目或接口链接。运行需要 PostgreSQL 数据库和已创建的私有 S3 兼容 bucket。

| 服务端环境变量 | 用途 |
|---|---|
| `APICAT_DATABASE_URL` | PostgreSQL 连接串，账号需要在应用数据库里建表的权限 |
| `APICAT_S3_BUCKET`、`APICAT_S3_ACCESS_KEY`、`APICAT_S3_SECRET_KEY` | 文档 bucket 及读写凭据 |
| `APICAT_S3_ENDPOINT`、`APICAT_S3_REGION` | 自建 S3 服务地址和区域。区域默认 `us-east-1` |
| `APICAT_OPEN_REGISTRATION` | 设为 `true` 允许注册，默认关闭。首次部署时开启以创建账号 |
| `APICAT_LISTEN`、`APICAT_COOKIE_SECURE` | 默认监听 `127.0.0.1:20318` 并使用安全 Cookie。仅在本机 HTTP 开发时将 Cookie 选项设为 `false` |

本地开发时，将仓库根目录的 [`.env.example`](.env.example) 复制为 `.env`，按需修改数据库和对象存储配置。示例配置开启了公开注册，并允许在本机通过 HTTP 使用 Cookie。Git 会忽略根目录的 `.env`。

在仓库根目录运行 `go run ./cmd/apicat-server`。服务端启动时会读取当前工作目录下的 `.env`，已有环境变量优先。修改文件后需重启服务端。直接使用环境变量时可省略此文件。

在浏览器注册并登录，在「我的项目」中点击「创建项目」，选择个人或团队工作区。在项目页右上角点击「…」→「连接与分享」，可以复制项目链接、绑定命令及已发布文档的 Agent 读取命令。在本地项目根目录执行以下命令。

```bash
apicat-cli login http://127.0.0.1:20318 you@example.com
apicat-cli bind http://127.0.0.1:20318/projects/<项目ID>
apicat-cli publish
```

也可以在 CLI 登录后直接创建并绑定私有项目。只有个人工作区时自动使用个人工作区；如果还加入了团队，终端会列出工作区供选择。下面的命令会把本地配置的文档发布为第 1 版。

```bash
apicat-cli create orders --publish
```

省略 `--publish` 即可只创建和绑定。要指定本次发布的文档目录，可用 `apicat-cli create orders --publish ./spec`。默认使用最近一次成功登录的实例，也可以用 `--server <实例地址>` 选择已登录的实例。旧版 CLI 保存的登录可以直接配合 `--server` 使用。本地已有绑定时，创建会在请求云端前停止。首次发布失败会保留绑定，修正问题后运行 `apicat-cli publish` 重试；如果先前指定了目录，重试时使用同一目录。

`publish [spec-directory]` 收集入口和相对引用的 YAML/JSON 文档，上限为 512 个文件、源文件合计 8 MiB。两端均校验，发布成功后在项目页刷新查看。绑定保存在项目级 `.apicat/setting.json`，登录和修订信息保存在用户目录的 `.apicat/cloud/`。密码可用 `login <服务地址> <邮箱> --password-stdin` 从标准输入读取。远端实例使用 HTTPS。

### 修改密码

登录后，点击右上角头像 →「修改密码」。输入当前密码，再输入两次新密码，点击「保存密码」。新密码须与当前密码不同，至少 10 个字符，最多 72 个 UTF-8 字节。

修改成功后，当前浏览器保持登录，其他浏览器和 CLI 需要重新登录。在本地运行 `apicat-cli login <服务地址> <邮箱>`，使用新密码登录即可继续操作，已有项目无需重新绑定。

### 公开和私有项目

新建项目默认私有，已有项目升级后也保持私有。项目负责人可以在创建时选择「公开项目」，也可以在项目页点击「…」→「项目可见性」，查看当前状态并确认切换。公开后，任何拿到项目链接的人都能免登录浏览最新版的接口和 Schema。只有项目成员能看版本历史。

从项目页的「…」→「连接与分享」复制「原始 OpenAPI 文档」链接交给 Agent，即可直接读取最新版和相对 `$ref` 引用的文件。固定入口是 `/api/cloud/projects/<项目ID>/raw/openapi`，发布新版后仍使用同一地址。切回私有后，这些链接的后续请求立即按私有项目权限校验。使用 `apicat-cli read` 仍需要先登录对应实例。

### 拉取和合并文档

在已绑定的项目里执行 `apicat-cli pull`，可以把云端最新版的入口文档和引用文件拉到本地。只读成员也能拉取。若发布时使用了显式目录（例如 `apicat-cli publish ./spec`），拉取和确认时也使用同一目录。依赖项目通过 `apicat-cli read` 在线查看。

首次拉取到空目录会创建文件。已有本地文档时，CLI 保留同路径下内容不同的文件，列出需要核对的冲突。之后拉取会比较上次同步的版本、本地修改和云端新版，自动合并互不重叠的行。双方修改了同一处、一方删除另一方改过的文件，或文件过大无法自动比较时，由你或 Agent 决定保留什么。

```bash
apicat-cli pull
# 如有冲突，按 CLI 输出的路径比较 base/ 和 remote/，在本地文档目录完成合并
apicat-cli pull --continue
apicat-cli publish
```

只有 CLI 提示需要确认时才运行 `pull --continue`。它会校验合并结果，并记录本次拉取的修订号。例如从第 4 版拉到第 5 版，下一次发布会要求云端仍为第 5 版。如果此时已有第 6 版，先再次拉取。每次发布仍由云端核对版本和发布权限。

### 团队工作区

登录后打开「我的团队」，创建团队。在团队页依次点击「管理团队成员」和「邀请成员」，输入邮箱并把邀请链接交给对方。链接 7 天内有效，同一个邮箱重新生成链接会替换旧链接，负责人也可以撤销待接受的邀请。关闭注册的实例允许受邀者用匹配的邮箱注册。

团队成员可以在团队页创建项目，并成为该项目的负责人。普通成员能浏览团队的公开项目，访问其他私有项目需要单独的项目邀请，加入项目时默认只读。团队负责人还能在「团队其他项目」查看未参与项目的最新版；版本历史和发布仍按项目成员权限控制。

打开已有项目，点击「…」→「转移项目」，选择已加入的目标团队并确认。个人项目由本人转出，团队项目由原团队负责人转出。项目负责人也须已加入目标团队，且目标团队不能有同名项目。转移后，项目负责人、成员、邀请、可见性、历史版本、文档链接和 CLI 绑定都保留。团队负责人的查看和移交权限随项目归属转到新团队。

在团队页，团队负责人可以点任一项目旁的「移交负责人」，选择一位已加入团队的成员。新负责人可以发布文档、管理项目成员和可见性。原负责人保留发布权限，新负责人可按需调整。原有文档链接、CLI 绑定和历史版本继续有效。

团队负责人可在「管理团队成员」中点「移出团队」并确认。移除后，该成员失去本团队私有项目的访问权，以及本团队各项目的历史查看、发布和管理权限。此前发给他的团队及团队项目邀请同时失效。他负责的团队项目由团队负责人接管，也可以在移除前先移交给其他成员。公开项目的最新版仍可按访客身份阅读。以后重新加入团队时，项目权限需重新授予。

在本地项目根目录运行以下命令，可以直接在指定团队创建并绑定项目，随后发布第 1 版。

```bash
apicat-cli create orders --team "Commerce" --publish
```

`--team` 接受完整团队名称或 ID。名称区分大小写，遇到重名时 CLI 会列出候选 ID。团队页地址 `/teams/<团队ID>` 也包含 ID。用 `--personal` 可以直接指定个人工作区。脚本遇到多个工作区时必须显式指定其中一个。已有云端项目可继续用项目页的 `apicat-cli bind` 命令绑定。

### 成员与依赖文档

项目负责人在项目页点击「…」→「管理成员」→「邀请成员」，输入对方邮箱，复制邀请链接交给对方。对方用匹配的邮箱登录或注册后接受邀请，即可只读访问。关闭公开注册的实例也允许受邀邮箱通过有效链接注册。邀请有效期 7 天，重新生成或撤销后旧链接失效。负责人可授予或撤销发布权限、移除成员。移除后该账号的网页与 CLI 请求都会重新检查访问权限。

在使用这些 API 的项目根目录运行：

```bash
apicat-cli deps add orders https://docs.example.com/projects/<项目ID>
apicat-cli docs
apicat-cli read orders
apicat-cli read orders createOrder
```

依赖短名保存在项目级 `.apicat/setting.json` 的 `dependencies` 中，可随 Git 共享。纯前端项目也可以只配置依赖。每个人需要登录对应实例，CLI 在线输出 JSON。`read orders` 列出接口，读取详情时使用列表中的 `routeId`，也可直接复制网页上的 `apicat-cli read <接口链接>`。详情包含原始操作定义、继承的参数及其引用；引用键相对于快照根目录，每个定义中的相对路径按该文件所在目录解析。绑定项目可用 `read self` 读取。`publish` 仍只发布绑定项目。

### 版本历史与恢复

在项目页点击「…」→「版本历史」，可以按时间倒序查看每次发布的版本号、发布者和时间。点击版本号即可阅读当时的接口和 Schema。历史文档中的导航和可分享的网址都固定在该版本。只读成员也能查看历史。

具有发布权限的成员可在历史记录中选择「恢复此版」。例如，当前为第 8 版时恢复第 5 版，会生成第 9 版，标注「恢复自第 5 版」。所有历史记录继续保留。如果确认期间有人发布了新版，页面会刷新历史，需要再次确认。恢复成功后，项目首页、`apicat-cli read` 和下一次 `apicat-cli pull` 均读取新发布的版本。

## 路线图

- **Agent 原生访问** — API 发现与搜索、MCP Server（原生对接 Claude Code / Cursor 等）

## 关于 v3 重写

v3 是彻底的重写。此前的 2.x 代码保留在 [`old`](https://github.com/apicat/apicat/tree/old) 分支，2.x 的各个发布版本仍可在 [tags](https://github.com/apicat/apicat/tags) 中获取。

## 许可证

[AGPL-3.0](LICENSE)
