# DeepSeek 与自建在线中英翻译

以下操作由 CCBox 服务运维人员在运行 ccbox-license 的 Linux 主机完成。终端用户沿用已登录的 CCBox 账户。无需安装插件、下载翻译模型或配置 API 密钥。

## 配置主模型和回退

1. 先按下文部署并探测 LibreTranslate。授权服务需要 `CCBOX_LIBRETRANSLATE_URL=http://127.0.0.1:5500`。仅允许本机回环端口。
2. 通过服务器的密钥管理工具把 `CCBOX_DEEPSEEK_API_KEY` 注入 **ccbox-license 进程**。也可在 `serve STATE KEY` 的私有状态目录中放置 `STATE/deepseek.key`，由服务账户独占读取，Linux 使用 0600 权限。环境变量优先。备份状态目录时按含敏感凭据处理。使用独立密钥并设置预算监控。不要放入仓库、镜像、客户端、命令行、日志或 LibreTranslate 容器。仅授权服务需要出站 HTTPS 访问 `api.deepseek.com`。反向代理须透传 `X-CCBox-Translation`。
3. 更新并重启授权服务。带有 `X-CCBox-Translation: deepseek` 的新版翻译请求使用 [DeepSeek Flash](https://api-docs.deepseek.com/) 的非思考模式。主模型限时 5.5 秒。超时、限流、鉴权失败或无效译文会尝试一次自建 LibreTranslate，总时限 9 秒。客户端取消时不重试。无标记的旧客户端继续使用原本的本地模型。
4. 用虚构中英句子验收两个方向。对照 DeepSeek 用量和本机服务请求计数确认主通道实际生效。在隔离环境模拟主通道失败验证回退。仅检查界面有译文无法区分两条通道。可单独运行 `TestLiveDeepSeek` 测试主模型，测试进程需要临时注入独立的 `CCBOX_TEST_DEEPSEEK_KEY`。
5. 运行 `ccbox-license check-translation STATE` 可在授权服务相同的环境中分别探测两种模型的两个方向。探测只发送固定短句，不使用账户，会产生少量 DeepSeek 用量。回滚时移除主密钥的环境变量和私有文件并重启授权服务，保留回环翻译配置。需要完全停用时，另清除所有翻译相关变量并重启。不改账户账本。

## 授权服务由 Docker 运行

授权容器内的回环地址仅在其网络命名空间内有效。此时使用以下步骤，跳过后面的宿主机配置。镜像构建需要 BuildKit，会预热两个方向的分句模型，并在无外网的构建层实际翻译。仅检查语言列表无法发现首次请求缺少模型的问题。

1. 在本目录执行 `docker build -t ccbox/libretranslate:1.11.0-141 .`。构建上下文只应包含本目录的部署文件，不要将密钥、账户文件或备份放入其中。
2. 更新账户程序前保存旧容器配置，停服备份完整状态目录。沿用原有账户容器的镜像、启动参数、支付配置、挂载、网络及反代名称，使用新版程序并增加 `CCBOX_LIBRETRANSLATE_URL=http://127.0.0.1:5500`。避免两个授权进程同时写入账本。确认账户接口及商品目录恢复，核对两个支付通道的开关。
3. 将环境变量 `LICENSE_CONTAINER` 指向运行中的授权容器名称，使用独立翻译容器共享其网络。无需发布端口或改动反代。

```sh
docker run -d --name ccbox-libretranslate-141 --restart unless-stopped \
  --network "container:${LICENSE_CONTAINER:?}" --cap-drop ALL \
  --security-opt no-new-privileges --cpus 2 --memory 2g --pids-limit 180 \
  --log-opt max-size=5m --log-opt max-file=2 \
  --health-cmd="python probe.py --port 5500 --health" \
  --health-interval=30s --health-timeout=10s --health-start-period=60s --health-retries=4 \
  --entrypoint libretranslate ccbox/libretranslate:1.11.0-141 \
  --host 127.0.0.1 --port 5500 --load-only en,zh --disable-web-ui \
  --disable-files-translation --char-limit 1600 --threads 4
```

4. 服务就绪后执行 `docker exec ccbox-libretranslate-141 python probe.py --port 5500`，确认两个方向均成功。另从授权进程网络内运行下方检查，确认新进程访问的回环地址正确。公网对 `POST /v1/account/translate` 的未登录请求应返回 401，已登录测试账户应可双向翻译。

```sh
pid=$(docker inspect -f '{{.State.Pid}}' "${LICENSE_CONTAINER:?}")
sudo nsenter -t "$pid" -n python3 probe.py --port 5500
```

5. 每次重启授权容器后复核上述探针。更换授权容器时，需将翻译容器重新创建并绑定新容器的网络命名空间。回退时先停翻译和新授权容器，恢复旧容器原名，沿用当前账本启动旧服务，复查账户与支付开关。不要回写旧账本。

## 授权服务由宿主机 systemd 运行

1. 先按 [授权服务说明](../README.md) 更新包含 `POST /v1/account/translate` 的 ccbox-license。保留原有签名密钥、配置与账本。确认反向代理透传此路径和 Authorization，禁用请求与响应正文日志。不要开放 LibreTranslate 端口。
2. 在本目录构建并启动独立服务。构建阶段会下载 Python 包与两个中英模型。确保 Docker Compose 支持 `--wait`。

```sh
docker compose up -d --build --wait
docker compose exec -T libretranslate python probe.py
```

3. 两个方向的探针均成功后，安装服务配置并在维护窗口重启授权服务。这里假定授权服务由系统的 systemd 管理。其他部署方式请把同名环境变量传给同机授权服务进程。

```sh
sudo install -D -m 0644 ccbox-translation.conf /etc/systemd/system/ccbox-license.service.d/ccbox-translation.conf
sudo systemctl daemon-reload
sudo systemctl restart ccbox-license.service
```

4. 用测试账户验证登录、输入预览、发送、英文回复译文和关闭翻译。确认普通浏览器与配对手机不能调用受信任工作台接口。确认服务未启用、网络故障或超时时保留草稿，不自动重发。
5. 若需暂停服务，将此配置中的环境变量留空，再重新加载并重启授权服务，最后运行 `docker compose stop`。翻译失败不会转到公共服务。不要恢复旧的账户账本。

LibreTranslate 仅允许回环地址，建议在独立受控主机执行，避免非受信本地用户占用端口。默认每账户每分钟 120 次、每来源 IP 每分钟 600 次、并发 4 个请求、单次最多 1600 个字符。监控 429、503、内存与响应耗时，生产容量需按实际负载验证。此处自建 [LibreTranslate](https://github.com/LibreTranslate/LibreTranslate) 1.11.0 为独立进程，发布前核对其 AGPL-3.0 及模型相关许可。
