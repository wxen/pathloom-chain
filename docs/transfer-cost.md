# How to measure transfer costs

[简体中文](#核对实际转发成本) · [Node manager](nodes.md) · [Test source](../internal/chain/transfer_cost_test.go)

A file passes through two network links. When the origin sends a file to the hub, the hub receives that file and forwards it to the client. For a successful large transfer let `S` be the combined application bytes in both directions.

| Counter | Approximate amount | Limitations |
| --- | ---: | --- |
| Single credential | `S` | The relay debits after reading and before writing. A failed write, a retry or an application downloading twice can change totals. |
| Provider charges outbound only | `S` | Public traffic between services and provider rules can differ. |
| Provider charges both directions | `2S` | Client-facing and origin-facing transfer both count. |
| Larger of inbound and outbound | `S` | Check the provider's measurement window and directions. |
| Network interfaces on a workstation | Varies | One payload may cross multiple interfaces. Summing a VPN interface and its physical uplink can duplicate traffic. |

These estimates assume every transfer crosses the billed boundary, with no packet overhead, retries, other applications or bundled data. A server forwarding through an upstream still incurs its own incoming and outgoing traffic. An additional relay after an expensive server does not remove its transfer bill. Compare the actual included amount, overage block, calendar boundary, region, setup charge and service terms. Machine and credential lifetimes can differ from billing periods.

## Reproduce the accounting check

From a checked-out source tree with the documented Go dependencies already installed, run:

```sh
GOPROXY=off go test -run '^TestTransferCost$' -count=1 -v ./internal/chain
GOPROXY=off GOMAXPROCS=1 PATHLOOM_TRANSFER_TRIAL=full go test -run '^TestTransferCost$' -count=3 -v ./internal/chain
```

The default uses 1 MiB per case. Full mode uses 256 MiB per case with one or four parallel connections and checks each stream's length and checksum. A temporary service uses a throwaway test identity. The device connects over TCP loopback with a validated test certificate. A fixed memory pipe supplies the data. All trial data stays local. No packet capture, external connection or production configuration is required. The optional full run generates local CPU work. Do not run it during a busy period.

- `payload` counts the synthetic origin bytes. `debit` is the credential counter for the entire case. The test requires exact agreement.
- `tlsStream` sums the two directions below TLS at the client socket. It includes the handshake, protocol setup and encrypted records. TCP/IP headers, link framing, transport retransmissions and actual ISP transport are outside this counter.
- `elapsed_us` includes the client, hub and synthetic origin on the same machine. It does not predict a subscriber's latency or wide-area throughput.

Use separate credentials when devices must be distinguished. An account name is an administrative label. The account’s lifetime counter, current session count and last activity do not provide a historical list of sources or websites. Keep site-specific reports private.

## 核对实际转发成本

同一份文件进入中转服务器一次，又从服务器发出一次。业务凭据通常记录一次文件数据，收发合计的云套餐则通常消耗接近两倍。若仍把高价服务器放在每次传输的必经路径上，再接一台廉价服务器无法免去前者的流量费。比较时需要固定同样的有效传输量，再按实际地区、计量方向、额外流量包、账期和税费换算。

上面的第一条命令运行轻量测试，第二条在本机以一个 Go 调度线程并发执行单流和四流样例。每组总量 256 MiB，并校验每条连接的长度和校验值。业务量 `payload` 与凭据扣量 `debit` 应完全相同。`tlsStream` 只计客户端到服务器侧的 TLS 流，包括握手和初始协议，不计公网分组、丢包重传或真实 ISP 连接。这个实验不需要个人配置或业务凭据，也不能替代实地线路验收。
