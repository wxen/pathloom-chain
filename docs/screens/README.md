# Mobile web console · 移动管理

[English overview](../../README.md) · [中文首页](../../README.zh-CN.md)

Screens use the local production UI and fictional gateways, permissions and usage. The phone view is 393 × 852 CSS pixels, rendered at 2×. These are browser examples. Actual deployment requires an authenticated HTTPS hub, and LAN edits require a separately paired connector.

所有界面由项目自身的网页渲染，使用虚构站点和设备数据。手机视口为 393 × 852 CSS 像素，按两倍比例输出。真实管理需要完成登录、站点登记和权限设置。

## Sign in and review · 登录和用量

<p align="center">
  <img src="login-phone-en.png" width="31%" alt="login · English">
  <img src="overview-phone-en.png" width="31%" alt="overview · English">
  <img src="credentials-phone-en.png" width="31%" alt="credentials · English">
</p>

<p align="center">
  <img src="login-phone-zh.png" width="31%" alt="login · 中文">
  <img src="overview-phone-zh.png" width="31%" alt="overview · 中文">
  <img src="credentials-phone-zh.png" width="31%" alt="credentials · 中文">
</p>

## Route and publish · 配置与复核

<p align="center">
  <img src="policy-phone-en.png" width="31%" alt="policy · English">
  <img src="lan-phone-en.png" width="31%" alt="lan · English">
  <img src="lan-rules-phone-en.png" width="31%" alt="lan-rules · English">
</p>

<p align="center">
  <img src="policy-phone-zh.png" width="31%" alt="policy · 中文">
  <img src="lan-phone-zh.png" width="31%" alt="lan · 中文">
  <img src="lan-rules-phone-zh.png" width="31%" alt="lan-rules · 中文">
</p>

## Compare changes · 保存前后的差异

<p align="center">
  <img src="lan-edit-phone-en.png" width="31%" alt="lan-edit · English">
  <img src="lan-review-phone-en.png" width="31%" alt="lan-review · English">
</p>

<p align="center">
  <img src="lan-edit-phone-zh.png" width="31%" alt="lan-edit · 中文">
  <img src="lan-review-phone-zh.png" width="31%" alt="lan-review · 中文">
</p>

Render from the repository root with `node scripts/capture-mobile.cjs /absolute/path/to/new-folder` after installing the test dependencies. This uses synthetic fixtures without account access.
