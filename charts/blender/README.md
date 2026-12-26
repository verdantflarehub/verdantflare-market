# Blender Chart 当前源码与交付状态

## 1. 当前交付范围

应用名为 `blender`，版本和管理镜像以 [Chart.yaml](Chart.yaml) 为准。管理服务通过已授权的实例目录提供 `blender.budget`，查询不创建会话或启动 Worker。GPU Worker 由 Station Runtime 管理，应用 Chart 仅更新管理服务。

Station、组织和安装标识由目标环境注入。升级前核对现有 PVC、实例管理配置、观测开关及写回名单。保留原卷，禁止将现场写回名单放入通用默认值。核对 Studio 支持 23 项实例目录和桌面端固定摘要后再切换。旧版只接受 20 项目录，无法直接配套新管理服务。

## 2. 本地静态检查

```bash
helm lint charts/blender
helm template blender charts/blender --namespace verdantflare-app
```

静态渲染仅供核对模板。通过 Hub 和 Station 受管流程安装与升级，复核实际版本、网络策略、实例权限及预算工具。
