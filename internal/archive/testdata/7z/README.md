# 7z fixtures

Written for this repository with 7-Zip 26.03 (`7z a`) from small made-up text files, so they carry
no third-party content. The password of the encrypted ones is `Secret`.

- `<codec>.7z`: `-m0=<codec> -ms=on`; `lzma2-solid.7z` also holds folders and an empty file.
- `delta.7z`, `bcj.7z`, `bcj2.7z`: a filter in front of LZMA2.
- `plain-header*.7z`: `-mhc=off`, so the tests can patch the header into hostile variants.
- `bigdict.7z`: asked for `-m0=LZMA2:d=128m`; 7-Zip shrinks the dictionary to the data.
- `bomb.7z`: 600 MiB of zeros through BZip2.
- `too-many.7z`: 65 files. `folders-only.7z`: no files.
- `split.7z.001`: the first part of a `-v1k` split archive.
- `encrypted.7z` (`-p`), `encrypted-header.7z` (`-p -mhe=on`).
