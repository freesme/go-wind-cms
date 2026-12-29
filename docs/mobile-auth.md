# RaRMobile 账号接入

RaRMobile 是单独的 Flutter 工程。RaRCMS 维护 App API、Core 和管理后台。GoLand 的 `CMS - All` 会同时启动三个 Go 服务，客户端只需请求 App API，开发机地址为 `http://127.0.0.1:6700/app/v1`。

## 注册并登录

1. 请求 `POST /register`，JSON 包含 `username` 和 `password`，可选 `email`。成功后返回 `userId`。注册只建立用户名凭证，邮箱作为个人资料保存。
2. 请求 `POST /login`，JSON 包含 `grant_type`（值为 `password`）、`username` 和 `password`。成功后使用响应中的 `access_token`。账号启用两步验证时，先按返回的 `mfa_operation_id` 完成第二步验证。
3. 携带 `Authorization: Bearer <access_token>` 请求 `GET /me` 读取个人资料。
4. 请求 `POST /logout` 时使用同一认证头并发送空 JSON 对象。当前退出会撤销该用户在 App 端的全部会话。

注册和登录都不需要 `tenant_code`、指定域名或 `client_type`。服务端固定使用 App 身份，传入租户编号不会切换账号范围。用户名允许 3 至 20 个英文字母、数字或下划线。新密码至少 6 个字符，UTF-8 编码后最多 72 字节，不能全是空白。

密码字段沿用原接口约定。将 UTF-8 密码按项目现有的 AES-CBC 约定处理，再用标准 Base64 编码。注册和登录使用相同格式。可参考 [Go 端调用示例](../backend/app/app/service/internal/service/app_account_test.go)。实际联网使用 HTTPS。注册路由在 [REST 服务](../backend/app/app/service/internal/server/rest_server.go) 里单独挂载，当前生成的 App OpenAPI 未收录它。

## 权限与升级

首次启动新版 Core 会为新库和已有库补齐 `sys:access_app` 和受保护角色 `platform:app_user`。角色绑定按权限代码定位，已有角色的权限不会因重启被重置。若注册角色被停用、缺少授权或绑定了额外权限，系统拒绝注册，避免创建无法使用的账号或给普通用户分配后台权限。

平台账号沿用数据库中的 `tenant_id = 0`，无需创建租户记录。原有租户账号不会自动合并为平台用户。后台登录仍检查 `sys:access_backend`，其角色、菜单和数据权限保留。需要让原有平台账号使用 App 时，在后台为它分配带有 `sys:access_app` 的有效角色。

此变更只调整 App 认证。CMS 的公开内容仍按原有站点规则处理。
