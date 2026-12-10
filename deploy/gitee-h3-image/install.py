"""Add one image model to an existing system channel via authenticated loopback HTTP."""
import argparse
import getpass
import http.cookiejar
import json
import sys
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import quote, urlencode
from urllib.request import HTTPCookieProcessor, HTTPRedirectHandler, ProxyHandler, Request, build_opener

ROOT = Path(__file__).resolve().parent
PLUGIN = "gitee-h3-image"
MODEL = "minimax-h3-image-gitee"


class StopRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Admin:
    def __init__(self, port):
        self.api = f"http://127.0.0.1:{port}/api"
        self.opener = build_opener(ProxyHandler({}), StopRedirect(), HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def call(self, path, body=None, *, raw=False):
        media_type = "application/zip" if isinstance(body, bytes) else "application/json"
        data = body if body is None or isinstance(body, bytes) else json.dumps(body).encode("utf-8")
        request = Request(self.api + path, data=data, headers={"Content-Type": media_type})
        try:
            with self.opener.open(request, timeout=25) as response:
                content = response.read()
        except HTTPError as exc:
            raise RuntimeError(f"{request.get_method()} {path.split('?')[0]}: HTTP {exc.code}") from None
        if raw:
            return content
        message = json.loads(content)
        if message.get("code") != 0 or not isinstance(message.get("data"), dict):
            raise RuntimeError(f"{path.split('?')[0]}: 平台拒绝请求；请查看后台日志")
        return message["data"]


def install(api, channel_name, apply, package, profile):
    # Admin list is filtered on the server; never read secret detail endpoints,
    # echo a channel object, modify channel settings or touch another model.
    channels = api.call("/admin/channels?" + urlencode({"keyword": channel_name, "page": 1, "pageSize": 100}))["channels"]
    matches = [c for c in channels if c.get("name") == channel_name and c.get("scope") == "system"
               and c.get("baseUrl", "").rstrip("/") == "https://ai.gitee.com" and c.get("enabled") is True]
    if len(matches) != 1:
        raise RuntimeError("未找到唯一、启用、地址为 https://ai.gitee.com 的指定系统渠道；没有修改渠道")
    cid = quote(matches[0]["id"], safe="")
    model_path = f"/admin/channels/{cid}/models"
    models = api.call(model_path)["models"]
    if not any(m.get("protocol") == "gitee-h3-video" for m in models):
        raise RuntimeError("该渠道没有既有 Gitee H3 视频协议，停止以免写错渠道")
    current = next((m for m in models if m.get("modelKey") == MODEL), None)
    if current and (current.get("protocol") != PLUGIN or current.get("providerModelKey") != profile["providerModelKey"]
                    or not current.get("enabled")):
        raise RuntimeError("同名模型已存在但被停用或配置不同；不覆盖")
    plugins = api.call("/admin/plugins")["plugins"]
    record = next((r for r in plugins if r.get("manifest", {}).get("id") == PLUGIN), None)
    if record and (record.get("status") != "enabled" or api.call(f"/plugins/{PLUGIN}/package", raw=True) != package):
        raise RuntimeError("同名插件已有不同内容或未启用；不覆盖，请由管理员确认")
    if not apply:
        print(f"预检：插件{'已安装' if record else '待安装'}，图片模型{'已存在' if current else '待新增'}；没有提交生成或修改配置。")
        return
    if not record:
        api.call("/plugins", package)
    providers = api.call("/plugins/catalog?scope=admin.system-channel&capability=image")["providers"]
    if not any(p.get("id") == PLUGIN and p.get("enabled") for p in providers):
        raise RuntimeError("图片协议未在插件目录启用，未写入模型；可在插件中心启用后重跑")
    if not current:
        api.call(model_path, profile)
    for count, operation in [(0, "text_to_image"), (1, "image_to_image"), (2, "image_to_image")]:
        for size in profile["capabilityConfig"]["image"]["size"]["values"]:
            result = api.call("/model-catalog/available", {
                "capability": "image", "operation": operation, "inputs": {"image": count},
                "options": {"size": size, "count": 1},
            })
            if not any(m.get("modelKey") == MODEL and m.get("protocol") == PLUGIN and m.get("available")
                       for ch in result["channels"] if ch.get("id") == matches[0]["id"] for m in ch["models"]):
                raise RuntimeError(f"配置已保存，但创作目录未将 {operation}/{size} 标为可用；勿重复创建，请检查定价和能力")
    print("六种组合已在创作模型目录可用；本检查没有调用上游生成。")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--port", type=int, default=3000, help="网站本机端口；不会连接其他主机")
    p.add_argument("--channel", default="Gitee H3", help="已有 Gitee 视频渠道的完整名称")
    p.add_argument("--apply", action="store_true")
    p.add_argument("--provider-billed", action="store_true", help="同意平台不扣积分、第三方账号按实际用量计费")
    args = p.parse_args()
    if not 0 < args.port < 65536 or (args.apply and not args.provider_billed):
        p.error("端口须为 1–65535；写入需同时指定 --apply --provider-billed")
    profile = json.loads((ROOT / "model.json").read_text(encoding="utf-8"))
    if (profile.get("modelKey"), profile.get("providerModelKey"), profile.get("protocol"),
        profile.get("capability"),profile.get("unitPriceMicrocredits"),profile.get("priceConfigured")) != (
        MODEL, "minimax-h3-image", PLUGIN, "image", 0, True):
        raise RuntimeError("模型配置与本安装器不一致，停止")
    package = (ROOT / (PLUGIN + ".yingce-plugin")).read_bytes()
    api = Admin(args.port)
    if not sys.stdin.isatty():
        raise RuntimeError("请在交互式终端运行，管理员密码只从不回显的终端读取")
    api.call("/auth/login", {"username": input("影策管理员用户名：").strip(), "password": getpass.getpass("影策管理员密码：")})
    try:
        install(api, args.channel, args.apply, package, profile)
    finally:
        api.call("/auth/logout", {})


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, URLError, OSError, ValueError, KeyError) as exc:
        sys.exit(f"安装未完成：{exc}")
