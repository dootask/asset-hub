---
name: release-plugin
description: 发布 DooTask Asset Hub 插件新版本（打 tag 触发 CI 构建并发布到 Docker Hub 和 DooTask AppStore）。
---

# 发布 DooTask Asset Hub 插件

发布靠**推送 tag** 触发 `.github/workflows/release.yml`：构建 `linux/amd64,linux/arm64` 多架构镜像推到 Docker Hub `dootask/asset-hub`，再打包 `dootask-plugin/` 发布到 DooTask AppStore（appid `asset-hub`）。常规 push / PR 只跑 `ci.yml`（lint + test + build），不会发布；光 `git tag` 不 push 也不会。

发布公开且不可逆，**推 tag 前必须和用户确认版本号**；常规 git 操作（提交、推分支）可自行判断。

## 三个非踩不可的坑

**1. Tag 不带 `v` 前缀。** 版本号就是 `0.1.3` 这种纯数字。历史 tag 全是纯数字（`0.1.2`、`0.1.1`…）。workflow 监听 `tags: '*'`，带 `v` 也会触发，但 Docker 镜像 tag 由 `type=ref,event=tag` 取**原始 ref 名**——推 `v0.1.3` 会得到 Docker tag `v0.1.3`，破坏镜像排序、且和 AppStore 显示的版本对不上。

**2. 源目录永远叫 `dootask-plugin/1.0.0/`，是固定占位名，不随版本变。** 打包步骤在 runner 里 `mv 1.0.0 <tag>` 重命名成 tag 名再打包——所以 repo 里它必须一直叫 `1.0.0`，哪怕已发到 `0.1.9` 也别改名、别按版本号新建目录。repo 里一旦出现 `dootask-plugin/0.1.3/` 之类，`mv 1.0.0 0.1.3` 会因目标已存在而失败。改插件配置（菜单、`require_version`、环境变量字段）就改 `dootask-plugin/1.0.0/config.yml`。

**3. 版本号只增不重复。** AppStore 拒绝重复版本号，重发只能递增 patch（`0.1.2` → `0.1.3`）。误推的 tag 删了也撤不回已发布的 AppStore 版本。

## 发布前准备

1. 在 `main`、工作区干净、与 `origin/main` 同步；待发布的改动先提交推上去。
2. 确认 `ci.yml` 在最新提交上是绿的（推 tag 不重跑 lint/test，质量门禁靠 CI）——`gh run list --workflow=ci.yml --limit 3` 看最近一次 push 的结果。
3. 更新变更日志：`dootask-plugin/1.0.0/CHANGELOG.md` 和 `CHANGELOG_zh.md`（中英文各一份），写明本版改动。
4. **不要手改** `dootask-plugin/1.0.0/docker-compose.yml` 里的 `ASSET_HUB_VERSION` / `ASSET_HUB_RELEASED_AT`——这两项由 release workflow 在打包时自动注入。

## 发布流程

1. 看最新 tag：`git tag --sort=-creatordate | head`，按 SemVer 和用户确认下一个号（纯数字、只增）。
2. `git tag <版本号> && git push origin <版本号>`——推上去立即触发，没回头路。
3. 盯 Action：`gh run watch` 或 https://github.com/dootask/asset-hub/actions 。
4. 验证：Docker Hub `dootask/asset-hub` 出现新 tag；DooTask AppStore 里 `asset-hub` 插件版本已更新。

## 发布失败时

- **Docker 登录失败**：secret 名是 `DOCKER_USERNAME` / `DOCKER_PASSWORD`，多半过期或缺失。
- **AppStore 发布失败**：查 `dootask-plugin/1.0.0/config.yml`（尤其 `require_version`，当前要求 DooTask `> 1.4.81`）和 `DOOTASK_USERNAME` / `DOOTASK_PASSWORD`；也可能是版本号重复。
- **打包步骤 `mv` 报错**：repo 里多半混进了按版本号命名的目录（见坑 2），删掉只留 `1.0.0/`。

发布依赖 4 个 Repository Secrets（仓库 Settings → Secrets and variables → Actions）：`DOOTASK_USERNAME`、`DOOTASK_PASSWORD`、`DOCKER_USERNAME`、`DOCKER_PASSWORD`，由管理员一次性配置，本技能不负责设置；登录类报错时提醒用户检查。
