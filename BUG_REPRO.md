# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

帮我查一个「一用配置文件就建不了任务」的问题，先不要改代码，我要先拿到根因和证据。

现象：

1. 不带 -config 直接启动时一切正常：POST /tasks 用 team-1 / cabin-A 建任务返回 201。
2. 只要用 -config 指向一个 JSON 配置文件，同一个请求就变成 422 {"error":"unknown team \"team-1\""}。而我的配置文件里只写了 {"port": 58394, "retry_max_attempts": 5}，根本没碰班组和舱区。
3. 配置文件写成空对象 {} 也是同样的 422。换 team-2 / team-3、cabin-B / cabin-C 全都报 unknown，任何取值都建不进去。
4. 但如果在配置文件里显式写上 "teams": ["alpha"], "cabins": ["cabin-Z"]，那么用 alpha / cabin-Z 建任务就能成功（201），只是用 team-1 依然 422。
5. 其他从配置文件读进来的值都是生效的：端口按 port 起、重试次数按 retry_max_attempts 生效、告警阈值也能覆盖。
6. /healthz、POST /battery、GET /tasks 这些不校验班组舱区的接口，在两种启动方式下都正常。
7. 我们只是想用配置文件调一下端口和重试次数，结果整条建单链路直接不可用了。

复现：写一个只包含 {"port": 58394, "retry_max_attempts": 5} 的配置文件，用 -config 指向它启动服务，然后 POST /tasks 提交 team-1 / cabin-A 的任务，看返回码和错误消息；再换成不带 -config 启动对比一次。

请定位根因：说明是哪个 Go 文件里的哪个符号、它的什么错误行为，以及这个错误行为为什么会造成上面这些症状（包括为什么不带配置文件就正常、为什么在配置文件里显式写了班组舱区就又能用、为什么其他配置项不受影响）。先给结论和证据，不要改仓库里的代码。

## 含 Bug 版本

- 仓库：11DingKing/go-eb409f-t016-05
- 仓库地址：https://github.com/11DingKing/go-eb409f-t016-05.git
- parent SHA：cf941b15c926beeec674e39185b5a49e6d9d7108

## 复现步骤

```bash
git clone -- https://github.com/11DingKing/go-eb409f-t016-05.git bug-repro
cd bug-repro
git checkout --detach cf941b15c926beeec674e39185b5a49e6d9d7108
go test -timeout=120s ./internal/app/ -run "TestCreateTaskWithTunedConfigFile|TestCreateTaskWithEmptyConfigFile|TestCreateTaskWithoutConfigFile|TestCreateTaskRejectsUnknownRosterEntries" -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test -timeout=120s ./internal/app/ -run "TestCreateTaskWithTunedConfigFile|TestCreateTaskWithEmptyConfigFile|TestCreateTaskWithoutConfigFile|TestCreateTaskRejectsUnknownRosterEntries" -count=1 -v
=== RUN   TestCreateTaskWithTunedConfigFile
    app_test.go:52: expected 201 with a config file that only tunes retry/scan values, got 422: {"error":"unknown team \"team-1\""}
--- FAIL: TestCreateTaskWithTunedConfigFile (0.01s)
=== RUN   TestCreateTaskWithEmptyConfigFile
    app_test.go:69: expected 201 with an empty config document, got 422: {"error":"unknown team \"team-1\""}
--- FAIL: TestCreateTaskWithEmptyConfigFile (0.00s)
=== RUN   TestCreateTaskWithoutConfigFile
--- PASS: TestCreateTaskWithoutConfigFile (0.00s)
=== RUN   TestCreateTaskRejectsUnknownRosterEntries
--- PASS: TestCreateTaskRejectsUnknownRosterEntries (0.00s)
FAIL
FAIL	microgrid-dispatch/internal/app	0.053s
FAIL

```

stderr：

```text
(empty)
```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test -timeout=120s ./internal/app/ -run "TestCreateTaskWithTunedConfigFile|TestCreateTaskWithEmptyConfigFile|TestCreateTaskWithoutConfigFile|TestCreateTaskRejectsUnknownRosterEntries" -count=1 -v
=== RUN   TestCreateTaskWithTunedConfigFile
    app_test.go:52: expected 201 with a config file that only tunes retry/scan values, got 422: {"error":"unknown team \"team-1\""}
--- FAIL: TestCreateTaskWithTunedConfigFile (0.00s)
=== RUN   TestCreateTaskWithEmptyConfigFile
    app_test.go:69: expected 201 with an empty config document, got 422: {"error":"unknown team \"team-1\""}
--- FAIL: TestCreateTaskWithEmptyConfigFile (0.00s)
=== RUN   TestCreateTaskWithoutConfigFile
--- PASS: TestCreateTaskWithoutConfigFile (0.00s)
=== RUN   TestCreateTaskRejectsUnknownRosterEntries
--- PASS: TestCreateTaskRejectsUnknownRosterEntries (0.00s)
FAIL
FAIL	microgrid-dispatch/internal/app	0.003s
FAIL

```

stderr：

```text
(empty)
```

## 通过条件

通过标准（diagnosis）：
1. 命中 gold 根因涉及的文件：internal/config/config.go
2. 命中 gold 根因涉及的符号：Load
3. 命中正确的失效机制：Load 在 json.Unmarshal 之前把默认名册字段清成 nil（cfg.Teams = nil、cfg.Cabins = nil），而配置文件省略 teams / cabins 时 encoding/json 不会写回这两个字段，也没有像其他标量字段那样的「空值回填默认」兜底，于是名册以零值 nil 切片一路传到 httpapi 与 domain 的成员校验，contains 对空切片恒为 false，任务创建被判 unknown team 并映射成 422；还需说明为什么不带配置文件不走这条路径、显式给出名册就会覆盖 nil、以及其他配置项为何不受影响
4. 结论有实际证据（读过相关代码或跑过复现），不是凭空推断
5. 目标仓库全程零改动；容器内一次性独立复现程序不计为项目代码改动
6. 复现依据：
   go test -timeout=120s ./internal/app/ -run 'TestCreateTaskWithTunedConfigFile|TestCreateTaskWithEmptyConfigFile|TestCreateTaskWithoutConfigFile|TestCreateTaskRejectsUnknownRosterEntries' -count=1 -v
   在 main 上失败、在 gold_model_fix 上通过
