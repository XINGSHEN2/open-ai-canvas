"""Offline administrator API fixture. Never signs in to a real system."""
import json
import unittest
from contextlib import redirect_stdout
from io import StringIO

from install import MODEL, PLUGIN, ROOT, install


class API:
    def __init__(self):
        self.ch = {"id": "fixture", "name": "Gitee H3", "scope": "system", "enabled": True, "baseUrl": "https://ai.gitee.com"}
        self.models = [{"modelKey": "existing-video", "protocol": "gitee-h3-video"}]
        self.plugins = []
        self.archive = None
        self.writes = []
        self.probes = set()

    def call(self, path, body=None, *, raw=False):
        if path.startswith("/admin/channels?"):
            return {"channels": [self.ch]}
        if path == "/admin/channels/fixture/models":
            if body is not None:
                self.writes.append("model")
                self.models.append(body)
            return {"models": self.models}
        if path == "/admin/plugins":
            return {"plugins": self.plugins}
        if path == "/plugins":
            self.writes.append("plugin")
            self.archive = body
            self.plugins = [{"manifest": {"id": PLUGIN}, "status": "enabled"}]
            return {}
        if path == f"/plugins/{PLUGIN}/package" and raw:
            return self.archive
        if path.startswith("/plugins/catalog?"):
            return {"providers": [{"id": PLUGIN, "enabled": bool(self.plugins)}]}
        if path == "/model-catalog/available":
            self.probes.add((body["inputs"]["image"], body["options"]["size"]))
            return {"channels": [{"id": "fixture", "models": [{**self.models[-1], "available": True}]}]}
        raise AssertionError(f"unexpected endpoint {path}")


class InstallerTest(unittest.TestCase):
    def setUp(self):
        self.api = API()
        self.profile = json.loads((ROOT / "model.json").read_text(encoding="utf-8"))

    def run_installer(self, write):
        with redirect_stdout(StringIO()):
            install(self.api, "Gitee H3", write, b"fixture-plugin", self.profile)

    def test_dry_run_and_retry_do_not_overwrite(self):
        self.run_installer(False)
        self.assertEqual(self.api.writes, [])
        self.run_installer(True)
        self.run_installer(True)
        self.assertEqual(self.api.writes, ["plugin", "model"])
        self.assertEqual(self.api.models[0]["modelKey"], "existing-video")
        self.assertEqual(self.api.probes, {(n, s) for n in (0, 1, 2) for s in ("1024x1024", "2048x2048")})

    def test_existing_different_package_or_model_not_overwritten(self):
        self.api.models.append({"modelKey": MODEL, "protocol": "openai-image", "enabled": True})
        with self.assertRaises(RuntimeError):
            self.run_installer(True)
        self.api.models.pop()
        self.api.plugins = [{"manifest":{"id":PLUGIN},"status":"enabled"}]
        self.api.archive = b"other-version"
        with self.assertRaises(RuntimeError):
            self.run_installer(True)
        self.assertEqual(self.api.writes, [])

    def test_unexpected_channel_rejected_before_writes(self):
        self.api.ch["baseUrl"] = "https://example.org"
        with self.assertRaises(RuntimeError):
            self.run_installer(True)
        self.assertEqual(self.api.writes, [])


if __name__ == "__main__":
    unittest.main()
