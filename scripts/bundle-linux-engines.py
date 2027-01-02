#!/usr/bin/env python3
"""Collects system-installed conversion engines (libvips, Poppler, Ghostscript)
and their non-core-glibc shared libraries into a self-contained AppImage engine
directory (<dest>/{bin,lib,share}).
"""

import os
import re
import shutil
import subprocess
import sys


BINARIES = ["vips", "vipsheader", "pdftoppm", "pdftotext", "gs"]

# Core C / loader libraries that must come from the host Linux system to stay
# ABI-compatible with the host kernel and NSS/DNS stack.
EXCLUDED_LIB_PREFIXES = (
    "linux-vdso.so",
    "ld-linux",
    "libc.so",
    "libm.so",
    "libdl.so",
    "librt.so",
    "libpthread.so",
    "libresolv.so",
    "libnss_",
)


def run(cmd, check=True, env=None):
    return subprocess.run(
        cmd,
        check=check,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        env=env,
    )


def ldd_paths(binary):
    res = run(["ldd", binary], check=False)
    paths = []
    for line in res.stdout.splitlines():
        m = re.search(r"=>\s+(/\S+)", line)
        if m:
            paths.append(m.group(1))
    return paths


def _ignore_dangling(dirpath, names):
    return [
        n
        for n in names
        if os.path.islink(os.path.join(dirpath, n))
        and not os.path.exists(os.path.join(dirpath, n))
    ]


def copy_tree(src, dst):
    if os.path.isdir(src):
        if os.path.exists(dst):
            shutil.rmtree(dst)
        shutil.copytree(
            src,
            dst,
            symlinks=False,
            ignore=_ignore_dangling,
            ignore_dangling_symlinks=True,
        )


def main():
    if len(sys.argv) != 2:
        sys.stderr.write("usage: bundle-linux-engines.py <dest-dir>\n")
        return 2

    dest = os.path.abspath(sys.argv[1])
    bin_dir = os.path.join(dest, "bin")
    lib_dir = os.path.join(dest, "lib")
    share_dir = os.path.join(dest, "share")
    os.makedirs(bin_dir, exist_ok=True)
    os.makedirs(lib_dir, exist_ok=True)
    os.makedirs(share_dir, exist_ok=True)

    copied_libs = set()
    for name in BINARIES:
        src = shutil.which(name)
        if not src:
            raise RuntimeError("required Linux engine binary not found: %s" % name)
        real_src = os.path.realpath(src)
        dst = os.path.join(bin_dir, name)
        shutil.copy2(real_src, dst)
        os.chmod(dst, 0o755)

        for lib in ldd_paths(real_src):
            base = os.path.basename(lib)
            if base.startswith(EXCLUDED_LIB_PREFIXES):
                continue
            if base in copied_libs:
                continue
            if os.path.exists(lib):
                shutil.copy2(os.path.realpath(lib), os.path.join(lib_dir, base))
                copied_libs.add(base)

    # Copy Ghostscript Resource/lib data and Poppler data.
    gs_root = "/usr/share/ghostscript"
    if os.path.isdir(gs_root):
        candidates = [gs_root] + [
            os.path.join(gs_root, entry) for entry in sorted(os.listdir(gs_root))
        ]
        for ver_dir in candidates:
            if os.path.isdir(ver_dir) and os.path.isdir(os.path.join(ver_dir, "Resource")):
                copy_tree(
                    os.path.join(ver_dir, "Resource"),
                    os.path.join(share_dir, "ghostscript", "Resource"),
                )
                if os.path.isdir(os.path.join(ver_dir, "lib")):
                    copy_tree(
                        os.path.join(ver_dir, "lib"),
                        os.path.join(share_dir, "ghostscript", "lib"),
                    )
                break

    if os.path.isdir("/usr/share/poppler"):
        copy_tree("/usr/share/poppler", os.path.join(share_dir, "poppler"))

    # Smoke-test all bundled binaries using the bundled lib/share directories.
    env = {
        "PATH": bin_dir + ":/usr/bin:/bin",
        "LD_LIBRARY_PATH": lib_dir,
    }
    gs_init = os.path.join(share_dir, "ghostscript", "Resource", "Init")
    gs_lib = os.path.join(share_dir, "ghostscript", "lib")
    if os.path.isdir(gs_init):
        env["GS_LIB"] = gs_init + ":" + gs_lib
    if os.path.isdir(os.path.join(share_dir, "poppler")):
        env["POPPLER_DATADIR"] = os.path.join(share_dir, "poppler")

    for cmd in [
        [os.path.join(bin_dir, "vips"), "--version"],
        [os.path.join(bin_dir, "vipsheader"), "--help"],
        [os.path.join(bin_dir, "pdftoppm"), "-v"],
        [os.path.join(bin_dir, "pdftotext"), "-v"],
        [os.path.join(bin_dir, "gs"), "--version"],
    ]:
        res = run(cmd, check=False, env=env)
        if res.returncode != 0:
            raise RuntimeError(
                "smoke test failed for %s (rc=%d): %s %s"
                % (cmd, res.returncode, res.stdout, res.stderr)
            )

    sys.stderr.write(
        "bundle-linux-engines: bundled %d binaries and %d shared libs into %s\n"
        % (len(BINARIES), len(copied_libs), dest)
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
