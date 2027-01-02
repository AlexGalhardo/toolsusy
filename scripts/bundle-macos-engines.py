#!/usr/bin/env python3
"""Relocates Homebrew-installed conversion engines (libvips, Poppler, Ghostscript)
into a self-contained directory inside Toolsusy.app/Contents/Resources/engines/homebrew
with zero /opt/homebrew or /usr/local dynamic library references.

Compatible with macOS system Python 3.9+ (standard library only).
"""

import os
import shutil
import stat
import subprocess
import sys
from collections import deque


BINARIES = ["vips", "vipsheader", "pdftoppm", "pdftotext", "gs"]
SYSTEM_PREFIXES = ("/usr/lib/", "/System/Library/")


def run(cmd, check=True, env=None):
    return subprocess.run(
        cmd,
        check=check,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        env=env,
    )


def brew_prefix(formula=None):
    cmd = ["brew", "--prefix"]
    if formula:
        cmd.append(formula)
    return run(cmd).stdout.strip()


def otool_deps(path):
    out = run(["otool", "-L", path]).stdout.splitlines()
    deps = []
    for line in out[1:]:
        line = line.strip()
        if not line:
            continue
        dep = line.split(" (", 1)[0].strip()
        if dep:
            deps.append(dep)
    return deps


def otool_rpaths(path):
    out = run(["otool", "-l", path]).stdout.splitlines()
    rpaths = []
    in_rpath = False
    for line in out:
        s = line.strip()
        if s.startswith("cmd LC_RPATH"):
            in_rpath = True
        elif s.startswith("cmd "):
            in_rpath = False
        elif in_rpath and s.startswith("path "):
            rp = s[len("path "):].split(" (", 1)[0].strip()
            if rp:
                rpaths.append(rp)
    return rpaths


def is_system_lib(dep):
    return dep.startswith(SYSTEM_PREFIXES)


def resolve_dep(dep, owner_orig_path, prefix, extra_search_dirs):
    if dep.startswith("/"):
        if os.path.exists(dep):
            return os.path.realpath(dep)
        return None

    owner_dir = os.path.dirname(owner_orig_path)
    candidates = []
    if dep.startswith("@loader_path/"):
        rel = dep[len("@loader_path/"):]
        candidates.append(os.path.normpath(os.path.join(owner_dir, rel)))
    elif dep.startswith("@executable_path/"):
        rel = dep[len("@executable_path/"):]
        candidates.append(os.path.normpath(os.path.join(owner_dir, rel)))
    elif dep.startswith("@rpath/"):
        rel = dep[len("@rpath/"):]
        for rp in otool_rpaths(owner_orig_path):
            rp_resolved = rp.replace("@loader_path", owner_dir).replace("@executable_path", owner_dir)
            candidates.append(os.path.normpath(os.path.join(rp_resolved, rel)))
        candidates.append(os.path.join(prefix, "lib", rel))
        for d in extra_search_dirs:
            candidates.append(os.path.join(d, rel))
        candidates.append(os.path.join(prefix, "lib", os.path.basename(rel)))

    for cand in candidates:
        if os.path.exists(cand):
            return os.path.realpath(cand)
    return None


def make_writable(path):
    st = os.stat(path)
    os.chmod(path, st.st_mode | stat.S_IWUSR)


def _ignore_dangling(dirpath, names):
    return [
        n
        for n in names
        if os.path.islink(os.path.join(dirpath, n))
        and not os.path.exists(os.path.join(dirpath, n))
    ]


def copy_data_tree(src, dst):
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
        sys.stderr.write("usage: bundle-macos-engines.py <dest-dir>\n")
        return 2

    dest = os.path.abspath(sys.argv[1])
    bin_dir = os.path.join(dest, "bin")
    lib_dir = os.path.join(dest, "lib")
    share_dir = os.path.join(dest, "share")
    os.makedirs(bin_dir, exist_ok=True)
    os.makedirs(lib_dir, exist_ok=True)
    os.makedirs(share_dir, exist_ok=True)

    prefix = brew_prefix()
    opt_root = os.path.join(prefix, "opt")
    extra_search_dirs = []
    if os.path.isdir(opt_root):
        for name in os.listdir(opt_root):
            lib_sub = os.path.join(opt_root, name, "lib")
            if os.path.isdir(lib_sub):
                extra_search_dirs.append(lib_sub)

    # 1. Copy top-level engine binaries.
    copied_bins = {}  # dest_path -> orig_real_path
    for name in BINARIES:
        src = shutil.which(name, path=os.path.join(prefix, "bin"))
        if not src:
            raise RuntimeError("required Homebrew binary not found: %s" % name)
        real_src = os.path.realpath(src)
        dst = os.path.join(bin_dir, name)
        shutil.copy2(real_src, dst)
        make_writable(dst)
        os.chmod(dst, 0o755)
        copied_bins[dst] = real_src

    # 2. Recursively collect and copy all non-system dylibs.
    # Map real_src_path -> bundled_filename (deduplicated by realpath).
    copied_libs = {}  # real_src -> dest_path
    used_names = {}   # basename -> real_src
    dep_rewrites = {}  # dest_path -> list of (old_dep, new_dep)

    queue = deque()
    for dst_bin, orig_bin in copied_bins.items():
        queue.append((dst_bin, orig_bin, True))

    while queue:
        cur_dst, cur_orig, is_bin = queue.popleft()
        rewrites = []
        for dep in otool_deps(cur_orig):
            if is_system_lib(dep):
                continue
            # Skip self-ID line if otool -L includes the dylib's own install name first.
            if not is_bin and os.path.basename(dep) == os.path.basename(cur_dst):
                resolved_self = resolve_dep(dep, cur_orig, prefix, extra_search_dirs)
                if resolved_self == cur_orig:
                    continue
            resolved = resolve_dep(dep, cur_orig, prefix, extra_search_dirs)
            if not resolved:
                raise RuntimeError(
                    "cannot resolve dylib %s needed by %s" % (dep, cur_orig)
                )
            if resolved in copied_libs:
                lib_dst = copied_libs[resolved]
            else:
                base = os.path.basename(resolved)
                if base in used_names and used_names[base] != resolved:
                    raise RuntimeError(
                        "conflicting dylib basename %s: %s vs %s"
                        % (base, used_names[base], resolved)
                    )
                used_names[base] = resolved
                lib_dst = os.path.join(lib_dir, base)
                shutil.copy2(resolved, lib_dst)
                make_writable(lib_dst)
                os.chmod(lib_dst, 0o755)
                copied_libs[resolved] = lib_dst
                queue.append((lib_dst, resolved, False))

            lib_name = os.path.basename(lib_dst)
            new_dep = (
                "@loader_path/../lib/" + lib_name
                if is_bin
                else "@loader_path/" + lib_name
            )
            if dep != new_dep:
                rewrites.append((dep, new_dep))
        dep_rewrites[cur_dst] = rewrites

    # 3. Rewrite install names and references with install_name_tool.
    for lib_dst in copied_libs.values():
        lib_name = os.path.basename(lib_dst)
        run(["install_name_tool", "-id", "@loader_path/" + lib_name, lib_dst])
        for old_dep, new_dep in dep_rewrites.get(lib_dst, []):
            run(["install_name_tool", "-change", old_dep, new_dep, lib_dst])

    for bin_dst in copied_bins:
        for old_dep, new_dep in dep_rewrites.get(bin_dst, []):
            run(["install_name_tool", "-change", old_dep, new_dep, bin_dst])

    # 4. Copy Ghostscript Resource/lib data and Poppler data so they work offline.
    gs_prefix = brew_prefix("ghostscript")
    gs_share = os.path.join(gs_prefix, "share", "ghostscript")
    if os.path.isdir(gs_share):
        candidates = [gs_share] + [
            os.path.join(gs_share, entry) for entry in sorted(os.listdir(gs_share))
        ]
        for ver_dir in candidates:
            if os.path.isdir(ver_dir) and os.path.isdir(os.path.join(ver_dir, "Resource")):
                copy_data_tree(
                    os.path.join(ver_dir, "Resource"),
                    os.path.join(share_dir, "ghostscript", "Resource"),
                )
                if os.path.isdir(os.path.join(ver_dir, "lib")):
                    copy_data_tree(
                        os.path.join(ver_dir, "lib"),
                        os.path.join(share_dir, "ghostscript", "lib"),
                    )
                break

    poppler_data_share = os.path.join(prefix, "share", "poppler")
    if os.path.isdir(poppler_data_share):
        copy_data_tree(poppler_data_share, os.path.join(share_dir, "poppler"))

    # 5. Ad-hoc sign every relocated Mach-O file (required on Apple Silicon).
    all_macho = list(copied_libs.values()) + list(copied_bins.keys())
    for path in all_macho:
        run(["codesign", "--force", "--sign", "-", path])

    # 6. Verify zero external /opt/homebrew or /usr/local references remain.
    for path in all_macho:
        for dep in otool_deps(path):
            if dep.startswith("/opt/homebrew/") or dep.startswith("/usr/local/"):
                raise RuntimeError(
                    "unrelocated dependency %s still referenced by %s" % (dep, path)
                )

    # 7. Smoke-test every relocated binary with clean env.
    test_env = {"PATH": "/usr/bin:/bin"}
    gs_res_init = os.path.join(share_dir, "ghostscript", "Resource", "Init")
    gs_lib = os.path.join(share_dir, "ghostscript", "lib")
    if os.path.isdir(gs_res_init):
        test_env["GS_LIB"] = gs_res_init + ":" + gs_lib
    if os.path.isdir(os.path.join(share_dir, "poppler")):
        test_env["POPPLER_DATADIR"] = os.path.join(share_dir, "poppler")

    smoke_cmds = [
        [os.path.join(bin_dir, "vips"), "--version"],
        [os.path.join(bin_dir, "vipsheader"), "--help"],
        [os.path.join(bin_dir, "pdftoppm"), "-v"],
        [os.path.join(bin_dir, "pdftotext"), "-v"],
        [os.path.join(bin_dir, "gs"), "--version"],
    ]
    for cmd in smoke_cmds:
        res = run(cmd, check=False, env=test_env)
        if res.returncode != 0:
            raise RuntimeError(
                "smoke test failed for %s (rc=%d): %s %s"
                % (cmd, res.returncode, res.stdout, res.stderr)
            )

    sys.stderr.write(
        "bundle-macos-engines: relocated %d binaries and %d dylibs into %s\n"
        % (len(copied_bins), len(copied_libs), dest)
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
