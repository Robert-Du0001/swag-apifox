# swag-apifox

一个**独立的命令行应用**：读取 [swag v2](https://github.com/swaggo/swag/tree/v2) 生成的 OpenAPI 3.1 文档，按扩展规则做二次处理，产出可直接导入 [Apifox](https://apifox.com/) 的 YAML。

它位于 `Go 源码 → swag → swag-apifox → Apifox` 这条链路的中间，不绑定任何业务项目，也不改动 swag 本身的行为。
真正把产物推到 Apifox 的那一步，由仓库自带的 [配套 Skill](#配套-skill同步到-apifox) 完成。

## 目录

- [解决什么问题](#解决什么问题)
- [特性](#特性)
- [运行环境要求](#运行环境要求)
- [安装](#安装)
- [快速开始](#快速开始)
- [配套 Skill：同步到 Apifox](#配套-skill同步到-apifox)
- [命令与参数](#命令与参数)
- [做了哪些转换](#做了哪些转换)
- [扩展新的 Apifox 字段](#扩展新的-apifox-字段)
- [测试](#测试)
- [已知边界](#已知边界)
- [发版](#发版)

---

## 解决什么问题

swag v2 生成的 OpenAPI 3.1 里，有四处信息 Apifox 用不上：

| swag 的输出 | 问题 | 本工具生成 |
| --- | --- | --- |
| `x-nullable: true` | Apifox 更认 `type: 'null'`，`any` 字段被当成普通类型 | 保留描述性键 + `type: 'null'` |
| `enum` + `x-enum-varnames` + `x-enum-comments` | 枚举项的中文说明在 Apifox 里不显示 | `x-apifox-enum`（`value` / `name` / `description`） |
| `x-example` | swag 丢弃数组的 `example()`，只能靠参数扩展带出示例 | 改名成 `example`，`[a,b]` 展开成 YAML 列表 |
| Go 字段的 `title:"..."` | swag v2 的 OpenAPI 3.1 解析器不读这个 tag | 从源码读取并写回 schema 属性的 `title:` |

枚举值只认 swag 生成的 `enum` 字段（来自 DTO tag 的 `enums`），不从描述文字推断；中文标签按 swag v2 官方的 `* value - 描述` 注释行读取，也支持 `x-enum-comments` 和 `$ref` 指向的 schema。

## 特性

- Go 编写，可 `go install` 安装；[cobra](https://github.com/spf13/cobra) 管理命令与参数
- 两个子命令：`build` 一键调用 swag 并后处理，`process` 只后处理已有文档（支持 stdin / stdout）
- **纯文本行级编辑，不反序列化 YAML**：swag 的缩进、键顺序、引号风格原样保留
- 幂等：对已处理的文档重复运行，结果逐字节不变
- **实时透传 swag 输出并着色**（进度青 / 提示黄 / 错误红），解析大项目时不会像卡死；`--color` 可控制，`NO_COLOR` / 重定向自动关色
- 转换规则拆成可插拔的 transformer，后续增加更多 `x-apifox-*` 字段只需加一个实现
- 仓库自带配套 Skill：一条命令完成「生成 → 导入 Apifox → 刷新模型与接口元数据」

---

## 运行环境要求

> **`build` 依赖外部的 `swag` 可执行文件，必须事先安装并保证能被调用。本工具不内置、也不会自动下载 swag。**

| 依赖 | 版本 / 要求 | 何时需要 |
| --- | --- | --- |
| `swag`（[swaggo/swag v2](https://github.com/swaggo/swag/tree/v2)） | v2.0.0+，必须支持 `--v3.1` 与 `--ot yaml` | 执行 `build` 且未加 `--skip-swag` 时 |
| Go | 1.25+ | 仅从源码 `go install ./...` / `go build` 时；使用已编译二进制不需要 |
| 目标项目的源码与依赖 | 能被 swag 正常解析（`main.go` / `.swaggo`） | `build` 会在 `--root` 目录内执行 swag |

安装 swag：

```sh
go install github.com/swaggo/swag/v2/cmd/swag@latest
swag --version        # 应输出 v2.0.0 一类的 v2 版本
```

注意：

- **必须是 v2**。v1 的路径是 `github.com/swaggo/swag/cmd/swag`（没有 `/v2/`），产出 Swagger 2.0 且不支持 `--v3.1`，本工具无法处理其产物。
- 把 `$(go env GOPATH)/bin`（Windows 为 `%GOPATH%\bin`）加入 `PATH`；也可以用 `--swag /绝对路径/swag` 显式指定可执行文件，CI 里推荐这么做。
- swag 找不到或执行失败时，`build` 会以非零码退出（例如 `swag init: exec: "swag": executable file not found in %PATH%`）。
- **不需要 swag 的两种用法**：`process`（只吃已有 YAML 或 stdin）、`build --skip-swag`（复用项目里已有的 `docs/swagger.yaml` / `docs/openapi.yaml`）。纯后处理场景可以完全不装 swag。
- swag 的日志会实时透传并着色（见「输出与颜色」）；它会往 stderr 写常量求值一类的警告但退出码为 0，工具只按退出码判定成败。

## 安装

```sh
# 公网仓库（推送并打 tag 之后）
go install github.com/Robert-Du0001/swag-apifox@latest

# 本地仓库
git clone https://github.com/Robert-Du0001/swag-apifox.git
cd swag-apifox
go install ./...          # 装到 $(go env GOPATH)/bin/swag-apifox[.exe]
```

也可以只构建二进制。**推荐用 `build.sh`，它显式把 git tag 写进版本号**（在 CI 只做 shallow clone、或从源码包构建等没有完整 git 历史的场景也能生效）：

```sh
bash ./build.sh                      # -> ./swag-apifox[.exe]，版本取自 git describe --tags
bash ./build.sh bin/swag-apifox.exe  # 自定义输出路径
```

不跑脚本时也可以手动注入（PowerShell 里 `$(...)` 同样可用）：

```sh
go build -ldflags "-X github.com/Robert-Du0001/swag-apifox/cmd.Version=$(git describe --tags --always --dirty)" -o swag-apifox.exe .
```

`--version` / `-v` 的版本号按以下优先级解析，源码里不再硬编码版本号，发版无需改 Go 代码：

| 优先级 | 来源 | 典型结果 |
| --- | --- | --- |
| 1 | 构建时 `-ldflags -X ...cmd.Version=...`（`bash ./build.sh` 用 `git describe --tags --always --dirty`） | `v1.0.1`、`v1.0.1-2-gabcdef-dirty` |
| 2 | Go 工具链写入二进制的模块版本：`go install <module>@vX.Y.Z` 是 tag 本身；在完整 git 仓库里直接 `go build` / `go install ./...` 也会按最近 tag 自动推导 | `v1.0.1`、`v1.0.1+dirty` |
| 3 | 无 git 仓库 / 无 tag / `-buildvcs=false` 时回退 | `dev` |

> `go install <module>@latest` 要求仓库已推送到 GitHub 并打了语义化 tag（如 `v1.0.1`）；未发版前请用 `go install ./...`。第 2 条的自动推导依赖本地存在 `.git` 与 tag，发布流水线里建议统一走 `bash ./build.sh` 或 `go install <module>@<tag>`。

## 快速开始

先确认 `swag --version` 可用（见「运行环境要求」），然后在目标项目根目录执行：

```sh
# 一键：跑 swag init → 后处理 → 写 docs/openapi.yaml
swag-apifox build

# 或显式指定目标项目根
swag-apifox build --root <目标项目根>

# 需要给 swag 加参数时，用 -- 原样穿透（见「swag 参数穿透」）
swag-apifox build -- "--parseDependency --parseDepth 1"

# 只做后处理（不调用 swag），适合 CI / 管道
swag-apifox process -i docs/swagger.yaml -o docs/openapi.yaml
cat docs/swagger.yaml | swag-apifox process -i - > docs/openapi.yaml
```

`build` 会把 swag 的原始输出写进系统临时目录，`docs/swagger.yaml` 不会成为交付物；成功后默认删除它（`--keep-swagger` 可保留）。swag 在**项目根**执行，这样 `.swaggo` 里的类型映射与 `main.go` 的通用注解才能生效。

## 配套 Skill：同步到 Apifox

本工具只负责**生成**文档。把 `docs/openapi.yaml` 推到 Apifox 的那一步，由仓库自带的
`skills/swag-apifox-sync/` 完成，两者拼成完整链路：

```text
Go 源码（@Param / DTO 注解）
   │  swag init --v3.1 --ot yaml
   ▼
swag-apifox（本工具，纯文本行级后处理）
   │  docs/openapi.yaml
   ▼
swag-apifox-sync skill（Node.js 脚本，只用内置模块）
   │  生成 → 校验 sha256 → 导入 → 刷新模型/接口元数据
   ▼
Apifox 项目
```

**安装**：把技能目录整个复制到 WorkBuddy 的技能目录，重启会话后生效。

```sh
# macOS / Linux
cp -r skills/swag-apifox-sync ~/.workbuddy/skills/

# Windows PowerShell
Copy-Item -Recurse -Force skills\swag-apifox-sync "$env:USERPROFILE\.workbuddy\skills\"
```

只想给某个项目的成员共享时，改为放到该项目的 `.workbuddy/skills/` 下，作为项目级技能。

**前置条件**：Node.js 18+、已通过 `apifox auth login --with-token <令牌>` 登录、知道目标项目 ID。
项目 ID **必须显式传入**（脚本不内置默认值，避免误传到别的项目）：

```sh
node ~/.workbuddy/skills/swag-apifox-sync/scripts/pipeline.mjs --project <项目 ID>
# 等价写法：APIFOX_PROJECT_ID=<项目 ID> node ~/.workbuddy/skills/swag-apifox-sync/scripts/pipeline.mjs
```

在 Windows PowerShell 里把 `~` 换成 `$env:USERPROFILE`；也可以直接给 `pipeline.mjs` 传绝对路径。

脚本会重新跑一遍 `swag-apifox build`，记下 yaml 的 sha256 后才开始导入；同步阶段只读 yaml，
任何手工修改或格式化都会导致中止。除了导入，它还会：

- 刷新数据模型的字段差异（最小改动，不删字段）；
- 刷新接口名称、说明、响应说明和参数定义——`import-data` 对已存在接口只会忽略，靠这一步补齐；
- 比对已有参数的 `type` / `description` / 枚举 / `schema.example`，包括上面 `x-example` 转出的数组示例。

完整用法、参数表与排错记录见 `skills/swag-apifox-sync/SKILL.md`。

## 命令与参数

| 命令        | 说明                    |
| --------- | --------------------- |
| `build`   | 一键：调用 swag → 后处理 → 输出 |
| `process` | 只后处理一个已有文档（文件或 stdin） |

| 参数                      | 默认                                              | 说明                                                                  |
| ----------------------- | ----------------------------------------------- | ------------------------------------------------------------------- |
| `--root`                | 从 cwd 向上找 `main.go` / `.swaggo`                 | 目标项目根；swag 在此目录执行                                                   |
| `-o, --out`             | build: `docs/openapi.yaml`；process: `-`(stdout) | 相对 `--root`；绝对路径原样使用；`-` 表示 stdout                                  |
| `-i, --input`           | `-`                                             | 仅 `process`：输入文件或 `-`(stdin)                                        |
| `--enum-label-field`    | `description`                                   | 中文标签写进 `x-apifox-enum` 的 `description` / `name` / `both`            |
| `--enable`              | `example,enum,nullable`                         | 启用的 transformer（可重复）                                                |
| `--swag`                | `swag`                                          | 仅 `build`：swag 可执行文件（PATH 名或绝对路径）                                  |
| `-- <swag 参数>`         | 无                                               | 仅 `build`：`--` 之后的全部内容原样交给 `swag init`；不传即只跑基础命令                     |
| `--skip-swag`           | 关                                               | 仅 `build`：不跑 swag，按 `docs/swagger.yaml` → `docs/openapi.yaml` 取已有文档 |
| `--keep-swagger`        | 关                                               | 仅 `build`：保留 `docs/swagger.yaml`                                    |
| `--strict`              | 关                                               | 校验 `enum` 与 `x-apifox-enum` 条目数一致、无空标签，不一致则非零退出                     |
| `--quiet`               | 关                                               | 静默 swag 输出与统计块                                                       |
| `--verbose`             | 关                                               | 额外打印实际执行的完整 swag 命令行                                                 |
| `--color`               | `auto`                                          | 着色模式：`auto` / `always` / `never`（见「输出与颜色」）                          |
| `-v, --version`         | —                                               | 版本号：优先用构建时由 git tag 注入的值，其次用 Go 工具链写入的模块版本（即 tag），无 git 信息时显示 `dev`（详见「安装」） |

### 输出与颜色

`build` 会**逐行实时**把 swag 的 stdout / stderr 转发到自己的 stderr，不缓冲、不等命令结束，所以解析大项目时能看到进度，不会像卡住。默认按内容着色：

| 颜色 | 匹配的内容 |
| --- | --- |
| 青色 | `Generating ...`、`Generate ...`、`create ...` 等进度行 |
| 黄色 | `Override detected`、`deprecated`、`warn`、`found schema with no Type` 等提示 |
| 红色 | `Error`、`cannot find`、`failed`、`panic:` 等错误行 |
| 绿色 | 统计块末尾的 `done.` |

统计信息（source、转换计数、输出行数）同样写到 **stderr**；stdout 永远只有 YAML，所以 `process -i - > out.yaml` 是干净的。

`--color` 控制着色：

| 值 | 行为 |
| --- | --- |
| `auto`（默认） | 交互式终端启用；`NO_COLOR`、`TERM=dumb`、stderr 重定向到文件时自动关闭 |
| `always` | 强制启用，即使输出被重定向 |
| `never` | 完全关闭 |

`CLICOLOR_FORCE=1` 可在 `auto` 下强制启用（CI 日志想保留颜色时用）。Windows 传统控制台会自动开启 VT 模式；Windows Terminal、Git Bash 等自带 ANSI 支持的终端无需额外设置。

`--quiet` 会连 swag 输出和统计块一起静默，`--verbose` 则额外打印实际执行的完整 swag 命令行。

### swag 参数穿透

`build` 的基础命令固定为 `swag init --v3.1 --ot yaml`（后处理只认 OpenAPI 3.1 YAML），**默认不带任何额外参数**。要加参数，用标准的 `--` 分隔符把 swag 自己的选项写在后面：

```sh
# 默认：等价于 swag init --v3.1 --ot yaml -o <工具临时目录>
swag-apifox build

# 逐个参数写（推荐，最贴近原生 swag 命令）
swag-apifox build -- --parseDependency --parseDepth 1

# 也可以把整串用引号包起来写成一个参数
swag-apifox build -- "--parseDependency --parseDepth 1"

# 含空格的值交给 shell 分组即可
swag-apifox build -- --parseDependency --exclude "./vendor dir" --parseDepth 1
swag-apifox build -- "--exclude './vendor dir' --parseDepth 1"
```

- `--` 是 cobra/pflag 的标准分隔符：它之后的内容不再被本工具解析成 flag，而是原样作为位置参数收下，再逐个追加到 `swag init --v3.1 --ot yaml` 之后。所以 `--parseDependency` 这类本工具没定义的选项不会触发 `unknown flag`。
- 整串写法（`-- "--a --b 1"`）会按 shell 风格切分：单/双引号分组、反斜杠转义空格，**不做**变量展开或命令替换；引号没闭合会直接报错。逐项写法不切分，含空格的值保持原样。两种写法可以混用。
- `--` 必须放在 `build` 及其自身 flag 之后；`--` 之前出现位置参数会报错，避免漏写 `--` 时被静默忽略。`--skip-swag` 与 `--` 同时带参数也会报错，因为此时根本不跑 swag。
- `-o <临时目录>` 由工具**始终追加且不可覆盖**：swag 的原始输出必须落到工具读取的临时目录，否则拿不到输入。它不属于可配参数，你自己不要传 `-o`。完整拼装顺序是 `init --v3.1 --ot yaml` → `-- 之后的参数` → `-o <临时目录>`。
- `--verbose` 会把实际执行的完整命令打到 stderr，便于确认穿透结果；平时 swag 日志已默认打印，它只是额外多这一行。

## 做了哪些转换

1. **`x-nullable` → `type: 'null'`**：Go 结构体标签 `extensions:"x-nullable"` 会被 swag 输出成 `x-nullable: true`；Apifox 更认 `type: 'null'`。整段节点重建，只保留 `description / example / title / form` 四个描述性键。
2. **`title` struct tag → schema `title:`**：swag v1 会读 `title:"区域坐标"`，但 v2 的 `--v3.1` 解析器（`field_parserv3.go`）没有实现。本工具直接从项目 Go 源码读这个 tag，按 `包名.结构体名` + JSON 字段名写回 `components.schemas`；与 `x-nullable` 节点重建也不会互相覆盖。
3. **schema 级枚举 → `x-apifox-enum`**：swag 为具名常量类型生成 `enum` + `x-enum-varnames` + `x-enum-comments`，工具按 varnames 的位置把中文注释对齐成：
   ```yaml
   x-apifox-enum:
     - value: 1
       name: ''
       description: 禁用
   ```
4. **字段/参数级枚举**：**枚举值只来自 swag 生成的 `enum:` 字段**（DTO 上的 `enums` tag），工具不生成 `enum:` 块，也不从描述文字推断枚举值。中文标签按 swag v2 官方的「Add a description for enum items」写法读取——即字段注释里的 `* value - 描述` 行：

   ```go
   // 扫描布局
   // * 0 - 非挂载目录
   // * 1 - 按原目录布局
   // * 2 - 平铺扫描
   ScanLayout int `enums:"0,1,2"`
   ```

   swag 把这些行原样放进字段 description，工具用 `internal/labels.ParseSwagEnumItems` 严格解析（`^\s*\*\s+值\s*[-:：]\s*描述$`），按值对齐成 `x-apifox-enum`。query/form 参数的 description 在父级 list item 上（含块标量 `|-`），`$ref` 字段则借用 Step 1 已解析的 schema 枚举标签。

   **普通散文不再被解析**：`状态：1-禁用，2-启用` 这类文字不会产生枚举、也不会产生标签；一个字段有 `enum` 但没写 `* value - 描述` 时，标签留空，绝不猜测。这样 Apifox 里的枚举始终和 swag 文档里的 `enum` 一一对应。
5. **`x-example` → `example`**：swag 的 `example()` 对数组/对象类型直接丢弃（`defineType` 不认 array），参数扩展却能留下，所以 `extensions(x-example=[a,b])` 会出现在参数的 `schema` 里。工具把它改名成 `example`，方括号形式展开成 YAML 列表，数组参数也能有示例：
   ```yaml
   schema:
     type: array
     example:
     - '2026-10-01'
     - '2026-10-31'
   ```
   方括号不只是语法糖：`splitNotWrapped` 只在括号内保留逗号，没有它扩展会被拆成多个键。
6. **幂等剥离**：每次运行先删掉上一轮生成的 `x-apifox-enum` 块（保留 `enum:`），再重新生成。
   唯一例外是 operation 节点：它上面的 `enum` 只可能来自接口描述的误判，会连同 `x-apifox-enum` 一起删掉。
7. **不从散文推断枚举**：接口（有 `responses` 的节点）一律跳过；其余节点也只认 swag 生成的 `enum:` 字段，
   不再从 `code=200 成功，code=400` 或 `1-禁用，2-启用` 这类说明文字里猜测枚举值。
   这样接口标题下方不会再渲染出错误的枚举框，字段枚举也始终和 swag 的 `enum` 一致。

默认启用 `example`、`enum`、`title`、`nullable` 四个 transformer。Apifox 导出里还有 `x-apifox-name`、`x-apifox-ordering`、`x-apifox-mock`、`x-apifox-orders`、`x-apifox-refs` 等字段，可按下面的方式扩展。

## 扩展新的 Apifox 字段

`internal/transform/registry.go` 里定义了扩展点：

```go
type Transformer interface {
    Name() string
    Strip(doc *document.Document)                 // 删掉本规则生成的块，保证可重复运行
    Apply(ctx *Context) ([]document.Edit, error) // 基于未修改的行收集编辑
}
```

新增一个 `x-apifox-*` 字段只需三步：

1. 在 `internal/transform/` 新建文件实现接口，`Strip` 只删自己生成的行，`Apply` 只收集 `document.Edit`（`Order` 与已有规则错开）；
2. 在 `NewRegistry` 里注册，并在 `runner.Config.Validate` 的 `known` 表加入名字；
3. 用 `--enable <name>` 启用；是否进 `Defaults` 的默认列表，取决于它会不会改变现有项目的产物（`example` 只在出现 `x-example` 时才动手，所以默认开）。

`document` 包只提供行模型、缩进、节点索引、标量格式化与「倒序应用编辑」，**不要**引入 YAML 解析库重新序列化整份文档——那会破坏键顺序和引号风格。

## 测试

```sh
go test ./...
```

测试全部使用内联的最小 YAML 样本，仓库里没有任何夹具文件，也不依赖真实项目数据：

- `internal/document`：BOM / CRLF / 尾部空行、节点索引、`$ref` 与「列表项与 key 同缩进」、标量格式化、块标量 description、编辑倒序应用。
- `internal/labels`：三种中文枚举说明写法、汉字闸门（日期/金额不误判）、全角标点、括号配对（整段保留 / 未闭合丢弃 / 嵌套 / 括号内分隔符）、字符串枚举开关、父级回看 8 行。
- `internal/transform`：三个 Step、label 三态、幂等、剥离规则、`x-example` 数组展开与类型保留。
- `internal/runner`：端到端流水线、`--enum-label-field`、`--strict` 的异常检测、`--` 参数规范化与 swag 命令拼装、输出行缓冲与着色分级、`--color` 模式与环境变量。

想验证升级后产物不变，可以自己留一份已生成的 YAML 当基准，不需要把大文件放进仓库（比对时要传与生成基准时**相同**的 `--` 参数，否则参数不同产物自然不同）：

```sh
swag-apifox build --root <目标项目根> -o /tmp/candidate.yaml --quiet -- <生成基准时用的参数>
diff -u <基准文件> /tmp/candidate.yaml
```

## 已知边界

- 输入是 **swag v2 在 `--v3.1 --ot yaml` 下的产物**；换 swag 版本或输出格式后，用上面的 `diff` 命令重新确认缩进假设。
- 默认只输出 YAML；JSON 输出暂不支持。
- 枚举值只来自 swag 生成的 `enum:` 字段；标签只从 `* value - 描述` 注释行读取，数字值和字符串值（`asc` / `ASC`）都支持。
- 默认生成 `x-apifox-enum`、`type: 'null'` 和 `example`（由 `x-example` 转来）三类内容；其余 `x-apifox-*` 通过 transformer 扩展。

## 发版

- 确认 `go.mod` 的 module 与 GitHub 仓库地址一致（当前 `github.com/Robert-Du0001/swag-apifox`）。
- 打语义化 tag（如 `v1.0.1`）之后 `go install github.com/Robert-Du0001/swag-apifox@latest` 才可用；该命令装出的二进制版本号就是 tag 本身，无需任何额外参数。
- 发本地/发布用二进制推荐 `bash ./build.sh`，版本号由 `git describe --tags --always --dirty` 生成：在干净的 tag 提交上是 `v1.0.1`，之后是 `v1.0.1-2-gabcdef`，工作区有改动再加 `-dirty`。
- 直接在完整 git 仓库里 `go build` 也能带上 tag（Go 工具链写入 `v1.0.1`、`v1.0.1+dirty`），但 shallow clone / 源码包等无 tag 信息的环境会退化成 `dev`，所以发布统一走前两条路径。
- 不要在源码里改版本号；`cmd.Version` 保持为空，由构建链路注入。

## License

MIT
