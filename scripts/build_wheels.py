#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = []
# ///
"""Repackage the compiled Go release archives in dist/ into PyPI wheels.

Usage: build_wheels.py [<version-or-tag>] [--dist <dir>] [--out <dir>]

Preserves the "one release, one build" invariant: reads the exact binaries
that scripts/release_build.sh already compiled and archived in dist/, and
packs each one into a PEP 427 binary wheel under dist/wheels/ with zero
recompilation and zero runtime Python dependencies.

Each wheel places the static Go binary directly under
`<dist>-<ver>.data/scripts/etsi-portal-tool[.exe]` so `pip`, `uv`, `uvx`,
`pipx` and `mise pypi:` expose the native executable on PATH with no Python
wrapper process in front of it (critical for stdio MCP and fast CLI startup).

Platform tags match Go 1.27's actual outputs:
  - linux/amd64, linux/arm64: CGO_ENABLED=0 static ELF (no libc dependency)
    -> manylinux_2_17 + manylinux2014 + musllinux_1_1
  - darwin/amd64, darwin/arm64: Mach-O LC_BUILD_VERSION minos=13.0.0
    -> macosx_13_0_x86_64, macosx_13_0_arm64
  - windows/amd64 -> win_amd64
"""
import argparse
import base64
import hashlib
import os
import pathlib
import re
import stat
import subprocess
import sys
import time
import zipfile

DIST_NAME = "etsi-portal-tool"
DIST_NORMALIZED = "etsi_portal_tool"
REPO_SLUG = "jr2804/etsi-portal-tool"
REPO_URL = f"https://github.com/{REPO_SLUG}"
DOCS_URL = f"https://jr2804.github.io/{DIST_NAME}/"
SUMMARY = "CLI, MCP server, and local web GUI/PWA for the ETSI portal (portal.etsi.org)"
AUTHOR = "Jan Reimes"

# (goos, goarch, exe_ext, wheel_platform_tags) — must match scripts/release_build.sh.
TARGETS: tuple[tuple[str, str, str, tuple[str, ...]], ...] = (
    (
        "linux",
        "amd64",
        "",
        ("manylinux_2_17_x86_64", "manylinux2014_x86_64", "musllinux_1_1_x86_64"),
    ),
    (
        "linux",
        "arm64",
        "",
        ("manylinux_2_17_aarch64", "manylinux2014_aarch64", "musllinux_1_1_aarch64"),
    ),
    ("darwin", "amd64", "", ("macosx_13_0_x86_64",)),
    ("darwin", "arm64", "", ("macosx_13_0_arm64",)),
    ("windows", "amd64", ".exe", ("win_amd64",)),
)

CLASSIFIERS: tuple[str, ...] = (
    "Development Status :: 4 - Beta",
    "Environment :: Console",
    "Environment :: Web Environment",
    "Intended Audience :: Developers",
    "Intended Audience :: Telecommunications Industry",
    "Operating System :: MacOS :: MacOS X",
    "Operating System :: Microsoft :: Windows",
    "Operating System :: POSIX :: Linux",
    "Programming Language :: Go",
    "Topic :: Utilities",
)

VERSION_RE = re.compile(r"^\d+\.\d+\.\d+$")
HTML_IMG_SRC_RE = re.compile(r'(<img\b[^>]*?\bsrc=")([^"]+)(")')
MD_IMG_RE = re.compile(r"!\[([^\]]*)\]\(([^)\s]+)\)")
MD_LINK_TARGET_RE = re.compile(r"\]\(([^)\s]+)\)")
EXTERNAL_PREFIXES = ("http://", "https://", "mailto:", "#", "//", "data:")


def main() -> None:
    sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser(
        description="Build PEP 427 binary wheels from dist/ release archives.",
    )
    parser.add_argument(
        "version",
        nargs="?",
        help="Release version or tag (e.g. v2026.12.1 or 2026.12.1); defaults to newest git tag.",
    )
    parser.add_argument(
        "--dist",
        default="dist",
        type=pathlib.Path,
        help="Directory holding etsi-portal-tool-v<ver>-<os>-<arch>.zip (default: dist)",
    )
    parser.add_argument(
        "--out",
        default=pathlib.Path("dist") / "wheels",
        type=pathlib.Path,
        help="Output directory for .whl files (default: dist/wheels)",
    )
    args = parser.parse_args()

    repo_root = pathlib.Path(__file__).resolve().parent.parent
    version = resolve_version(args.version)
    tag = f"v{version}"
    dist_dir = args.dist if args.dist.is_absolute() else repo_root / args.dist
    out_dir = args.out if args.out.is_absolute() else repo_root / args.out

    readme_raw = (repo_root / "README.md").read_text(encoding="utf-8")
    license_bytes = (repo_root / "LICENSE").read_bytes()
    metadata_bytes = render_metadata(version, tag, rewrite_readme_urls(readme_raw, tag)).encode(
        "utf-8"
    )
    date_time = zip_timestamp()

    out_dir.mkdir(parents=True, exist_ok=True)
    for stale in out_dir.glob(f"{DIST_NORMALIZED}-*.whl"):
        stale.unlink()

    built: list[pathlib.Path] = []
    for goos, goarch, ext, platform_tags in TARGETS:
        archive = dist_dir / f"{DIST_NAME}-{tag}-{goos}-{goarch}.zip"
        if not archive.is_file():
            sys.exit(f"ERROR: missing release archive: {archive}")
        binary_bytes = extract_binary(archive, ext)
        wheel_path = build_wheel(
            out_dir=out_dir,
            version=version,
            ext=ext,
            platform_tags=platform_tags,
            binary_bytes=binary_bytes,
            metadata_bytes=metadata_bytes,
            license_bytes=license_bytes,
            date_time=date_time,
        )
        built.append(wheel_path)
        print(f"  {wheel_path.name} ({wheel_path.stat().st_size:,} bytes)")

    print(f"built {len(built)} wheel(s) for {DIST_NAME} {version} in {out_dir}")


def resolve_version(raw: str | None) -> str:
    """Return a validated PEP 440 CalVer string (no leading 'v')."""
    if not raw:
        out = subprocess.run(
            ["git", "describe", "--tags", "--abbrev=0"],
            capture_output=True,
            text=True,
            encoding="utf-8",
            check=True,
        )
        raw = out.stdout.strip()
    version = raw.strip().lstrip("v")
    if not VERSION_RE.match(version):
        sys.exit(f"ERROR: version {raw!r} is not CalVer YYYY.M.N")
    return version


def rewrite_readme_urls(readme: str, tag: str) -> str:
    """Turn repo-relative image and document links into tag-pinned GitHub URLs."""
    raw_base = f"https://raw.githubusercontent.com/{REPO_SLUG}/{tag}"
    blob_base = f"{REPO_URL}/blob/{tag}"

    def replace_img(match: re.Match[str]) -> str:
        prefix, target, suffix = match.groups()
        if target.startswith(EXTERNAL_PREFIXES):
            return match.group(0)
        return f"{prefix}{raw_base}/{target.lstrip('./')}{suffix}"

    def replace_md_img(match: re.Match[str]) -> str:
        label, target = match.groups()
        if target.startswith(EXTERNAL_PREFIXES):
            return match.group(0)
        return f"![{label}]({raw_base}/{target.lstrip('./')})"

    def replace_md_link(match: re.Match[str]) -> str:
        target = match.group(1)
        if target.startswith(EXTERNAL_PREFIXES):
            return match.group(0)
        return f"]({blob_base}/{target.lstrip('./')})"

    text = HTML_IMG_SRC_RE.sub(replace_img, readme)
    text = MD_IMG_RE.sub(replace_md_img, text)
    return MD_LINK_TARGET_RE.sub(replace_md_link, text)


def render_metadata(version: str, tag: str, readme: str) -> str:
    """Render Core Metadata 2.4 (PEP 639) for the wheel."""
    lines = [
        "Metadata-Version: 2.4",
        f"Name: {DIST_NAME}",
        f"Version: {version}",
        f"Summary: {SUMMARY}",
        f"Author: {AUTHOR}",
        "License-Expression: MIT",
        "License-File: LICENSE",
        "Keywords: etsi,3gpp,tdoc,portal,cli,mcp",
        *(f"Classifier: {c}" for c in CLASSIFIERS),
        "Requires-Python: >=3.8",
        f"Project-URL: Homepage, {REPO_URL}",
        f"Project-URL: Documentation, {DOCS_URL}",
        f"Project-URL: Repository, {REPO_URL}",
        f"Project-URL: Issues, {REPO_URL}/issues",
        f"Project-URL: Changelog, {REPO_URL}/releases/tag/{tag}",
        "Description-Content-Type: text/markdown",
        "",
        readme,
    ]
    return "\n".join(lines)


def zip_timestamp() -> tuple[int, int, int, int, int, int]:
    """Return a deterministic UTC timestamp tuple for wheel ZipInfo entries."""
    epoch = os.environ.get("SOURCE_DATE_EPOCH")
    if epoch:
        t = time.gmtime(int(epoch))
        return (t.tm_year, t.tm_mon, t.tm_mday, t.tm_hour, t.tm_min, t.tm_sec)
    return (2026, 1, 1, 0, 0, 0)


def extract_binary(archive: pathlib.Path, ext: str) -> bytes:
    """Read bin/etsi-portal-tool[.exe] from a release_build.sh archive."""
    member = f"bin/{DIST_NAME}{ext}"
    with zipfile.ZipFile(archive, "r") as zf:
        try:
            return zf.read(member)
        except KeyError:
            sys.exit(f"ERROR: {archive} does not contain {member}")


def build_wheel(
    *,
    out_dir: pathlib.Path,
    version: str,
    ext: str,
    platform_tags: tuple[str, ...],
    binary_bytes: bytes,
    metadata_bytes: bytes,
    license_bytes: bytes,
    date_time: tuple[int, int, int, int, int, int],
) -> pathlib.Path:
    """Write one PEP 427 binary wheel and return its path."""
    platform_tag_str = ".".join(platform_tags)
    wheel_name = f"{DIST_NORMALIZED}-{version}-py3-none-{platform_tag_str}.whl"
    wheel_path = out_dir / wheel_name

    dist_info = f"{DIST_NORMALIZED}-{version}.dist-info"
    data_scripts = f"{DIST_NORMALIZED}-{version}.data/scripts"

    wheel_meta_lines = [
        "Wheel-Version: 1.0",
        "Generator: etsi-portal-tool-build-wheels",
        "Root-Is-Purelib: false",
        *(f"Tag: py3-none-{tag}" for tag in platform_tags),
        "",
    ]
    wheel_meta_bytes = "\n".join(wheel_meta_lines).encode("utf-8")

    entries: list[tuple[str, bytes, int]] = [
        (f"{data_scripts}/{DIST_NAME}{ext}", binary_bytes, 0o755),
        (f"{dist_info}/METADATA", metadata_bytes, 0o644),
        (f"{dist_info}/WHEEL", wheel_meta_bytes, 0o644),
        (f"{dist_info}/licenses/LICENSE", license_bytes, 0o644),
    ]

    record_lines: list[str] = []
    with zipfile.ZipFile(wheel_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        for arcname, payload, mode in entries:
            write_zip_entry(zf, arcname, payload, mode, date_time)
            record_lines.append(format_record_line(arcname, payload))
        record_name = f"{dist_info}/RECORD"
        record_lines.append(f"{record_name},,")
        record_bytes = ("\n".join(record_lines) + "\n").encode("utf-8")
        write_zip_entry(zf, record_name, record_bytes, 0o644, date_time)

    return wheel_path


def write_zip_entry(
    zf: zipfile.ZipFile,
    arcname: str,
    payload: bytes,
    mode: int,
    date_time: tuple[int, int, int, int, int, int],
) -> None:
    """Write one file entry with explicit Unix permissions and UTC timestamp."""
    zi = zipfile.ZipInfo(filename=arcname, date_time=date_time)
    zi.compress_type = zipfile.ZIP_DEFLATED
    zi.create_system = 3
    zi.external_attr = (stat.S_IFREG | mode) << 16
    zf.writestr(zi, payload)


def format_record_line(arcname: str, payload: bytes) -> str:
    """Return one PEP 427 RECORD line with URL-safe base64 SHA-256 digest."""
    digest = hashlib.sha256(payload).digest()
    encoded = base64.urlsafe_b64encode(digest).rstrip(b"=").decode("ascii")
    return f"{arcname},sha256={encoded},{len(payload)}"


if __name__ == "__main__":
    main()
