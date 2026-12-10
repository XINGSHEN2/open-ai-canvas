# MiniMax H3-Image（Gitee 云端）

给影策新增一个云端图片选项。不替换本地 H3-Image，不改默认模型、视频模型或公网中转。提示词和选中的参考图会发送给 Gitee，使用第三方账户额度。

| 输入 | 实际提交 | 已配置规格 |
| --- | --- | --- |
| 仅提示词 | `POST /v1/async/images/generations`，JSON | 1024×1024（默认）或 2048×2048；1 张，6 步，seed 0 |
| 提示词 + 一至两张参考图 | `POST /v1/async/images/edits`，multipart；每张图是同名 `image` 文件字段，按选择顺序提交 | 同上两档，1 张，6 步，seed 0 |

固定尺寸只传 `size`，不传 `width` 或 `height`。双参考图 1024 方图已实测：省略宽高可出图，[模型广场示例](https://moark.com/serverless-api?model=minimax-h3-image&operation=1106)中的两个零值会导致创建时 HTTP 400。其余参数为 `negative_prompt`（未提供负向需求时为空字符串）、`num_inference_steps=6` 和 `seed=0`。不附加通用 OpenAPI 的可选字段 `n`、`response_format`。受理时的 HTTP 200 不是生成成功；轮询 `status=failure` 时读取 `output.error.message`。

两种模式都使用上游模型 `minimax-h3-image`。这是本接入的能力范围，并非断言云端只支持方图。提示词限 1–2000 字符；只做有提示词的编辑，未开放蒙版、三张以上参考图、任意尺寸或透明背景。参考图大小按平台 32 MiB 上限预检；这不保证任意编码都被 Gitee 实际接受。对于平台资源，沿用资源归属和出站校验，服务端取文件后直传，既不把内网 URL 交给 Gitee，也不另传图床。

创建返回 `task_id`。轮询复用同一系统渠道的 Gitee 网关路径 `GET /api/v1/task/{task_id}`（[Moark 文档](https://moark.com/docs/openapi/v1)的服务路径是 `GET /v1/task/{task_id}`）。不跟随上游返回的任意任务 URL 转发凭据。按 `output.file_url` 取图，交给影策已有的下载及资源保存流程；上游链接只保留一天。没有图片地址不能算成功。

## 安装

1. 在此目录运行 `python3 package.py` 生成 `gitee-h3-image.yingce-plugin`。包里只有协议和说明，不含代码、密钥或测试素材。
2. 在网站主机（或指向网站的 SSH 本机端口转发）中运行 `python3 install.py` 做预检。交互输入**影策**管理员账号，密码不回显。脚本只连接 `127.0.0.1`，不读取 Gitee Key，不直接访问数据库。
3. 若沿用已部署 Gitee 视频模型的计费方式（平台 0 积分，上游账号按量计费），运行 `python3 install.py --apply --provider-billed`。可用 `--channel "已有渠道的完整名称"` 或 `--port 3000`。脚本只新增插件和该渠道的一条图片模型，不改变现有渠道、Key、本地模型、视频路由或排序。遇到冲突不覆盖，中断后可重新预检。
4. 也可由管理员在「插件中心」上传并启用插件，在现有 Gitee 系统渠道按 `model.json` 新增**图片**模型。平台型号 `minimax-h3-image-gitee` 与上游型号 `minimax-h3-image` 不要填反。系统渠道是当前创作目录的数据源；无需创建第二个渠道或复制 Key。若需要其他站内定价，走后台定价，不使用上述 0 积分安装开关。

已有 1.0.1 的部署先上传新插件，再仅将该图片模型的参考图上限设为 2；无需编辑整个渠道。插件与渠道配置热加载，不需要重启 H3 或整站。插件只使用系统渠道现有的主凭据；仅装此插件不会扩展宿主中限视频使用的备用 Key 规则。失败的编辑不会降级为没有参考图的文生图。

## 验收和停用

- 安装器以 `/api/model-catalog/available` 检查两种模式、两档尺寸，**不提交计费请求**。自测时分别从创作入口提交一条文生图、用合成参考图提交一条编辑，确认任务终态、实际像素、普通用户刷新后作品仍可查看和下载。不要以目录可见或模拟响应代替实测。
- 如需停用，先在渠道管理中停用新增图片模型，等其在途任务结束，再停用插件。不要停用整个 Gitee 渠道。
- 机器可读规范：[Moark OpenAPI](https://moark.com/v1/yaml)，条目 `/async/images/generations`、`/async/images/edits`、`/task/{task_id}`。
