# CCBox 1.4.0 微信 Native 支付

仅供普通商户直连。仅授权服务访问微信支付。桌面端收到订单号和 PNG 付款码，不持有商户凭据。默认关闭，关闭时不注册通知路由。隔离模拟服务不读取微信配置。只有自营 7 天和 30 天软件授权可以支付，金额来自下单时保存的商品快照。激活码仍可独立兑换。

## 上线前

1. 确认普通商户的 Native 权限、交易限额和实际软件授权销售场景。确定由该业务使用且仍有效的已绑定 AppID。先核对同一商户号下其他系统的公钥验签兼容性。不要重置已有密钥或更改其他应用配置。
2. 保留当前授权签名密钥和状态目录，停服备份整个状态目录，尤其是授权账本和 `shop/orders.sqlite`。只运行一个授权服务实例。避免在同一目录混用新旧进程。使用当前版本默认构建的 `ccbox-license`，不使用测试二进制。
3. 在服务器上创建仅服务用户可访问的目录，建议权限 0700，文件 0600。下列路径均为示例。证书和对应私钥来自同一份商户证书，证书序列号由程序提取。微信支付公钥及其 ID 取自商户平台的管理公钥页面。APIv3 密钥文件内容为已经设置的 32 个英文字母或数字，可以有末尾换行。勿将密钥写入环境变量、客户端、仓库、截图或日志。
4. 在公开 HTTPS 服务上单独转发 `POST /v1/payments/wechat/notify` 到授权服务。已有账户路径通常不覆盖此地址。保留原始请求体和全部 `Wechatpay-` 请求头，不重定向，不经过登录页面或验证码挑战，不记录正文、签名或二维码。确认服务器时钟同步，允许出站访问 `api.mch.weixin.qq.com:443`。不需更改 JSAPI 授权目录。

示例 Caddy 配置放在对应站点块内，与原有代理规则共存。使用容器时改成内网服务地址。

```caddyfile
@wxNative {
    method POST
    path /v1/payments/wechat/notify
}
reverse_proxy @wxNative 127.0.0.1:8791
```

## 服务端参数

示例 `/etc/ccbox-license/wechat.env` 只含标识及文件路径。替换占位符后，先保持开关为 0。systemd 可通过独立的服务覆盖文件加载 `EnvironmentFile=/etc/ccbox-license/wechat.env`，避免覆盖原有的管理员和授权设置。

```ini
CCBOX_WECHAT_ENABLED=0
CCBOX_WECHAT_BUYER=REPLACE_WITH_CCBOX_USER_ID
CCBOX_WECHAT_MCHID=REPLACE_WITH_MERCHANT_ID
CCBOX_WECHAT_APPID=REPLACE_WITH_BOUND_APPID
CCBOX_WECHAT_PUBLIC_KEY_ID=REPLACE_WITH_PUB_KEY_ID
CCBOX_WECHAT_NOTIFY_URL=https://ccbox.org/v1/payments/wechat/notify
CCBOX_WECHAT_PRIVATE_KEY_FILE=/etc/ccbox-license/wechat/apiclient_key.pem
CCBOX_WECHAT_CERT_FILE=/etc/ccbox-license/wechat/apiclient_cert.pem
CCBOX_WECHAT_PUBLIC_KEY_FILE=/etc/ccbox-license/wechat/pub_key.pem
CCBOX_WECHAT_API_V3_KEY_FILE=/etc/ccbox-license/wechat/apiv3.key
```

首次验收将 `CCBOX_WECHAT_BUYER` 设为单个 CCBox 测试账户的完整用户 ID。进入管理端用户详情，点击“复制用户 ID”获取 32 位小写十六进制编号。不要使用用户名、列表中的缩写或微信 ID。该限制由服务端对已登录账户执行，其他账户仍可查询历史订单和兑换激活码。缺失或格式错误时渠道关闭。收窄范围不会撤销已生成的付款码，通知和查单继续处理。

以服务用户身份、在与服务相同的环境变量下运行 `ccbox-license check-wechat`。这个命令忽略收款开关，离线检查参数格式、私密文件权限、证书期限、私钥配对以及 SDK 初始化，不监听端口、不写账本、不联网。它不能确认商户权限、密钥是否与平台一致或回调可达性。

## 验收与撤回

- 如需只暂停微信新收款，使用支持 `paused` 的版本，保持 `CCBOX_WECHAT_ENABLED=1`，将 `CCBOX_WECHAT_BUYER=paused` 后重启授权服务。确认匿名和已登录商品接口均未开放微信，支付宝仍可用，微信通知路由对未签名请求返回 401，历史订单继续查单。旧版本请先用同版本的 `check-wechat` 核实是否支持该值。不能解析该值的版本会停用整个微信渠道。
- Native 产品已开通仍可能收到 `403 NO_AUTH`。用请求编号向微信核实原因。如提示商家收款受限，由超级管理员在微信支付商家助手的经营账户处理限制。先用单一验收账号核实正式下单、到账和售后，再恢复公开收款。不得用切换商户、借用其他应用或重置密钥处理收款限制。
- 只有首次预下单的拒绝应答通过微信验签，且没有发码、通知或查单记录时，才解除渠道绑定并记录 `wechat_prepay_denied` 事件。超时、验签失败、重试结果不明时保留原渠道和订单号。对于从未发码且无通知和流水的订单，只接受验签通过、商户和订单号匹配的微信关单结果中的空 AppID。付款、退款和已发码订单仍需严格匹配 AppID。

- 使用测试密钥和本地签名响应验证 `go test ./cmd/ccbox-license ./internal/license ./internal/payment`、桌面模拟支付和 `ui/scripts/wechat-native-smoke.mjs`。不要用真实密钥跑测试。
- 只有在获准进行真实收款并准备好对账和退款流程后，才可在受控环境中将开关设为 1 并重启服务。单账户验收也会产生真实扣款。仅在完成验收并决定公开收款后，才将 `CCBOX_WECHAT_BUYER` 改为 `all` 并重启。无效配置会关闭微信渠道并记录提示，激活码仍可用。检查已登录验收账户订单接口的 `wechat_payments` 和商城暂停状态（单账户模式下匿名目录返回 false），不能仅依赖 `/healthz`。
- 放量前必须验证真实微信下单、手机扫码、账单商户名和金额、通知到达、签名及解密、服务器查单、授权同步、关单、重复通知和人工退款处理。真实退款 API 尚未开放。商户后台退款不会自动撤销已发放的授权，需专人逐笔核对，保留后续续费和激活码权益。
- 已验签、解密的成功通知只唤醒订单核对。持久化成功后返回 204。失败返回非 2xx。独立任务按订单号查单补偿。只对签名有效、渠道与订单匹配且在有效期内支付的订单发放授权。重复通知不重复加时。订单过期后收到的有效期内付款仍可恢复。关注管理端的“待人工复核”和“交付中”，用商户订单号、微信流水和商户账单逐笔核对。异常明细保存在 `native_attempts.review_detail`，不在客户端显示。
- 暂停新交易先在商城设置暂停下单，已发出的二维码仍可能被支付。保持回调与查单运行，待所有在途交易核对完毕后再关闭环境开关。切换商户或 AppID 前检查 `SELECT count(*) FROM native_attempts WHERE closed=0;`。不删除历史记录，不用旧备份覆盖新交易。

参考[微信 Native 下单](https://pay.wechatpay.cn/doc/v3/merchant/4012791877)、[通知规范](https://pay.wechatpay.cn/doc/v3/merchant/4012791882)和[微信支付 Go SDK](https://github.com/wechatpay-apiv3/wechatpay-go)。

## RC2 核账与恢复

- 真实支付默认关闭。仅在启用微信后，工作进程才会执行微信查单。支付宝由[独立开关](alipay-page.md)控制。模拟订单继续走独立测试库。
- 微信预付已开始的订单到期后进入“支付核对中”。查单或关单超过到期后 24 小时仍未确认时，系统停止定时重试，保留商户绑定和订单。经验证的支付通知或所有者点击“重新查单”会再次调度。身份、金额、支付时间或流水异常单继续隔离。
- 已支付订单在交付约 24 小时后开始按日轮询核对，每 30 秒最多四笔。失败约一小时后重试。按“对账异常”筛选并检查服务日志，商户切换前先处理完旧商户售后。此核对只覆盖本地已知订单。每日下载商户平台交易账单，按商户订单号、微信交易号、实付前订单金额及退款单号核对本地订单和退款，单边账或不一致时暂停新交易，复核原始记录，不手改数据库。
- 需要退款时先在商户平台处理。所有者在后台订单中点“核销退款”，输入商户退款单号。系统用原商户签名查退款，只受理单笔已成功的全额退款，核对原交易、订单、金额、币种及时间。仅撤销本单的剩余时长。核销中断，用同一单号重试。已签发的离线凭证按原有效期到期。
- 部分退款、多次退款、账本记录不全或之后有人工扣期，保留人工复核，不自动扣减。结合用户授权事件和商户凭证确认差额，经复核后用现有人工调整功能处理并留存工单。不得以其他订单或激活码权益冲抵。
