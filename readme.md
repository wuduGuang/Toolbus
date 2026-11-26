# ToolBus  基于 Go 开发的 Agent 工具处理中间件

**ToolBus 是一个基于 Go 开发的 Agent 工具处理中间件，适用于需要将本机 HTTP 服务封装为 Agent 可调用工具的场景，支持同进程集成与跨进程调用。它提供统一的工具注册、参数校验、HTTP 请求转发和记录账本能力，使 Agent 能够通过工具名称调用本机业务服务，而无需直接关心底层 HTTP 接口。**

## toolbus说明书

- 1、ToolBus 根据用户提供的 JSON 工具表注册 HTTP 工具，并负责工具调用过程中的参数校验与记录账本。调用时，ToolBus 根据工具配置将请求转发至本机 HTTP 服务。

- 2、ToolBus 本身不实现具体的工具业务逻辑，业务逻辑由 HTTP 服务的目标程序负责实现。例如，可以在 Unity 项目的 C# 代码中实现工具逻辑，并通过本机 HTTP 服务对外提供接口。业务侧只需向 ToolBus 传入该服务的基地址，例如 http://127.0.0.1:8765，即可完成工具注册与调用。

- 3、ToolBus 支持同进程与跨进程两种使用方式，共用同一套工具登记表和工具调用机制。
**同进程模式** Go 项目通过 import "toolbus" 引入库，直接调用 Register、List 和 Call 等公开接口，完成工具注册、查询与执行。
**跨进程模式**：运行 cmd/toolbus 启动独立进程，调用方通过占用其标准输入和标准输出进行通信，使用带有 Content-Length 帧头、基于 JSON-RPC 2.0 的简化协议，实现工具列表查询、指定工具调用以及 HTTP 桥接服务登记。
**通信安全**： HTTP 桥接服务的基地址目前仅允许使用本机回环地址，包括 127.0.0.1、localhost 和 ::1，不接受外部网络地址，后续再进一步改进。

## toolbus业务侧详细使用方式


### 工具表配置与登记

业务侧需要创建一个 JSON 工具表文件，用于向 ToolBus 提供工具定义。一份工具表先整份校验，通过后追加到当前登记表。任一项不合格，或与已登记的名字重复，这份不会写入，已有工具保持原样。

例如，Unity 业务侧可以创建 unity.json
```json
[
  {
    "name": "scene_scan",
    "description": "列出当前场景里的物体、组件和位置。",
    "readOnly": true,
    "method": "GET",
    "path": "/scene"
  },
  {
    "name": "create_cube",
    "description": "在当前场景创建一个立方体。",
    "readOnly": false,
    "method": "POST",
    "path": "/objects/cube",
    "parameters": [
      {"name": "name", "type": "string", "required": true},
      {"name": "x", "type": "number", "required": true},
      {"name": "y", "type": "number", "required": true},
      {"name": "z", "type": "number", "required": true},
      {"name": "color", "type": "string", "required": true, "enum": ["红", "绿", "蓝", "白"]}
    ]
  }
]
```
**工具表配置要求**

1、 **工具定义字段*

| 字段 | 要求 |
| --- | --- |
| `name` | 必填，不允许为空，不能与同一工具表中的其他工具重名 |
| `description` | 必填，不允许为空，用于描述工具用途 |
| `readOnly` | 	必填，必须明确指定 true 或 false，表示本次调用是否会修改目标服务的状态 |
| `method` | `必填，仅允许 GET 或 POST |
| `path` | 必填，必须以 / 开头 |
| `parameters` | 可选，用于定义工具的输入参数及其校验规则 |

2.  **参数定义与校验规则*

每个参数可以定义以下字段：
|字段	|  约束与说明  |
 `name `	| 参数名称，支持点分层命名，例如 ground.color，最多 4 层 | 
 `type `	| 参数类型，支持 string、number、integer、float、array | 
 `message `	| 参数说明，包括概述和示例。出现在工具清单里，不代替校验错误 | 
 `required `| 	是否必填 | 
 `enum `	| 枚举约束，仅支持 string 类型 | 
 `min / max `| 	数值范围约束，仅支持 number、integer、float | 
 `nonEmpty `| 	非空字符串约束，仅支持 string 类型 | 
 `itemsType `	| 数组元素类型，仅 array。支持 string、number、integer、float | 
 `itemsEnum `	| 数组元素枚举，仅 itemsType 为 string | 
 `minItems / maxItems `	| 数组元素个数，仅 array。不填表示不限，0 表示允许空数组 | 
 `errorMessage  ` |	选填。写了，这项任何校验失败都返回这一句 | 



### HTTP 桥接

HTTP 服务独立于 ToolBus 运行。ToolBus 只按工具表把一次调用转成一个请求。

- GET：参数放进查询串。
- POST：参数整份作为 `Content-Type: application/json` 的正文。
- HTTP 200：响应正文就是这次调用的结果。
- 其他状态码：调用失败，错误信息带上状态码和响应正文。

### 同进程调用

在另一个 Go 模块里引用这个库：

```go
require toolbus v0.0.0

replace toolbus => ../ToolBus
```

创建 ToolBus 实例后，读取 JSON 工具表，通过 `Register` 将工具定义及其对应的 HTTP 服务基地址登记到实例中。登记成功后，可通过工具名称使用 `Call` 发起调用，也可通过 `List` 获取当前已登记的工具说明。

```go
bus, err := toolbus.New("logs/toolbus-calls.jsonl")
if err != nil {
    return err
}
defer bus.Close()

data, err := os.ReadFile("unity.json")
if err != nil {
    return err
}
if _, err := bus.Register(data, "http://127.0.0.1:8765"); err != nil {
    return err
}

text, err := bus.Call(ctx, "scene_scan", map[string]any{})
```

`New` 的参数是工具调用日志的路径：

- 非空路径：每次调用都记录账本到这个 JSONL 文件。一条记录的字段是 `id`、`name`、`ok`、`ms`、`error`。
- 空字符串：关闭工具调用日志，不记录账本。

打开工具调用日志时，一次 `Call` 要同时满足下面几步才算成功返回：

1. 参数校验通过，HTTP 请求得到 200 和正文。
2. 这一次调用成功记录账本。
3. `Call` 返回工具结果正文。

第 2 步失败时，即使 HTTP 已经成功，`Call` 仍返回记录账本错误，并且不把正文交回来。记录账本失败只说明工具调用日志没有被记录，不说明 HTTP 工具没有执行。`readOnly` 为 false 的工具已经改过对方状态时，不要因为这次错误就用同一份参数立刻再调一次。

`List` 返回已登记工具的名字、说明、`readOnly` 和参数，可转成发给模型的 function calling 说明书。`Call` 使用调用方传入的 `context`。转发 HTTP 时在这个 context 上再加最多 180 秒；实际截止时间是两者里更早的那个。调用方自己不设截止时间时，单次 HTTP 最多 180 秒。

TalkPlay 的 `getUnityTools` 就是这条路径：读入 `unity.json`，登记到 `http://127.0.0.1:8765`，模型点名后走 `bus.Call`。

### 跨进程调用

先让 HTTP 桥在回环地址上监听，再启动宿主。宿主启动时用命令行登记第一份工具表，工具调用日志固定记录在当前目录的 `calls.jsonl`，因此跨进程调用始终走上面的记录账本规则。

```text
go run ./cmd/toolbus unity.json http://127.0.0.1:8765
```

父进程拉起这个程序，占住它的标准输入和标准输出。stdout 只输出响应帧，调试信息和运行错误写到 stderr。不要往 stdout 打印启动日志，否则调用方会把这行字当成帧头。

一条消息是一帧：

```text
Content-Length: 58

{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}
```

`Content-Length` 是 JSON 正文的字节数，不是字符数。头和正文之间是一个空行（`\r\n\r\n`）。单帧上限 16 MB。正文必须是合法 JSON。

帧内是基于 JSON-RPC 2.0 的简化协议：有 `jsonrpc`、`id`、`method`、`params`，成功时带回同一个 `id` 和 `result`。它不是完整的 JSON-RPC 2.0。失败时 `error` 只有 `message`，没有数字 `code`。

```json
{"jsonrpc":"2.0","id":2,"error":{"message":"工具 scene_scan 未找到"}}
```

列出工具：

```json
{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}
```

```json
{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"scene_scan","description":"...","readOnly":true,"parameters":[]}]}}
```

点名调用。成功时结果在 `result.text`。

```json
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_cube","arguments":{"name":"box","x":0,"y":1,"z":0,"color":"红"}}}
```

```json
{"jsonrpc":"2.0","id":2,"result":{"text":"..."}}
```

运行中可以再登记一座桥。`baseURL` 仍必须是回环地址。整份工具表校验通过后追加到现有登记表；有一项不合格，或与已有名字重复，已登记的工具保持原样。

```json
{"jsonrpc":"2.0","id":3,"method":"tools/register","params":{"baseURL":"http://127.0.0.1:9000","manifest":[]}}
```

宿主为每一帧单独设置 120 秒截止时间，再交给和同进程相同的 `Call`。转发 HTTP 时那层 180 秒不会把这次请求延长到 180 秒：120 秒先到，整帧就结束。跨进程一次调用的硬超时是 120 秒。

Python、Java 或其他语言作为父进程时，自己组帧，并按字节数读满正文后再解析。不要把 stderr 并进 stdout。点名之后把 `result.text` 交回自己的 Agent 循环。结束时关闭 stdin，再等待子进程退出。

**跨进程用例**

```python
import json
import subprocess

proc = subprocess.Popen(
    ["go", "run", "./cmd/toolbus", "unity.json", "http://127.0.0.1:8765"],
    stdin=subprocess.PIPE,
    stdout=subprocess.PIPE,
    stderr=None,
)

def read_exact(n: int) -> bytes:
    chunks = []
    while n > 0:
        chunk = proc.stdout.read(n)
        if not chunk:
            raise EOFError("ToolBus 提前关闭输出")
        chunks.append(chunk)
        n -= len(chunk)
    return b"".join(chunks)

def call(msg: dict) -> dict:
    if proc.poll() is not None:
        raise RuntimeError("ToolBus 已退出")
    body = json.dumps(msg, ensure_ascii=False).encode("utf-8")
    proc.stdin.write(f"Content-Length: {len(body)}\r\n\r\n".encode("ascii") + body)
    proc.stdin.flush()
    header = proc.stdout.readline()
    if not header:
        raise EOFError("ToolBus 提前关闭输出")
    name, sep, value = header.decode("ascii").partition(":")
    if not sep or name.strip().lower() != "content-length":
        raise ValueError("响应头不是 Content-Length")
    if proc.stdout.readline() not in (b"\n", b"\r\n"):
        raise ValueError("响应头后缺少空行")
    return json.loads(read_exact(int(value.strip())))

proc.stdin.close()
proc.wait()
```

### 多进程使用

一个 `cmd/toolbus` 进程只服务一组标准输入输出。多个调用方不能同时写同一组管道。每个调用方单独启动一个宿主进程，工具表都指向同一个 HTTP 桥。宿主可以各起一份，业务 HTTP 服务不用为每个调用方再开一份。

### 通信限制

- 基地址只接受 `127.0.0.1`、`localhost`、`::1`。这个检查发生在登记时。当前 HTTP 客户端使用默认重定向：桥若把请求重定向到非回环地址，这次检查拦不住。
- 单帧最大 16 MB。
- 同进程的 HTTP 转发最多 180 秒，并且不会超过调用方 context 的截止时间。
- 跨进程每一帧最多 120 秒。这一层先到期时，HTTP 转发停在 120 秒，用不到完整的 180 秒。


# ToolBus  Agent tool middleware written in Go ver1.0

**ToolBus is Agent tool middleware written in Go. It wraps a local HTTP service as tools an Agent can call, and it supports both in-process use and cross-process use. It registers tools, checks arguments, forwards HTTP requests, and records the ledger, so the Agent calls a tool by name and does not deal with the HTTP interface underneath.**

### What ToolBus does

1. ToolBus registers HTTP tools from a JSON tool manifest you provide. It checks arguments during a call and records the ledger. On each call it forwards the request to the local HTTP service named in the tool entry.

2. ToolBus does not implement the tool's business logic. The target HTTP program does. You can implement that logic in C# inside a Unity project and expose it on a local HTTP service. The business side only passes that service's base URL, for example `http://127.0.0.1:8765`, and registration and calls go through ToolBus.

3. ToolBus supports in-process and cross-process use. Both share one registry and one call path.
**In-process:** a Go program imports `"toolbus"` and calls the public `Register`, `List`, and `Call` APIs to register tools, list them, and run them.
**Cross-process:** run `cmd/toolbus` as its own process. The caller owns that process's stdin and stdout. Messages use a `Content-Length` frame and a simplified JSON-RPC 2.0 protocol to list tools, call one tool, and register an HTTP bridge.
**Address limit:** the bridge base URL may only be a loopback address: `127.0.0.1`, `localhost`, or `::1`. Other network addresses are rejected. This check will be tightened later.

### How the business side uses it

#### Manifest and registration

Create a JSON manifest that defines the tools. ToolBus checks the whole file first. If it passes, the tools are appended to the current registry. If any entry is invalid, or its name is already registered, nothing from that file is added and the existing tools stay as they are.

A Unity manifest can be `unity.json`:

```json
[
  {
    "name": "scene_scan",
    "description": "List the objects, components, and positions in the current scene.",
    "readOnly": true,
    "method": "GET",
    "path": "/scene"
  },
  {
    "name": "create_cube",
    "description": "Create a cube in the current scene.",
    "readOnly": false,
    "method": "POST",
    "path": "/objects/cube",
    "parameters": [
      {"name": "name", "type": "string", "required": true},
      {"name": "x", "type": "number", "required": true},
      {"name": "y", "type": "number", "required": true},
      {"name": "z", "type": "number", "required": true},
      {"name": "color", "type": "string", "required": true, "enum": ["red", "green", "blue", "white"]}
    ]
  }
]
```

**Manifest fields**

| Field | Rule |
| --- | --- |
| `name` | Required, not empty, unique inside this manifest |
| `description` | Required, not empty, says what the tool does |
| `readOnly` | Required, exactly `true` or `false`. `true` means this call does not change the target service |
| `method` | Required, only `GET` or `POST` |
| `path` | Required, must start with `/` |
| `parameters` | Optional. Declares arguments and how they are checked |

**Parameter fields**

| Field | Rule |
| --- | --- |
| `name` | Parameter name. Dots walk into nested objects, for example `ground.color`, at most 4 levels |
| `type` | `string`, `number`, `integer`, `float`, or `array` |
| `message` | What the parameter is, with an example. Listed with the tool. It does not replace a check error |
| `required` | Whether the caller must supply it |
| `enum` | Allowed values. Only for `string` |
| `min` / `max` | Numeric bounds. Only for `number`, `integer`, and `float` |
| `nonEmpty` | Reject a blank string. Only for `string` |
| `itemsType` | Element type of an array. Only for `array`: `string`, `number`, `integer`, or `float` |
| `itemsEnum` | Allowed element values. Only when `itemsType` is `string` |
| `minItems` / `maxItems` | How many elements an array may have. Only for `array`. Omitted means no bound. `0` allows an empty array |
| `errorMessage` | Optional. When set, every failed check of this parameter returns this sentence |

#### HTTP bridge

The HTTP service runs separately from ToolBus. ToolBus turns one tool call into one request, using the manifest.

- GET: arguments go in the query string.
- POST: the whole argument object is the body, with `Content-Type: application/json`.
- HTTP 200: the response body is the tool result.
- Any other status: the call fails. The error includes the status code and the response body.

#### In-process calls

Depend on this module from another Go module:

```go
require toolbus v0.0.0

replace toolbus => ../ToolBus
```

Create a ToolBus, read the JSON manifest, and `Register` it with the HTTP base URL. After that, `Call` runs a tool by name and `List` returns the registered tool descriptions.

```go
bus, err := toolbus.New("logs/toolbus-calls.jsonl")
if err != nil {
    return err
}
defer bus.Close()

data, err := os.ReadFile("unity.json")
if err != nil {
    return err
}
if _, err := bus.Register(data, "http://127.0.0.1:8765"); err != nil {
    return err
}

text, err := bus.Call(ctx, "scene_scan", map[string]any{})
```

The argument to `New` is the tool-call log path:

- A non-empty path: every call records the ledger into that JSONL file. One line has `id`, `name`, `ok`, `ms`, and `error`.
- An empty string: the tool-call log is off, and ToolBus does not record the ledger.

When the tool-call log is on, a `Call` returns success only after all of these:

1. Arguments pass the checks, and the HTTP request returns 200 with a body.
2. This call records the ledger.
3. `Call` returns the tool result body.

If step 2 fails, `Call` returns the ledger-recording error and does not hand back the body, even when HTTP already succeeded. A failure to record the ledger means the tool-call log has no line for this call. It does not mean the HTTP tool did not run. If the tool has `readOnly: false` and has already changed the other side, do not immediately call it again with the same arguments just because recording the ledger failed.

`List` returns each tool's name, description, `readOnly`, and parameters. That list can be turned into the function-calling definitions sent to the model. `Call` uses the `context` from the caller. The HTTP forward adds a limit of at most 180 seconds on that context. The deadline that actually fires is the earlier of the two. If the caller sets no deadline, one HTTP request lasts at most 180 seconds.

TalkPlay's `getUnityTools` is this path: it reads `unity.json`, registers tools at `http://127.0.0.1:8765`, and runs `bus.Call` after the model names a tool.

#### Cross-process calls

Have the HTTP bridge listening on a loopback address, then start the host. The host registers the first manifest from the command line. The tool-call log is always recorded at `calls.jsonl` in the current directory, so cross-process calls follow the same ledger-recording rules as above.

```text
go run ./cmd/toolbus unity.json http://127.0.0.1:8765
```

The parent process starts this program and keeps its stdin and stdout. stdout carries response frames only. Diagnostics and runtime errors go to stderr. Do not print a startup line on stdout, or the caller will treat that line as a frame header.

One message is one frame:

```text
Content-Length: 58

{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}
```

`Content-Length` is the byte length of the JSON body, not the character length. A blank line (`\r\n\r\n`) separates the header from the body. One frame is at most 16 MB. The body must be valid JSON.

Inside the frame is a simplified JSON-RPC 2.0 message: `jsonrpc`, `id`, `method`, and `params`. A success response returns the same `id` and a `result`. This is not full JSON-RPC 2.0. On failure, `error` has only `message` and no numeric `code`.

```json
{"jsonrpc":"2.0","id":2,"error":{"message":"工具 scene_scan 未找到"}}
```

List tools:

```json
{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}
```

```json
{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"scene_scan","description":"...","readOnly":true,"parameters":[]}]}}
```

Call by name. On success the result is `result.text`.

```json
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_cube","arguments":{"name":"box","x":0,"y":1,"z":0,"color":"红"}}}
```

```json
{"jsonrpc":"2.0","id":2,"result":{"text":"..."}}
```

Another bridge can be registered while the host is running. `baseURL` must still be a loopback address. The manifest is appended only after the whole file passes the checks. If one entry is invalid, or a name is already registered, the tools already in the registry stay as they are.

```json
{"jsonrpc":"2.0","id":3,"method":"tools/register","params":{"baseURL":"http://127.0.0.1:9000","manifest":[]}}
```

The host sets a 120-second deadline on each frame, then uses the same `Call` as the in-process path. The 180-second HTTP limit does not extend this request to 180 seconds: the 120-second deadline arrives first and the frame ends. The hard timeout for one cross-process call is 120 seconds.

A parent process in Python, Java, or another language builds the frame itself and reads the body by byte count before parsing. Do not merge stderr into stdout. After a named call, pass `result.text` back into your own Agent loop. To shut down, close stdin and then wait for the child to exit.

**Cross-process example**

```python
import json
import subprocess

proc = subprocess.Popen(
    ["go", "run", "./cmd/toolbus", "unity.json", "http://127.0.0.1:8765"],
    stdin=subprocess.PIPE,
    stdout=subprocess.PIPE,
    stderr=None,
)

def read_exact(n: int) -> bytes:
    chunks = []
    while n > 0:
        chunk = proc.stdout.read(n)
        if not chunk:
            raise EOFError("ToolBus closed stdout early")
        chunks.append(chunk)
        n -= len(chunk)
    return b"".join(chunks)

def call(msg: dict) -> dict:
    if proc.poll() is not None:
        raise RuntimeError("ToolBus has exited")
    body = json.dumps(msg, ensure_ascii=False).encode("utf-8")
    proc.stdin.write(f"Content-Length: {len(body)}\r\n\r\n".encode("ascii") + body)
    proc.stdin.flush()
    header = proc.stdout.readline()
    if not header:
        raise EOFError("ToolBus closed stdout early")
    name, sep, value = header.decode("ascii").partition(":")
    if not sep or name.strip().lower() != "content-length":
        raise ValueError("response header is not Content-Length")
    if proc.stdout.readline() not in (b"\n", b"\r\n"):
        raise ValueError("missing blank line after the header")
    return json.loads(read_exact(int(value.strip())))

proc.stdin.close()
proc.wait()
```

#### More than one process

One `cmd/toolbus` process serves one stdin/stdout pair. Several callers cannot write the same pipes at once. Each caller starts its own host process. Their manifests can all point at the same HTTP bridge. You can run several hosts. You do not start a separate business HTTP service for each caller.

#### Limits

- The base URL accepts only `127.0.0.1`, `localhost`, and `::1`. This check runs at registration. The current HTTP client follows redirects by default. If the bridge redirects to a non-loopback address, this check does not stop that request.
- One frame is at most 16 MB.
- An in-process HTTP forward lasts at most 180 seconds, and it also stops at the caller's context deadline if that is sooner.
- Each cross-process frame lasts at most 120 seconds. When that layer expires first, the HTTP forward stops at 120 seconds and does not use the full 180 seconds.