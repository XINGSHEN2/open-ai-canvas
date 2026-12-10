"""Build the declarative Yingce plugin. The archive contains no executable or credentials."""
import argparse
import json
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parent


def build(output):
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    doc = (ROOT / "README.md").read_text(encoding="utf-8")
    manifest["documentation"] = doc
    entries = {"manifest.json": json.dumps(manifest, ensure_ascii=False, indent=2), "README.md": doc,
               "docs/interface.md": doc}
    with ZipFile(output, "w") as archive:
        for name, contents in entries.items():
            info = ZipInfo(name, date_time=(2020, 1, 1, 0, 0, 0))
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            archive.writestr(info, contents.encode("utf-8"), compress_type=ZIP_DEFLATED)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=ROOT / "gitee-h3-image.yingce-plugin")
    parser.add_argument("--bundle", type=Path, help="also build an operator kit with the installer and model profile")
    args = parser.parse_args()
    build(args.output)
    if args.bundle:
        members = {name: (ROOT / name).read_bytes() for name in ("README.md", "manifest.json", "model.json", "install.py", "package.py")}
        members["gitee-h3-image.yingce-plugin"] = args.output.read_bytes()
        with ZipFile(args.bundle, "w") as archive:
            for name, contents in sorted(members.items()):
                info = ZipInfo(name, date_time=(2020, 1, 1, 0, 0, 0))
                info.create_system = 3
                info.external_attr = 0o100644 << 16
                archive.writestr(info, contents, compress_type=ZIP_DEFLATED)
