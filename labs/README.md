# Go 高并发后端 · 20 个可运行练习

已有 Go 语法基础，建议先做 **03 并发下载 → 08 TTL 缓存 → 17 pprof**。先看如何拆任务和取消请求，再看共享数据的正确性，最后用相同负载验证优化效果。

每个目录都有 `main.go` 和 `main_test.go`。先运行演示，再读测试里的输入和断言，最后改代码验证自己的猜想。默认演示会自行退出，网络服务使用本机动态端口。

## 从仓库根目录开始

使用 Go 1.24 或更高版本，推荐 macOS 或 Linux。首次运行需要下载模块依赖，竞态检测需要可用的 C 工具链。原有语法练习保留在模块外。

```sh
cd labs
go mod download
go run ./03-download
go test -v ./03-download
go test -race ./...
go vet ./...
```

下文命令均在 `labs` 执行。将目录名换成表中任意一项即可单独运行。

## 练习地图

| 目录 | 观察什么 | 动手验证或教学边界 |
|---|---|---|
| [01-health](01-health/main.go) | 限制同时执行的健康检查，按输入顺序收集结果 | 只检查进程自建的 HTTP 服务。观察 200、503 和超时，不扫描外部端口 |
| [02-pool](02-pool/main.go) | 连接耗尽时等待，超时返回，归还后复用 | 固定容量，未替换失效连接。试试重复归还 |
| [03-download](03-download/main.go) | 按 Range 并行下载，核对分片和版本 | 源需支持 HEAD、Range 和强 ETag。最多 64 MiB，内存拼接后写文件 |
| [04-chat](04-chat/main.go) | 两个 TCP 客户端按行收发，断开时清理 | 广播依次写入，想想慢客户端会影响谁 |
| [05-proxy](05-proxy/main.go) | 用 httputil 转发路径和查询参数，限制上游耗时 | 固定上游，检查上游不可用时的 502 |
| [06-shutdown](06-shutdown/main.go) | 停止接收新请求，等待在途请求 | 运行 `go run ./06-shutdown -wait` 后按 Ctrl+C 触发真实信号 |
| [07-router](07-router/main.go) | 方法、路径参数和中间件顺序 | 启动服务前完成注册，按注册顺序匹配 |
| [08-cache](08-cache/main.go) | 读写锁保护泛型缓存，读取时判断过期 | 对比到期后读不到和 Sweep 释放条目，检查取消清理协程 |
| [09-logger](09-logger/main.go) | slog 输出 JSON，按文件大小轮转 | 单进程、Unix 文件替换语义，仅保留一个备份 |
| [10-grpc](10-grpc/main.go) | 用标准 Health 协议通过本机 TCP 调用 Check | 观察 orders 从 SERVING 变为 NOT_SERVING。明文连接仅限本地练习 |
| [11-scheduler](11-scheduler/main.go) | 小顶堆安排周期任务，限制并发并防止同任务重叠 | 繁忙时跳过触发，任务需响应取消，无持久化 |
| [12-lsm](12-lsm/main.go) | 内存表刷入有序段，删除标记、重启读取和合并 | 每目录单实例，无 WAL。成功 Flush 或 Close 后再重启 |
| [13-delay](13-delay/main.go) | 小顶堆和计时器配合，插入更早任务时唤醒消费者 | 仅存内存，试试取消等待和关闭队列 |
| [14-search](14-search/main.go) | 用倒排索引求交集，更新和删除文档 | 连续字母数字作为词，中文需预先空格分词，无相关性排名 |
| [15-object](15-object/main.go) | HEAD 查进度，按偏移追加，Range 续传下载 | 单块最多 1 MiB，全局锁，无认证和上传完成协议 |
| [16-config](16-config/main.go) | 带版本写入、持久化、主从同步和长轮询 | 手动调用 Sync 拉取快照，最多 1 MiB。订阅可合并更新，无自动选主 |
| [17-pprof](17-pprof/main.go) | 在同一 HTTP 处理器里对比两种日志计数算法 | 只匹配固定字面量 ERROR，区分大小写 |
| [18-leak](18-leak/main.go) | 从 goroutine 栈定位 chan send，再用取消信号退出 | 演示最后会接收阻塞的值，回收原协程 |
| [19-metrics](19-metrics/main.go) | 请求 /work，抓取 /metrics 的计数器和直方图 | 对照成功和缺参各一次，标签只使用有限结果值 |
| [20-deploy](20-deploy/main.go) | 本地发布两个版本，切换 current 符号链接并回滚 | 使用可信的专用目录，依赖硬链接和符号链接。不会启动或重启服务 |

## 给前三个重点练习做实验

**03** 先读 [下载测试](03-download/main_test.go)，把基准中的并发数分别改为 1 和 4。保持文件大小、版本和内容校验不变，记录吞吐与分配。回环网络上的吞吐不能代表公网表现。

**08** 先读 [缓存测试](08-cache/main_test.go)，比较不同 CPU 并行度。再试着加入写请求，观察读写比例对锁竞争的影响。每次修改都重跑竞态测试。

```sh
go test -run '^$' -bench . -benchmem -cpu 1,4 -count 3 ./03-download ./08-cache ./14-search
```

**17** 阅读 [基准负载](17-pprof/main_test.go)。每次调用传入 128 组日志并检查响应。先比较相同输入下的结果，再单独采样较慢的实现，避免混合两种算法的热点。

```sh
go test ./17-pprof -run '^$' -bench BenchmarkHTTP -cpu 4 -benchtime=1s -count=3 -benchmem
out=$(mktemp -d)
go test ./17-pprof -run '^$' -bench 'BenchmarkHTTP/Regexp' -cpu 4 -benchtime=3s \
  -cpuprofile="$out/cpu" -memprofile="$out/mem" -o "$out/http.test"
go tool pprof -top -cum "$out/http.test" "$out/cpu"
go tool pprof -top -alloc_space "$out/http.test" "$out/mem"
```

在 Apple M2、macOS arm64、Go 1.27.4 上，4 个并行 worker、每轮 1 秒、3 轮的中位数如下。所有响应断言通过。

| 计数方式 | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| 每次编译正则并收集匹配位置 | 7027 | 27880 | 185 |
| strings.Count | 2590 | 16596 | 31 |

这里测量的是并行基准的单位操作耗时，包含构造请求和记录响应，未经过真实网络。它不能直接给出线上延迟或 QPS。优化同时省去了正则编译和匹配位置收集。可以再加一个预编译正则的对照组，分辨两者的影响。

## 用 CLI 真实切换本地文件

默认运行 `go run ./20-deploy` 会清理临时演示目录。下面的命令会保留目录，方便检查两个版本。重复发布同一版本会失败。

```sh
dir=$(mktemp -d)
go build -o "$dir/app" ./17-pprof
go run ./20-deploy -root "$dir/releases" deploy v1 "$dir/app"
go build -o "$dir/app" ./19-metrics
go run ./20-deploy -root "$dir/releases" deploy v2 "$dir/app"
go run ./20-deploy -root "$dir/releases" rollback v1
go run ./20-deploy -root "$dir/releases" status
ls -l "$dir/releases"
```
