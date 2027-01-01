# Oxylabs ISP on a fixed assignment

[简体中文](oxylabs.zh-CN.md) · [Server and device guide](nodes.md)

Use **Exits → Add exit → Oxylabs ISP** in a hub built with this preset. Enter the complete HTTPS endpoint displayed for your assigned IP in the supplier's proxy list. The dedicated self-service form uses `disp.oxylabs.io`. The shared ISP form uses `isp.oxylabs.io`. Both require the specific fixed proxy port shown for the assignment. Port 8000 selects a rotating pool and is rejected. Port 8001 is only an example. Review assignments again after plan changes. [Proxy list](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/proxy-list) · [Product comparison](https://oxylabs.io/products/isp-proxies)

1. Use a server you control. Enroll only its intended, dedicated source in the provider's [IP authorization settings](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/whitelisting-ips). Leave both authentication fields empty for this method. Anyone who can originate traffic through an authorized host may be able to consume its plan.
2. Give the exit a label and a unique internal ID. Choose the assigned HTTPS endpoint and keep TLS verification enabled. Only HTTP CONNECT inside [verified TLS](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/protocols) is supported by the preset. A control panel save does not order, renew or refresh a provider product.
3. Enable the exit and run one manual check against the operator's own HTTPS health page. A successful check establishes reachability for that destination only. Compare the assigned address and region separately.
4. Make a separate policy with a final rule such as `MATCH,office-isp`, using the actual exit ID. Issue a distinct credential per device. Client rules take effect only for traffic sent to that client. Configure explicit failure handling for unsupported UDP. No server-side retry through a different exit is performed.
5. Pausing a Pathloom credential and stopping billing are separate operations. Review [daily per-IP billing](https://developers.oxylabs.io/dashboard/managing-ip-products) and [provider restrictions](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/restricted-targets).

## Compatibility

The API accepts `provider=oxylabs` with `transport=tls`. The server persists the existing generic HTTPS representation. The new editor recognizes the exact assigned host and port and displays the preset on reload. Existing generic TLS records retain their credentials and policies. An older editor displays them as **Other provider**. A submitted endpoint cannot include user info, path, query or a rotating pool port. This validation cannot verify that an account owns a specific assignment or that a provider will keep an IP indefinitely.

Offline tests cover invalid transport, malformed hosts, fixed-port selection, the existing encrypted-state reader, live fixture reload, and a failed dial with no additional network attempts. The test for old and new records uses synthetic credentials. It never requires a provider account.
