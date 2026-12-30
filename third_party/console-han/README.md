# Pathloom Console Han

The [embedded font](../../internal/chain/ui/console-han.woff2) is a renamed subset of **Noto Sans CJK SC Regular 2.004** from [Noto CJK](https://github.com/notofonts/noto-cjk), distributed under the separate [SIL Open Font License 1.1](LICENSE). The font remains under that license. It is excluded from restrictions specific to Pathloom source code.

The input was the Regular TTC from Ubuntu `fonts-noto-cjk` release `1:20240730+repack1-1build1`, collection index 2. The exact SHA-256 is pinned in [the offline build script](../../scripts/subset_cjk.py). FontTools 4.69.1 with WOFF support was used for this release. Run the script with the path to this TTC as its only argument if UI text changes. It reads the repository's public console strings only. It does not need user data or a running console.

Only interface characters are covered. Site-specific labels, arbitrary Chinese prose, Japanese and other text may still require device fonts. Latin text continues to use platform fonts. Browsers request the optional WOFF2 asset from the console origin when the selected range occurs. No third-party font service is contacted.

本字体仅覆盖控制台固定文案需要的部分字符，遵循独立的 SIL 开放字体许可证。站点自定义名称及其他文字仍可能依赖设备字体。构建脚本只读取公开项目源码，不读取实际设备、账户或控制台配置。
